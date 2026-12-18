package adkruntime

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	pb "ddstarter/agent_go/gen/agent/v1"
	"ddstarter/agent_go/internal/agents"
	"ddstarter/agent_go/internal/config"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/models"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
)

// compact 按真实用户轮次裁剪上下文，按配置保留最近若干轮完整的工具调用和结果。
func compact(contents []*genai.Content, turns int) []*genai.Content {
	n := 0
	for i := len(contents) - 1; i >= 0; i-- {
		c := contents[i]
		if c.Role == "user" && len(c.Parts) > 0 && c.Parts[0].Text != "" {
			n++
			if n == turns {
				return contents[i:]
			}
		}
	}
	return contents
}

// Update 通过应用层的运行状态检查后持久化增量、用量和卡片。
type Update func(string, func(*pb.Run), ...*pb.UIMessage) error

// Run 为本轮构建 ADK 树并消费事件流，连接和预算由全树共享。
func Run(ctx context.Context, cfg *config.Config, sessions session.Service, next http.RoundTripper, u string, r *pb.Run, a *agents.Definition, prompt string, update Update) error {
	client := models.Client(next, time.Duration(cfg.Runtime.TimeoutSeconds)*time.Second, cfg.Runtime.MaxOutputTokens)
	var closers []io.Closer
	defer func() {
		for _, c := range closers {
			_ = c.Close()
		}
	}()
	ag, e := buildTree(cfg, ctx, u, r, a, client, update, func(c io.Closer) { closers = append(closers, c) })
	if e != nil {
		return e
	}
	run, e := runner.New(runner.Config{AppName: a.Name, Agent: ag, SessionService: sessions, AutoCreateSession: true})
	if e != nil {
		return e
	}
	var text strings.Builder
	var last time.Time
	partial := false

	flush := func() error {
		if text.Len() == 0 {
			return nil
		}
		e := update(text.String(), nil)
		last = time.Now()
		text.Reset()
		return e
	}
	for ev, err := range run.Run(ctx, u, r.SessionId, genai.NewContentFromText(prompt, "user"), agent.RunConfig{StreamingMode: agent.StreamingModeSSE, MaxLLMCalls: cfg.Runtime.MaxLLMCalls}) {
		if err != nil {
			return err
		}
		if ev.ErrorCode != "" {
			return contract.Busy
		}
		if ev.Content != nil && ev.Content.Role == "model" {
			if ev.Partial || !partial {
				for _, p := range ev.Content.Parts {
					if !p.Thought {
						text.WriteString(p.Text)
					}
				}
			}
			partial = ev.Partial
		}
		if !ev.Partial || time.Since(last) > 80*time.Millisecond {
			if e = flush(); e != nil {
				return e
			}
		}
	}
	return flush()
}
