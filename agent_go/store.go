package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	pb "ddstarter/agent_go/gen/agent/v1"
	"ddstarter/agent_go/internal/delegation"
	"google.golang.org/adk/v2/session"
	"google.golang.org/protobuf/proto"
)

// engine 每个项目独占一份配置、数据库和文件根目录。
type engine struct {
	modelTransport http.RoundTripper // 用于离线验证模型协议
	active         sync.Map          // 任务编号到取消函数，随工作线程退出删除
	db             *sql.DB
	sessions       session.Service
	cfg            config
	revision       string
	files          *os.Root
}

var (
	invalid    = connect.NewError(connect.CodeInvalidArgument, errors.New("请检查请求参数"))
	denied     = connect.NewError(connect.CodePermissionDenied, errors.New("无权访问该资源"))
	conflict   = connect.NewError(connect.CodeFailedPrecondition, errors.New("任务状态或数据版本已变化，请刷新"))
	busy       = connect.NewError(connect.CodeUnavailable, errors.New("助手暂时不可用"))
	keyPattern = regexp.MustCompile("^[a-zA-Z0-9_-]{1,80}$")
)

// owner 将内部委托解析为项目内唯一账户。
func owner[T any](q *connect.Request[T]) (string, error) {
	id, member := delegation.VerifyActor(q.Header(), q.Spec().Procedure, delegation.Body(q.Msg))
	if id == 0 {
		return "", denied
	}
	if member {
		return fmt.Sprintf("%s:member-%d", os.Getenv("DDSTARTER_AGENT_PROJECT"), id), nil
	}
	return fmt.Sprintf("%s:%d", os.Getenv("DDSTARTER_AGENT_PROJECT"), id), nil
}

// digest 用于幂等输入比较和不可变文件校验。
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// ListAgents 仅公开名称和描述，不暴露凭据或内部提示。
func (s *engine) ListAgents(ctx context.Context, q *connect.Request[pb.ListAgentsRequest]) (*connect.Response[pb.ListAgentsResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	out := &pb.ListAgentsResponse{}
	for _, a := range s.cfg.Assistants {
		if !a.visible(u) {
			continue
		}
		out.Items = append(out.Items, &pb.Assistant{Name: a.Name, Description: a.Description})
	}
	return connect.NewResponse(out), nil
}

// CreateSession 按用户和请求键生成稳定编号，重试时拒绝切换助手。
func (s *engine) CreateSession(ctx context.Context, q *connect.Request[pb.CreateSessionRequest]) (*connect.Response[pb.CreateSessionResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	if !s.cfg.find(m.Agent).visible(u) || !keyPattern.MatchString(m.RequestId) {
		return nil, invalid
	}
	id := digest([]byte(u + ":" + m.RequestId))
	_, e = s.db.ExecContext(ctx, "INSERT INTO conversations(sid,owner,assistant,title,created) VALUES(?,?,?,'新对话',?) ON DUPLICATE KEY UPDATE sid=sid", id, u, m.Agent, time.Now().UnixMilli())
	if e != nil {
		return nil, busy
	}
	item, e := s.conversation(ctx, u, id)
	if e != nil {
		return nil, e
	}
	if item.Agent != m.Agent {
		return nil, conflict
	}
	return connect.NewResponse(&pb.CreateSessionResponse{Item: item}), nil
}

// conversation 所有读取都同时约束用户和会话。
func (s *engine) conversation(ctx context.Context, u, id string) (*pb.Conversation, error) {
	c := &pb.Conversation{SessionId: id}
	if e := s.db.QueryRowContext(ctx, "SELECT assistant,title,created FROM conversations WHERE owner=? AND sid=?", u, id).Scan(&c.Agent, &c.Title, &c.CreatedAt); e != nil {
		return nil, lookup(e)
	}
	return c, nil
}

// lookup 隐藏其他用户资源是否存在，区分数据库暂时故障。
func lookup(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return denied
	}
	return busy
}

// ListSessions 用自增游标消除同毫秒创建造成的翻页遗漏。
func (s *engine) ListSessions(ctx context.Context, q *connect.Request[pb.ListSessionsRequest]) (*connect.Response[pb.ListSessionsResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT ordinal,sid,assistant,title,created FROM conversations WHERE owner=? AND (?=0 OR ordinal<?) ORDER BY ordinal DESC LIMIT 21", u, q.Msg.Before, q.Msg.Before)
	if e != nil {
		return nil, busy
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
			return nil, busy
		}
		out.Items = append(out.Items, c)
	}
	if rows.Err() != nil {
		return nil, busy
	}
	return connect.NewResponse(out), nil
}

// GetSession 按新到旧返回一页完整任务，以最后一条序号继续订阅。
func (s *engine) GetSession(ctx context.Context, q *connect.Request[pb.GetSessionRequest]) (*connect.Response[pb.GetSessionResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	c, e := s.conversation(ctx, u, m.SessionId)
	if e != nil {
		return nil, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT ordinal,snapshot FROM runs WHERE owner=? AND sid=? AND (?=0 OR ordinal<?) ORDER BY ordinal DESC LIMIT 11", u, m.SessionId, m.Before, m.Before)
	if e != nil {
		return nil, busy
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
			return nil, busy
		}
		out.Runs = append(out.Runs, r)
	}
	if rows.Err() != nil {
		return nil, busy
	}
	return connect.NewResponse(out), nil
}

// save 在调用方事务中原子发布快照和事件，慢订阅者只持有自己的游标。
func save(ctx context.Context, tx *sql.Tx, r *pb.Run, delta string, ui ...*pb.UIMessage) error {
	// 退出运行时清理未完成的工具状态，避免重连后仍显示正在执行。
	if r.State != "running" {
		for _, v := range r.Tools {
			if v.State == "running" {
				v.State = "interrupted"
			}
		}
	}
	// 组件与数据先顺序写入，最后的快照和它们一起提交。任何失败均由调用者回滚。
	for _, msg := range ui {
		r.Sequence++
		b, err := proto.Marshal(&pb.RunEvent{RunId: r.RunId, Sequence: r.Sequence, At: time.Now().UnixMilli(), Payload: &pb.RunEvent_Ui{Ui: msg}})
		if err != nil {
			return busy
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO run_events VALUES(?,?,?)", r.RunId, r.Sequence, b); err != nil {
			return busy
		}
	}
	r.Sequence++
	r.Text += delta
	event := &pb.RunEvent{RunId: r.RunId, Sequence: r.Sequence, At: time.Now().UnixMilli(), Payload: &pb.RunEvent_Snapshot{Snapshot: r}}
	if delta != "" {
		event.Payload = &pb.RunEvent_Delta{Delta: delta}
	}
	b, e := proto.Marshal(r)
	if e != nil {
		return busy
	}
	p, e := proto.Marshal(event)
	if e != nil {
		return busy
	}
	if _, e = tx.ExecContext(ctx, "UPDATE runs SET snapshot=?,status=? WHERE rid=?", b, r.State, r.RunId); e != nil {
		return busy
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO run_events VALUES(?,?,?)", r.RunId, r.Sequence, p); e != nil {
		return busy
	}
	if tx.Commit() != nil {
		return busy
	}
	return nil
}

// CreateRun 会话行串行化并发提交。先查幂等键，再检查是否有其他在途任务。
func (s *engine) CreateRun(ctx context.Context, q *connect.Request[pb.CreateRunRequest]) (*connect.Response[pb.CreateRunResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	return s.createRun(ctx, u, q.Msg, string(delegation.Body(q.Msg)), nil)
}

// createRun 统一对话与交互的幂等边界。直接动作在提交后由唯一创建者执行，不投递给模型工作线程。
func (s *engine) createRun(ctx context.Context, u string, m *pb.CreateRunRequest, input string, fresh *bool) (*connect.Response[pb.CreateRunResponse], error) {
	if !keyPattern.MatchString(m.RequestId) || strings.TrimSpace(m.Prompt) == "" || len(m.Prompt) > 12000 || len(m.FileIds) > 3 {
		return nil, invalid
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, busy
	}
	defer tx.Rollback()
	var name string
	if e = tx.QueryRowContext(ctx, "SELECT assistant FROM conversations WHERE sid=? AND owner=? FOR UPDATE", m.SessionId, u).Scan(&name); e != nil {
		return nil, lookup(e)
	}
	if !s.cfg.find(name).visible(u) {
		return nil, conflict
	}
	hash := digest([]byte(input))
	var old string
	var b []byte
	e = tx.QueryRowContext(ctx, "SELECT digest,snapshot FROM runs WHERE sid=? AND request_key=?", m.SessionId, m.RequestId).Scan(&old, &b)
	if e == nil {
		r := new(pb.Run)
		if old != hash || proto.Unmarshal(b, r) != nil {
			return nil, conflict
		}
		return connect.NewResponse(&pb.CreateRunResponse{Run: r}), nil
	}
	if e != sql.ErrNoRows {
		return nil, busy
	}
	var count, active int
	if tx.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(status IN ('queued','running','waiting','deciding')),0) FROM runs WHERE sid=?", m.SessionId).Scan(&count, &active) != nil {
		return nil, busy
	}
	if active != 0 {
		return nil, conflict
	}
	r := &pb.Run{RunId: rand.Text(), SessionId: m.SessionId, RequestId: m.RequestId, Prompt: m.Prompt, CreatedAt: time.Now().UnixMilli(), State: "queued"}
	if supportsUI(u, m.Ui) || supportsMemberUI(u, m.Ui) {
		r.Ui = &pb.UICapability{Version: "v0.9", CatalogId: m.Ui.CatalogId}
	}
	if fresh != nil {
		r.State = "running"
	}
	for _, id := range m.FileIds {
		f, _, err := s.read(ctx, u, m.SessionId, id)
		if err != nil {
			return nil, err
		}
		r.Files = append(r.Files, f)
	}
	if count == 0 {
		v := []rune(strings.TrimSpace(m.Prompt))
		if _, e = tx.ExecContext(ctx, "UPDATE conversations SET title=? WHERE sid=?", string(v[:min(len(v), 32)]), m.SessionId); e != nil {
			return nil, busy
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO runs(rid,sid,owner,request_key,digest,revision,status,snapshot) VALUES(?,?,?,?,?,?,?,?)", r.RunId, r.SessionId, u, r.RequestId, hash, s.revision, r.State, []byte{}); e != nil {
		return nil, busy
	}
	if e = save(ctx, tx, r, ""); e != nil {
		return nil, e
	}
	if fresh != nil {
		*fresh = true
	}
	return connect.NewResponse(&pb.CreateRunResponse{Run: r}), nil
}

// read 文件只按数据库内的随机标识访问，送模和下载前都核验摘要。
func (s *engine) read(ctx context.Context, u, sid, id string) (*pb.FileRef, []byte, error) {
	f := &pb.FileRef{Id: id}
	if !keyPattern.MatchString(id) {
		return nil, nil, invalid
	}
	if e := s.db.QueryRowContext(ctx, "SELECT name,size,digest FROM agent_files WHERE fid=? AND owner=? AND sid=?", id, u, sid).Scan(&f.Name, &f.Size, &f.Sha256); e != nil {
		return nil, nil, lookup(e)
	}
	b, e := s.files.ReadFile(id)
	if e != nil || digest(b) != f.Sha256 {
		return nil, nil, conflict
	}
	return f, b, nil
}

// upload 保存不执行的 UTF-8 文本。文件名只做展示，数据库失败时清理孤儿文件。
func (s *engine) upload(ctx context.Context, u, sid, name string, b []byte) (*pb.FileRef, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if (ext != ".txt" && ext != ".md") || len(name) > 128 || strings.ContainsAny(name, "/\\\r\n\x00") || len(b) == 0 || len(b) > 32768 || !utf8.Valid(b) {
		return nil, invalid
	}
	if _, e := s.conversation(ctx, u, sid); e != nil {
		return nil, e
	}
	f := &pb.FileRef{Id: rand.Text(), Name: name, Size: int64(len(b)), Sha256: digest(b)}
	if s.files.WriteFile(f.Id, b, 0600) != nil {
		return nil, busy
	}
	if _, e := s.db.ExecContext(ctx, "INSERT INTO agent_files VALUES(?,?,?,?,?,?)", f.Id, sid, u, name, f.Size, f.Sha256); e != nil {
		_ = s.files.Remove(f.Id)
		return nil, busy
	}
	return f, nil
}

// UploadFile 限制会话内上传。
func (s *engine) UploadFile(ctx context.Context, q *connect.Request[pb.UploadFileRequest]) (*connect.Response[pb.UploadFileResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	f, e := s.upload(ctx, u, m.SessionId, m.Name, m.Content)
	if e != nil {
		return nil, e
	}
	return connect.NewResponse(&pb.UploadFileResponse{File: f}), nil
}

// DownloadFile 复核会话和用户，不返回公开链接。
func (s *engine) DownloadFile(ctx context.Context, q *connect.Request[pb.DownloadFileRequest]) (*connect.Response[pb.DownloadFileResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	f, b, e := s.read(ctx, u, q.Msg.SessionId, q.Msg.FileId)
	if e != nil {
		return nil, e
	}
	return connect.NewResponse(&pb.DownloadFileResponse{File: f, Content: b}), nil
}
