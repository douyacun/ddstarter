package app

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	pb "ddstarter/proto/gen/go/agent/v1"
	"ddstarter/agent_go/internal/contract"
	"google.golang.org/protobuf/proto"
)

// 一个运行对应一个回答。同一提问的多个回答共享 question，编辑后的提问共享 parent。
type turn struct {
	id, question, runtime string
	ordinal               int64
	parent, latest        *turn
	questions, answers    []*turn
}

type tree struct {
	root   turn
	nodes  map[string]*turn
	last   *turn
	active bool
}

// 仅扫描当前会话的索引字段。旧记录没有父编号，沿原提交顺序接成一条路径。
func readTree(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, u, sid string) (*tree, error) {
	rows, e := db.QueryContext(ctx, "SELECT ordinal,rid,parent_rid,question_rid,status FROM runs WHERE sid=? AND owner=? ORDER BY ordinal", sid, u)
	if e != nil {
		return nil, contract.Busy
	}
	defer rows.Close()
	t := &tree{nodes: map[string]*turn{}}
	t.root.runtime = sid
	t.nodes[""] = &t.root
	t.last = &t.root
	for rows.Next() {
		n := new(turn)
		var parent sql.NullString
		var state string
		if rows.Scan(&n.ordinal, &n.id, &parent, &n.question, &state) != nil {
			return nil, contract.Busy
		}
		n.parent = t.last
		if parent.Valid {
			n.parent = t.nodes[parent.String]
		}
		if n.parent == nil {
			return nil, contract.Busy
		}
		n.runtime = n.parent.runtime
		// 每个分叉点的第一条路径沿用原 ADK 会话，其余路径各自使用独立会话。
		if n.parent.latest != nil {
			n.runtime = n.id
		}
		n.parent.latest = n
		t.nodes[n.id] = n
		if n.question == "" {
			n.question = n.id
		}
		q := t.nodes[n.question]
		if q == nil || q.parent != n.parent {
			return nil, contract.Busy
		}
		if q == n {
			n.parent.questions = append(n.parent.questions, n)
		}
		q.answers = append(q.answers, n)
		switch state {
		case "queued", "running", "waiting", "deciding":
			t.active = true
		}
		t.last = n
	}
	if rows.Err() != nil {
		return nil, contract.Busy
	}
	return t, nil
}

// branchPage 沿指定分支向前分页，只加载该页正文。切换到旧版本时同时恢复它的后续对话。
func (s *Engine) branchPage(ctx context.Context, u string, m *pb.GetSessionRequest, out *pb.GetSessionResponse) error {
	t, e := readTree(ctx, s.DB, u, m.SessionId)
	if e != nil {
		return e
	}
	n := t.last
	if m.BranchRunId != "" {
		n = t.nodes[m.BranchRunId]
		if n == nil {
			return contract.Denied
		}
		for n.latest != nil {
			n = n.latest
		}
		if t.active && n != t.last {
			return contract.Conflict
		}
	}
	const pageSize = 10
	var page []*turn
	for ; n != &t.root; n = n.parent {
		if m.Before != 0 && n.ordinal >= m.Before {
			continue
		}
		if len(page) == pageSize {
			out.Next = page[len(page)-1].ordinal
			break
		}
		page = append(page, n)
		q := t.nodes[n.question]
		if len(n.parent.questions) < 2 && len(q.answers) < 2 {
			continue
		}
		v := &pb.TurnVersions{RunId: n.id}
		for _, other := range n.parent.questions {
			id := other.answers[len(other.answers)-1].id
			if other == q {
				id = n.id
			}
			v.Questions = append(v.Questions, id)
		}
		for _, a := range q.answers {
			v.Answers = append(v.Answers, a.id)
		}
		out.Versions = append(out.Versions, v)
	}
	if len(page) == 0 {
		return nil
	}
	args := []any{u, m.SessionId}
	for _, item := range page {
		args = append(args, item.id)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(page)), ",")
	// 旧版运行从首尾事件恢复动作来源和回复时刻，不改写原始记录。
	rows, e := s.DB.QueryContext(ctx, `SELECT snapshot,
 IF(parent_rid IS NULL,(SELECT payload FROM run_events e WHERE e.rid=runs.rid AND seq=1),NULL),
 IF(parent_rid IS NULL,(SELECT payload FROM run_events e WHERE e.rid=runs.rid ORDER BY seq DESC LIMIT 1),NULL)
 FROM runs WHERE owner=? AND sid=? AND rid IN (`+marks+`) ORDER BY ordinal DESC`, args...)
	if e != nil {
		return contract.Busy
	}
	defer rows.Close()
	for rows.Next() {
		r := new(pb.Run)
		var b, first, last []byte
		if rows.Scan(&b, &first, &last) != nil || proto.Unmarshal(b, r) != nil {
			return contract.Busy
		}
		if first != nil {
			var ev pb.RunEvent
			if proto.Unmarshal(first, &ev) == nil && ev.GetSnapshot().GetState() == "running" {
				r.DirectAction = true
			}
			if proto.Unmarshal(last, &ev) == nil && ev.GetSnapshot() != nil && r.State != "running" && r.State != "queued" && r.State != "deciding" {
				r.RepliedAt = ev.At
			}
		}
		out.Runs = append(out.Runs, r)
	}
	if rows.Err() != nil || len(out.Runs) != len(page) {
		return contract.Busy
	}
	return nil
}

type position struct {
	parent   string
	question string
	first    bool
	askedAt  int64
}

// position 在会话锁下检查父子关系，禁止跨会话引用、跨分支提交卡片和重放业务操作。
func (s *Engine) position(ctx context.Context, tx *sql.Tx, u string, m *pb.CreateRunRequest, actionSource string) (position, error) {
	t, e := readTree(ctx, tx, u, m.SessionId)
	if e != nil {
		return position{}, e
	}
	if t.active {
		return position{}, contract.Conflict
	}
	if m.ReplaceRunId == "" {
		if m.Regenerate {
			return position{}, contract.Invalid
		}
		n := t.last
		if m.ParentRunId != "" {
			n = t.nodes[m.ParentRunId]
			if n == nil || n.latest != nil {
				return position{}, contract.Conflict
			}
		}
		if actionSource != "" {
			p := n
			for p != nil && p.id != actionSource {
				p = p.parent
			}
			if p == nil {
				return position{}, contract.Denied
			}
		}
		return position{parent: n.id, first: n == &t.root}, nil
	}
	if m.ParentRunId != "" || actionSource != "" {
		return position{}, contract.Invalid
	}
	n := t.nodes[m.ReplaceRunId]
	if n == nil {
		return position{}, contract.Denied
	}
	source, _, e := s.Load(ctx, u, n.id, tx)
	if e != nil {
		return position{}, e
	}
	if source.DirectAction {
		return position{}, contract.Conflict
	}
	original, e := firstSnapshot(ctx, tx, n.id)
	if e != nil {
		return position{}, e
	}
	if original.State == "running" {
		return position{}, contract.Conflict
	}
	var files []string
	for _, f := range original.Files {
		files = append(files, f.Id)
	}
	if !slices.Equal(files, m.FileIds) {
		return position{}, contract.Invalid
	}
	if m.Regenerate {
		if len(files) > 0 || source.Text == "" || m.Prompt != source.Prompt || source.State != "completed" || len(source.Tools) > 0 || source.Approval != nil {
			return position{}, contract.Conflict
		}
		return position{parent: n.parent.id, question: n.question, askedAt: source.CreatedAt}, nil
	}
	if strings.TrimSpace(m.Prompt) == strings.TrimSpace(source.Prompt) {
		return position{}, contract.Invalid
	}
	return position{parent: n.parent.id}, nil
}

// 首条事件仅含用户上传，旧版追加的回复副本不参与编辑、重发或构建上下文。
func firstSnapshot(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (*pb.Run, error) {
	var b []byte
	ev := new(pb.RunEvent)
	if db.QueryRowContext(ctx, "SELECT payload FROM run_events WHERE rid=? AND seq=1", id).Scan(&b) != nil || proto.Unmarshal(b, ev) != nil || ev.GetSnapshot().GetRunId() != id {
		return nil, contract.Busy
	}
	return ev.GetSnapshot(), nil
}
