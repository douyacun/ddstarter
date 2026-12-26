package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/delegation"
	"ddstarter/agent_go/internal/mcps"
	"ddstarter/agent_go/internal/observability"
	pb "ddstarter/proto/gen/go/agent/v1"
)

// recoverRuns 单实例取得数据库互斥锁后才执行。模型请求不盲重放，已同意的决议保留待查。
func (s *Engine) recoverRuns(ctx context.Context) error {
	for {
		var id, u string
		e := s.DB.QueryRowContext(ctx, "SELECT rid,owner FROM runs WHERE status='running' LIMIT 1").Scan(&id, &u)
		if e == sql.ErrNoRows {
			return nil
		}
		if e != nil {
			return e
		}
		_, e = s.change(ctx, u, id, "", func(r *pb.Run, _ string) (bool, error) {
			if r.State != "running" {
				return false, nil
			}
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
func (s *Engine) work(ctx context.Context) {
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
		rows, e := s.DB.QueryContext(ctx, "SELECT ordinal,rid,owner,status FROM runs WHERE status IN ('queued','deciding','waiting') AND ordinal>? ORDER BY ordinal LIMIT 32", cursor)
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
					if r.State == "waiting" && (rev != s.cfg.Revision || r.Approval.ExpiresAt <= time.Now().UnixMilli()) {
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
						return false, contract.Conflict
					}
					r.State = "running"
					if rev != s.cfg.Revision {
						r.State = "interrupted"
						r.Reason = "配置已更新，请重新发送"
					}
					return true, nil
				})
				if err != nil || r.State != "running" {
					return
				}
				traced, finish := s.tracing.Run(run, "dialogue", t.u, s.cfg.Revision, r)
				err = s.generate(traced, t.u, r)
				if run.Err() == context.DeadlineExceeded {
					observability.Metadata(traced, "error", "timeout")
				}
				if err != nil && run.Err() == nil {
					// 等待确认也会提前停止后续模型调用。只在最终仍需标记失败时记录，禁止打印供应商原始错误。
					if x, _, readErr := s.Load(ctx, t.u, t.id, nil); readErr == nil && x.State == "running" {
						slog.Warn("模型或工具调用失败", "run", t.id)
					}
				}
				final, finishErr := s.change(observability.FinishContext(ctx, traced), t.u, t.id, "", func(current *pb.Run, _ string) (bool, error) {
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
				finish(final, finishErr)
				// 单实例内不能让暂时写失败的终态永久卡在 running。
				if finishErr != nil && ctx.Err() == nil {
					logLostResult(ctx, s, t.u, t.id)
				}
			}()
		}
	}
}

// logLostResult 终态写入结果未知时重读，保留已提交的状态，禁止重放模型。
func logLostResult(ctx context.Context, s *Engine, u, id string) {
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
func (s *Engine) decide(ctx context.Context, u, id string) {
	r, _, e := s.Load(ctx, u, id, nil)
	if e != nil || r.State != "deciding" {
		return
	}
	ctx, finish := s.tracing.Run(ctx, "decision", u, s.cfg.Revision, r)
	outcome := "unknown"
	defer func() { observability.Metadata(ctx, "decision", outcome); finish(r, e) }()
	b, _ := json.Marshal(map[string]string{"id": r.Approval.Id, "digest": r.Approval.Digest})
	const path = "/internal/agent/decision"
	req, e := http.NewRequestWithContext(ctx, "POST", os.Getenv("AGENT_API")+path, bytes.NewReader(b))
	if e != nil {
		return
	}
	delegation.Sign(req.Header, path, mcps.Actor(u), id, b)
	res, e := mcps.Client().Do(req)
	if e != nil {
		return
	}
	defer res.Body.Close()
	body, e := io.ReadAll(io.LimitReader(res.Body, 128))
	if e != nil || res.StatusCode != 200 {
		return
	}
	r, e = s.change(ctx, u, id, "", func(r *pb.Run, _ string) (bool, error) {
		if r.State != "deciding" {
			return false, nil
		}
		switch string(body) {
		case "committed":
			outcome = "committed"
			r.State = "completed"
			r.Text += "\n操作已提交。"
		case "denied":
			outcome = "denied"
			r.State = "failed"
			r.Reason = "授权、有效期或业务版本已变化，未执行操作"
		default:
			return false, nil
		}
		return true, nil
	})
}
