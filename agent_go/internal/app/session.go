package app

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	pb "ddstarter/proto/gen/go/agent/v1"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/storage"
)

// ListAgents 仅公开入口信息和角色技能操作，不暴露凭据或内部提示。
func (s *Engine) ListAgents(ctx context.Context, q *connect.Request[pb.ListAgentsRequest]) (*connect.Response[pb.ListAgentsResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	out := &pb.ListAgentsResponse{}
	for _, a := range s.cfg.Assistants {
		if !a.Visible(u) {
			continue
		}
		item := &pb.Assistant{Name: a.Name, Description: a.Description}
		if slices.Contains(a.Skills, "roles") {
			for _, name := range []string{"read_role", "draft_role_menus"} {
				if a.AllowsTool(name) {
					item.SkillActions = append(item.SkillActions, name)
				}
			}
		}
		out.Items = append(out.Items, item)
	}
	return connect.NewResponse(out), nil
}

// CreateSession 按用户和请求键生成稳定编号，重试时拒绝切换助手。
func (s *Engine) CreateSession(ctx context.Context, q *connect.Request[pb.CreateSessionRequest]) (*connect.Response[pb.CreateSessionResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	if !s.cfg.Find(m.Agent).Visible(u) || !contract.KeyPattern.MatchString(m.RequestId) {
		return nil, contract.Invalid
	}
	id := contract.Digest([]byte(u + ":" + m.RequestId))
	_, e = s.DB.ExecContext(ctx, "INSERT INTO conversations(sid,owner,assistant,title,created) VALUES(?,?,?,'新对话',?) ON DUPLICATE KEY UPDATE sid=sid", id, u, m.Agent, time.Now().UnixMilli())
	if e != nil {
		return nil, contract.Busy
	}
	item, e := s.Conversation(ctx, u, id)
	if e != nil {
		return nil, e
	}
	if item.Agent != m.Agent {
		return nil, contract.Conflict
	}
	return connect.NewResponse(&pb.CreateSessionResponse{Item: item}), nil
}

// ListSessions 用自增游标消除同毫秒创建造成的翻页遗漏。
func (s *Engine) ListSessions(ctx context.Context, q *connect.Request[pb.ListSessionsRequest]) (*connect.Response[pb.ListSessionsResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	keyword := strings.TrimSpace(q.Msg.Keyword)
	if utf8.RuneCountInString(keyword) > 128 {
		return nil, contract.Invalid
	}
	rows, e := s.DB.QueryContext(ctx, "SELECT ordinal,sid,assistant,title,created FROM conversations WHERE owner=? AND deleted_at=0 AND INSTR(title,?)>0 AND (?=0 OR ordinal<?) ORDER BY ordinal DESC LIMIT 21", u, keyword, q.Msg.Before, q.Msg.Before)
	if e != nil {
		return nil, contract.Busy
	}
	defer rows.Close()
	out := &pb.ListSessionsResponse{}
	var pos int64
	for rows.Next() {
		if len(out.Items) == 20 {
			out.Next = pos
			break
		}
		c := new(pb.Conversation)
		if rows.Scan(&pos, &c.SessionId, &c.Agent, &c.Title, &c.CreatedAt) != nil {
			return nil, contract.Busy
		}
		out.Items = append(out.Items, c)
	}
	if rows.Err() != nil {
		return nil, contract.Busy
	}
	return connect.NewResponse(out), nil
}

// GetSession 按新到旧返回一页完整任务，以最后一条序号继续订阅。
func (s *Engine) GetSession(ctx context.Context, q *connect.Request[pb.GetSessionRequest]) (*connect.Response[pb.GetSessionResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	c, e := s.Conversation(ctx, u, m.SessionId)
	if e != nil {
		return nil, e
	}
	out := &pb.GetSessionResponse{Item: c}
	if e = s.branchPage(ctx, u, m, out); e != nil {
		return nil, e
	}
	return connect.NewResponse(out), nil
}

// UploadFile 限制会话内上传。
func (s *Engine) UploadFile(ctx context.Context, q *connect.Request[pb.UploadFileRequest]) (*connect.Response[pb.UploadFileResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	f, e := s.Upload(ctx, u, m.SessionId, m.Name, m.Content)
	if e != nil {
		return nil, e
	}
	return connect.NewResponse(&pb.UploadFileResponse{File: f}), nil
}

// DownloadFile 复核会话和用户，不返回公开链接。
func (s *Engine) DownloadFile(ctx context.Context, q *connect.Request[pb.DownloadFileRequest]) (*connect.Response[pb.DownloadFileResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	f, b, e := s.Read(ctx, u, q.Msg.SessionId, q.Msg.FileId)
	if e != nil {
		return nil, e
	}
	return connect.NewResponse(&pb.DownloadFileResponse{File: f, Content: b}), nil
}

// UpdateSession 与 CreateRun 锁定同一会话，避免检查后又有新任务开始。
func (s *Engine) UpdateSession(ctx context.Context, q *connect.Request[pb.UpdateSessionRequest]) (*connect.Response[pb.UpdateSessionResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	title := strings.TrimSpace(m.Title)
	if m.SessionId == "" || m.ExpectedTitle == "" || m.Deleted != (title == "") || utf8.RuneCountInString(title) > 128 {
		return nil, contract.Invalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, contract.Busy
	}
	defer tx.Rollback()
	var deleted int64
	var previous string
	if e = tx.QueryRowContext(ctx, "SELECT deleted_at,title FROM conversations WHERE owner=? AND sid=? FOR UPDATE", u, m.SessionId).Scan(&deleted, &previous); e != nil {
		return nil, storage.Lookup(e)
	}
	if previous != m.ExpectedTitle {
		return nil, contract.Conflict
	}
	if m.Deleted {
		var active bool
		if tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM runs WHERE sid=? AND status IN ('queued','running','waiting','deciding'))", m.SessionId).Scan(&active) != nil {
			return nil, contract.Busy
		}
		if active {
			return nil, contract.Conflict
		}
		_, e = tx.ExecContext(ctx, "UPDATE conversations SET deleted_at=? WHERE owner=? AND sid=? AND deleted_at=0", time.Now().UnixMilli(), u, m.SessionId)
	} else {
		if deleted != 0 {
			return nil, contract.Denied
		}
		_, e = tx.ExecContext(ctx, "UPDATE conversations SET title=? WHERE owner=? AND sid=?", title, u, m.SessionId)
	}
	if e != nil || tx.Commit() != nil {
		return nil, contract.Busy
	}
	return connect.NewResponse(&pb.UpdateSessionResponse{}), nil
}
