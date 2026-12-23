// Package app 负责助手会话、运行编排和业务动作。
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"connectrpc.com/connect"
	"ddstarter/agent_go/internal/config"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/delegation"
	"ddstarter/agent_go/internal/models"
	"ddstarter/agent_go/internal/observability"
	"ddstarter/agent_go/internal/storage"
)

// Engine 在单项目内协调请求、异步任务与中断恢复。
type Engine struct {
	*storage.Store
	tracing        *observability.Tracer
	cfg            config.Config
	active         sync.Map
	modelTransport http.RoundTripper
}

// owner 将内部委托解析为项目内唯一账户。
func owner[T any](q *connect.Request[T]) (string, error) {
	id, member := delegation.VerifyActor(q.Header(), q.Spec().Procedure, delegation.Body(q.Msg))
	if id == 0 {
		return "", contract.Denied
	}
	if member {
		return fmt.Sprintf("%s:member-%d", os.Getenv("DDSTARTER_AGENT_PROJECT"), id), nil
	}
	return fmt.Sprintf("%s:%d", os.Getenv("DDSTARTER_AGENT_PROJECT"), id), nil
}

// Open 只连接显式初始化的独立库，禁用 ORM 参数日志。
func Open() (*Engine, error) {
	s := new(Engine)
	if models.Key() == "" || len(os.Getenv("DDSTARTER_AGENT_KEY")) < 32 || !contract.KeyPattern.MatchString(os.Getenv("DDSTARTER_AGENT_PROJECT")) || os.Getenv("AGENT_API") == "" {
		return nil, contract.Invalid
	}
	if e := s.cfg.Load(os.Getenv("AGENT_CONFIG")); e != nil {
		return nil, e
	}
	var err error
	s.Store, err = storage.Open()
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Start 单实例持有助手库的命名锁，完成中断恢复后再启动进程内任务池。
func (s *Engine) Start(ctx context.Context, serve func() error) error {
	shutdown, tracing, err := observability.Start(ctx)
	if err != nil {
		return err
	}
	defer shutdown()
	s.tracing = tracing
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var ok int
	if conn.QueryRowContext(ctx, "SELECT GET_LOCK(SHA2(DATABASE(),256),0)").Scan(&ok) != nil || ok != 1 {
		return errors.New("已有运行实例")
	}
	// 归还连接池前释放命名锁。
	defer func() { _, _ = conn.ExecContext(context.Background(), "SELECT RELEASE_LOCK(SHA2(DATABASE(),256))") }()
	if err = s.recoverRuns(ctx); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if conn.PingContext(ctx) != nil && ctx.Err() == nil {
					log.Fatal("实例锁连接丢失")
				}
			}
		}
	}()
	go s.work(ctx)
	return serve()
}
