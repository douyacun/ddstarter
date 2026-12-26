package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"strings"
	"time"

	"connectrpc.com/connect"
	"ddstarter/agent_go/internal/a2ui"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/delegation"
	"ddstarter/agent_go/internal/storage"
	pb "ddstarter/proto/gen/go/agent/v1"
	"google.golang.org/protobuf/proto"
)

// CreateRun 会话行串行化并发提交。先查幂等键，再检查是否有其他在途任务。
func (s *Engine) CreateRun(ctx context.Context, q *connect.Request[pb.CreateRunRequest]) (*connect.Response[pb.CreateRunResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	return s.createRun(ctx, u, q.Msg, businessInput(q.Msg), "", nil)
}

// businessInput 只在验签后剔除本次请求的关联信息。保留业务 request_id 和全部其他字段，兼容旧摘要。
func businessInput(m proto.Message) string {
	msg := m.ProtoReflect()
	field := msg.Descriptor().Fields().ByName("base_param")
	if msg.Has(field) {
		m = proto.Clone(m)
		m.ProtoReflect().Clear(field)
	}
	return string(delegation.Body(m))
}

// createRun 统一对话与交互的幂等边界。直接动作在提交后由唯一创建者执行，不投递给模型工作线程。
func (s *Engine) createRun(ctx context.Context, u string, m *pb.CreateRunRequest, input, actionSource string, fresh *bool) (*connect.Response[pb.CreateRunResponse], error) {
	if !contract.KeyPattern.MatchString(m.RequestId) || strings.TrimSpace(m.Prompt) == "" || len(m.Prompt) > 12000 || len(m.FileIds) > 3 {
		return nil, contract.Invalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, contract.Busy
	}
	defer tx.Rollback()
	var name string
	if e = tx.QueryRowContext(ctx, "SELECT assistant FROM conversations WHERE sid=? AND owner=? AND deleted_at=0 FOR UPDATE", m.SessionId, u).Scan(&name); e != nil {
		return nil, storage.Lookup(e)
	}
	if !s.cfg.Find(name).Visible(u) {
		return nil, contract.Conflict
	}
	hash := contract.Digest([]byte(input))
	var old string
	var b []byte
	e = tx.QueryRowContext(ctx, "SELECT digest,snapshot FROM runs WHERE sid=? AND request_key=?", m.SessionId, m.RequestId).Scan(&old, &b)
	if e == nil {
		r := new(pb.Run)
		if old != hash || proto.Unmarshal(b, r) != nil {
			return nil, contract.Conflict
		}
		return connect.NewResponse(&pb.CreateRunResponse{Run: r}), nil
	}
	if e != sql.ErrNoRows {
		return nil, contract.Busy
	}
	pos, e := s.position(ctx, tx, u, m, actionSource)
	if e != nil {
		return nil, e
	}
	r := &pb.Run{RunId: rand.Text(), SessionId: m.SessionId, RequestId: m.RequestId, Prompt: m.Prompt, CreatedAt: time.Now().UnixMilli(), State: "queued"}
	if pos.askedAt != 0 {
		r.CreatedAt = pos.askedAt
	}
	if a2ui.SupportsUI(u, m.Ui) || a2ui.SupportsMemberUI(u, m.Ui) {
		r.Ui = &pb.UICapability{Version: "v0.9", CatalogId: m.Ui.CatalogId}
	}
	if fresh != nil {
		r.State = "running"
		r.DirectAction = true
	}
	for _, id := range m.FileIds {
		f, _, err := s.Read(ctx, u, m.SessionId, id)
		if err != nil {
			return nil, err
		}
		r.Files = append(r.Files, f)
	}
	if pos.first {
		v := []rune(strings.TrimSpace(m.Prompt))
		if _, e = tx.ExecContext(ctx, "UPDATE conversations SET title=? WHERE sid=? AND title='新对话'", string(v[:min(len(v), 32)]), m.SessionId); e != nil {
			return nil, contract.Busy
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO runs(rid,sid,owner,request_key,digest,revision,status,snapshot,parent_rid,question_rid) VALUES(?,?,?,?,?,?,?,?,?,?)", r.RunId, r.SessionId, u, r.RequestId, hash, s.cfg.Revision, r.State, []byte{}, pos.parent, pos.question); e != nil {
		return nil, contract.Busy
	}
	if e = storage.Save(ctx, tx, r, ""); e != nil {
		return nil, e
	}
	if fresh != nil {
		*fresh = true
	}
	return connect.NewResponse(&pb.CreateRunResponse{Run: r}), nil
}

// change 只有实际变化才推进游标；决议重放只返回已有结果。
func (s *Engine) change(ctx context.Context, u, id, delta string, fn func(*pb.Run, string) (bool, error), ui ...*pb.UIMessage) (*pb.Run, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, contract.Busy
	}
	defer tx.Rollback()
	r, rev, e := s.Load(ctx, u, id, tx)
	if e != nil {
		return nil, e
	}
	previous := r.State
	write, e := fn(r, rev)
	if e != nil {
		return nil, e
	}
	if write {
		if previous != r.State && r.State != "running" && r.State != "deciding" {
			r.RepliedAt = time.Now().UnixMilli()
		}
		// 会员结果仅在首次完成时追加，终态前的三帧允许各端从固定游标恢复。
		if previous == "running" && r.State == "completed" && a2ui.SupportsMemberUI(u, r.Ui) {
			ui = a2ui.MemberFrames(r)
		}
		var finish func(error)
		if len(ui) > 0 {
			finish = s.tracing.A2UI(ctx, ui)
		}
		e = storage.Save(ctx, tx, r, delta, ui...)
		if finish != nil {
			finish(e)
		}
	}
	return r, e
}

// GetRun 用于恢复丢失的事件或核对最终状态。
func (s *Engine) GetRun(ctx context.Context, q *connect.Request[pb.GetRunRequest]) (*connect.Response[pb.GetRunResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	r, _, e := s.Load(ctx, u, q.Msg.RunId, nil)
	if e != nil {
		return nil, e
	}
	return connect.NewResponse(&pb.GetRunResponse{Run: r}), nil
}

// CancelRun 正在提交的业务决议不能撤回。先持久化，再通知模型停止。
func (s *Engine) CancelRun(ctx context.Context, q *connect.Request[pb.CancelRunRequest]) (*connect.Response[pb.CancelRunResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	r, e := s.change(ctx, u, q.Msg.RunId, "", func(r *pb.Run, _ string) (bool, error) {
		switch r.State {
		case "cancelled":
			return false, nil
		case "queued", "running", "waiting":
			r.State = "cancelled"
			return true, nil
		}
		return false, contract.Conflict
	})
	if e != nil {
		return nil, e
	}
	if cancel, ok := s.active.Load(r.RunId); ok {
		cancel.(context.CancelFunc)()
	}
	return connect.NewResponse(&pb.CancelRunResponse{Run: r}), nil
}

// ConfirmRun 只接收本人对冻结摘要的显式选择。决议先落库，业务回执由工作线程核对。
func (s *Engine) ConfirmRun(ctx context.Context, q *connect.Request[pb.ConfirmRunRequest]) (*connect.Response[pb.ConfirmRunResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	r, e := s.change(ctx, u, m.RunId, "", func(r *pb.Run, rev string) (bool, error) {
		a := r.Approval
		if m.Approve == nil || a == nil || a.Id != m.ApprovalId || a.Digest != m.Digest {
			return false, contract.Invalid
		}
		if r.State != "waiting" {
			if (!*m.Approve && r.State == "rejected") || (*m.Approve && (r.State == "deciding" || r.State == "completed" || r.State == "failed")) {
				return false, nil
			}
			return false, contract.Conflict
		}
		if a.ExpiresAt <= time.Now().UnixMilli() || rev != s.cfg.Revision {
			return false, contract.Conflict
		}
		r.State = "rejected"
		if *m.Approve {
			r.State = "deciding"
		}
		return true, nil
	})
	if e != nil {
		return nil, e
	}
	return connect.NewResponse(&pb.ConfirmRunResponse{Run: r}), nil
}
