package app

import (
	"context"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/agent_go/gen/agent/v1"
	"ddstarter/agent_go/internal/contract"
	"google.golang.org/protobuf/proto"
)

// ListAgents 仅公开名称和描述，不暴露凭据或内部提示。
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
		out.Items = append(out.Items, &pb.Assistant{Name: a.Name, Description: a.Description})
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
	rows, e := s.DB.QueryContext(ctx, "SELECT ordinal,sid,assistant,title,created FROM conversations WHERE owner=? AND (?=0 OR ordinal<?) ORDER BY ordinal DESC LIMIT 21", u, q.Msg.Before, q.Msg.Before)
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
	rows, e := s.DB.QueryContext(ctx, "SELECT ordinal,snapshot FROM runs WHERE owner=? AND sid=? AND (?=0 OR ordinal<?) ORDER BY ordinal DESC LIMIT 11", u, m.SessionId, m.Before, m.Before)
	if e != nil {
		return nil, contract.Busy
	}
	defer rows.Close()
	out := &pb.GetSessionResponse{Item: c}
	var pos int64
	for rows.Next() {
		if len(out.Runs) == 10 {
			out.Next = pos
			break
		}
		r := new(pb.Run)
		var b []byte
		if rows.Scan(&pos, &b) != nil || proto.Unmarshal(b, r) != nil {
			return nil, contract.Busy
		}
		out.Runs = append(out.Runs, r)
	}
	if rows.Err() != nil {
		return nil, contract.Busy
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
