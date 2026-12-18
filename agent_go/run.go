package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/agent_go/gen/agent/v1"
	"ddstarter/agent_go/internal/delegation"
	"google.golang.org/protobuf/proto"
)

// load 获取任务快照；状态迁移时必须锁住该行，防止迟到的模型片段覆盖取消。
func (s *engine) load(ctx context.Context, u, id string, tx *sql.Tx) (*pb.Run, string, error) {
	query := "SELECT snapshot,revision FROM runs WHERE rid=? AND owner=?"
	var row *sql.Row
	if tx == nil {
		row = s.db.QueryRowContext(ctx, query, id, u)
	} else {
		row = tx.QueryRowContext(ctx, query+" FOR UPDATE", id, u)
	}
	var b []byte
	var rev string
	if e := row.Scan(&b, &rev); e != nil {
		return nil, "", lookup(e)
	}
	r := new(pb.Run)
	if proto.Unmarshal(b, r) != nil {
		return nil, "", busy
	}
	return r, rev, nil
}

// change 只有实际变化才推进游标；决议重放只返回已有结果。
func (s *engine) change(ctx context.Context, u, id, delta string, fn func(*pb.Run, string) (bool, error), ui ...*pb.UIMessage) (*pb.Run, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, busy
	}
	defer tx.Rollback()
	r, rev, e := s.load(ctx, u, id, tx)
	if e != nil {
		return nil, e
	}
	previous := r.State
	write, e := fn(r, rev)
	if e != nil {
		return nil, e
	}
	if write {
		// 会员结果仅在首次完成时追加，终态前的三帧允许各端从固定游标恢复。
		if previous == "running" && r.State == "completed" && supportsMemberUI(u, r.Ui) {
			ui = memberFrames(r)
		}
		e = save(ctx, tx, r, delta, ui...)
	}
	return r, e
}

// GetRun 用于恢复丢失的事件或核对最终状态。
func (s *engine) GetRun(ctx context.Context, q *connect.Request[pb.GetRunRequest]) (*connect.Response[pb.GetRunResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	r, _, e := s.load(ctx, u, q.Msg.RunId, nil)
	if e != nil {
		return nil, e
	}
	return connect.NewResponse(&pb.GetRunResponse{Run: r}), nil
}

// CancelRun 正在提交的业务决议不能撤回。先持久化，再通知模型停止。
func (s *engine) CancelRun(ctx context.Context, q *connect.Request[pb.CancelRunRequest]) (*connect.Response[pb.CancelRunResponse], error) {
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
		return false, conflict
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
func (s *engine) ConfirmRun(ctx context.Context, q *connect.Request[pb.ConfirmRunRequest]) (*connect.Response[pb.ConfirmRunResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	m := q.Msg
	r, e := s.change(ctx, u, m.RunId, "", func(r *pb.Run, rev string) (bool, error) {
		a := r.Approval
		if m.Approve == nil || a == nil || a.Id != m.ApprovalId || a.Digest != m.Digest {
			return false, invalid
		}
		if r.State != "waiting" {
			if (!*m.Approve && r.State == "rejected") || (*m.Approve && (r.State == "deciding" || r.State == "completed" || r.State == "failed")) {
				return false, nil
			}
			return false, conflict
		}
		if a.ExpiresAt <= time.Now().UnixMilli() || rev != s.revision {
			return false, conflict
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

// StreamEvents 每次只读取一条事件，发送前已释放数据库连接。等待确认时结束本次订阅。
func (s *engine) StreamEvents(ctx context.Context, q *connect.Request[pb.StreamEventsRequest], stream *connect.ServerStream[pb.StreamEventsResponse]) error {
	u, e := owner(q)
	if e != nil {
		return e
	}
	id, pos := q.Msg.RunId, q.Msg.AfterSequence
	for {
		r, _, e := s.load(ctx, u, id, nil)
		if e != nil {
			return e
		}
		if pos < 0 || pos > r.Sequence {
			return invalid
		}
		for pos < r.Sequence {
			var b []byte
			event := new(pb.RunEvent)
			if s.db.QueryRowContext(ctx, "SELECT payload FROM run_events WHERE rid=? AND seq=?", id, pos+1).Scan(&b) != nil || proto.Unmarshal(b, event) != nil || event.RunId != id || event.Sequence != pos+1 {
				return busy
			}
			if e = stream.Send(&pb.StreamEventsResponse{Event: event}); e != nil {
				return e
			}
			pos++
		}
		if r.State != "queued" && r.State != "running" && r.State != "deciding" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(180 * time.Millisecond):
		}
	}
}

// recoverRuns 单实例取得数据库互斥锁后才执行。模型请求不盲重放，已同意的决议保留待查。
func (s *engine) recoverRuns(ctx context.Context) error {
	for {
		var id, u string
		e := s.db.QueryRowContext(ctx, "SELECT rid,owner FROM runs WHERE status='running' LIMIT 1").Scan(&id, &u)
		if e == sql.ErrNoRows {
			return nil
		}
		if e != nil {
			return e
		}
		_, e = s.change(ctx, u, id, "", func(r *pb.Run, _ string) (bool, error) {
			r.State = "interrupted"
			r.Reason = "服务重启，请核对回复后重新发送"
			return true, nil
		})
		if e != nil {
			return e
		}
	}
}

// work 扫描持久任务，模型并发由配置的槽位限制。确认回执失败时下轮继续核对。
func (s *engine) work(ctx context.Context) {
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	slots := make(chan struct{}, s.cfg.Runtime.Workers)
	var cursor int64
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		rows, e := s.db.QueryContext(ctx, "SELECT ordinal,rid,owner,status FROM runs WHERE status IN ('queued','deciding','waiting') AND ordinal>? ORDER BY ordinal LIMIT 32", cursor)
		if e != nil {
			continue
		}
		type task struct {
			id    string
			u     string
			state string
		}
		var batch []task
		for rows.Next() {
			var t task
			if rows.Scan(&cursor, &t.id, &t.u, &t.state) == nil {
				batch = append(batch, t)
			}
		}
		rows.Close()
		if len(batch) < 32 {
			cursor = 0
		}
		for _, t := range batch {
			if t.state == "waiting" {
				_, _ = s.change(ctx, t.u, t.id, "", func(r *pb.Run, rev string) (bool, error) {
					if r.State == "waiting" && (rev != s.revision || r.Approval.ExpiresAt <= time.Now().UnixMilli()) {
						r.State = "expired"
						return true, nil
					}
					return false, nil
				})
				continue
			}
			select {
			case slots <- struct{}{}:
			default:
				continue
			}
			// 决议核对不消耗模型预算，避免短模型超时阻止已提交回执恢复。
			timeout := time.Duration(s.cfg.Runtime.TimeoutSeconds) * time.Second
			if t.state == "deciding" {
				timeout = 2 * time.Minute
			}
			run, cancel := context.WithTimeout(ctx, timeout)
			if _, loaded := s.active.LoadOrStore(t.id, context.CancelFunc(cancel)); loaded {
				cancel()
				<-slots
				continue
			}
			go func() {
				defer func() { cancel(); s.active.Delete(t.id); <-slots }()
				if t.state == "deciding" {
					s.decide(run, t.u, t.id)
					return
				}
				r, err := s.change(run, t.u, t.id, "", func(r *pb.Run, rev string) (bool, error) {
					if r.State != "queued" {
						return false, conflict
					}
					r.State = "running"
					if rev != s.revision {
						r.State = "interrupted"
						r.Reason = "配置已更新，请重新发送"
					}
					return true, nil
				})
				if err != nil || r.State != "running" {
					return
				}
				err = s.generate(run, t.u, r)
				if err != nil && run.Err() == nil {
					// 等待确认也会提前停止后续模型调用。只在最终仍需标记失败时记录，禁止打印供应商原始错误。
					if x, _, readErr := s.load(ctx, t.u, t.id, nil); readErr == nil && x.State == "running" {
						slog.Warn("模型或工具调用失败", "run", t.id)
					}
				}
				_, finishErr := s.change(ctx, t.u, t.id, "", func(current *pb.Run, _ string) (bool, error) {
					if current.State != "running" {
						return false, nil
					}
					current.State = "completed"
					if err != nil {
						current.State = "failed"
						current.Reason = "模型或工具暂时不可用，请稍后重试"
					}
					return true, nil
				})
				// 单实例内不能让暂时写失败的终态永久卡在 running。
				if finishErr != nil && ctx.Err() == nil {
					logLostResult(ctx, s, t.u, t.id)
				}
			}()
		}
	}
}

// logLostResult 终态写入结果未知时重读，保留已提交的状态，禁止重放模型。
func logLostResult(ctx context.Context, s *engine, u, id string) {
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		_, e := s.change(ctx, u, id, "", func(r *pb.Run, _ string) (bool, error) {
			if r.State != "running" {
				return false, nil
			}
			r.State = "interrupted"
			r.Reason = "未能核对执行结果，请检查记录"
			return true, nil
		})
		if e == nil {
			return
		}
	}
}

// decide 重试同一业务幂等键。只有明确拒绝或提交回执才结束，超时不能推断写入失败。
func (s *engine) decide(ctx context.Context, u, id string) {
	r, _, e := s.load(ctx, u, id, nil)
	if e != nil || r.State != "deciding" {
		return
	}
	b, _ := json.Marshal(map[string]string{"id": r.Approval.Id, "digest": r.Approval.Digest})
	const path = "/internal/agent/decision"
	req, e := http.NewRequestWithContext(ctx, "POST", os.Getenv("AGENT_API")+path, bytes.NewReader(b))
	if e != nil {
		return
	}
	delegation.Sign(req.Header, path, actor(u), id, b)
	res, e := privateClient().Do(req)
	if e != nil {
		return
	}
	defer res.Body.Close()
	body, e := io.ReadAll(io.LimitReader(res.Body, 128))
	if e != nil || res.StatusCode != 200 {
		return
	}
	_, _ = s.change(ctx, u, id, "", func(r *pb.Run, _ string) (bool, error) {
		if r.State != "deciding" {
			return false, nil
		}
		switch string(body) {
		case "committed":
			r.State = "completed"
			r.Text += "\n操作已提交。"
		case "denied":
			r.State = "failed"
			r.Reason = "授权、有效期或业务版本已变化，未执行操作"
		default:
			return false, nil
		}
		return true, nil
	})
}

// actor 从引擎自己的用户键取出业务用户编号。
func actor(u string) string { _, id, _ := strings.Cut(u, ":"); return id }

// privateClient 禁止内部委托跟随跳转离开配置地址。
func privateClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// ListEvents 以已提交快照为本次读取上界，返回连续的一页，兼容不支持流的终端。
func (s *engine) ListEvents(ctx context.Context, q *connect.Request[pb.ListEventsRequest]) (*connect.Response[pb.ListEventsResponse], error) {
	u, e := owner(q)
	if e != nil {
		return nil, e
	}
	id, pos := q.Msg.RunId, q.Msg.AfterSequence
	r, _, e := s.load(ctx, u, id, nil)
	if e != nil {
		return nil, e
	}
	if pos < 0 || pos > r.Sequence {
		return nil, invalid
	}
	rows, e := s.db.QueryContext(ctx, "SELECT payload FROM run_events WHERE rid=? AND seq>? AND seq<=? ORDER BY seq LIMIT 16", id, pos, r.Sequence)
	if e != nil {
		return nil, busy
	}
	defer rows.Close()
	out := &pb.ListEventsResponse{}
	for rows.Next() {
		var b []byte
		v := new(pb.RunEvent)
		if rows.Scan(&b) != nil || proto.Unmarshal(b, v) != nil || v.RunId != id || v.Sequence != pos+1 {
			return nil, busy
		}
		out.Events = append(out.Events, v)
		pos++
	}
	if rows.Err() != nil {
		return nil, busy
	}
	return connect.NewResponse(out), nil
}
