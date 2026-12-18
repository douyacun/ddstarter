package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	pb "ddstarter/agent_go/gen/agent/v1"
	"ddstarter/agent_go/internal/delegation"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
	"google.golang.org/genai"
)

// transport 为模型和业务工具分别构建请求，两条链路不共享凭据。
type transport func(*http.Request) (*http.Response, error)

// RoundTrip 只代理本次请求。
func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

// adapt 关闭思考模式以兼容多轮工具调用。内部工具的签名绑定实际发送的 JSON。
func adapt(next http.RoundTripper, u, id string, tokens int) transport {
	return func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" {
			return nil, invalid
		}
		b, e := io.ReadAll(r.Body)
		r.Body.Close()
		if e != nil {
			return nil, e
		}
		req := r.Clone(r.Context())
		if u == "" {
			var body map[string]json.RawMessage
			if json.Unmarshal(b, &body) != nil {
				return nil, invalid
			}
			body["thinking"] = json.RawMessage(`{"type":"disabled"}`)
			body["max_tokens"] = json.RawMessage(strconv.Itoa(tokens))
			delete(body, "max_completion_tokens")
			b, e = json.Marshal(body)
			if e != nil {
				return nil, e
			}
		} else {
			if req.URL.Path != "/internal/agent/mcp" {
				return nil, invalid
			}
			delegation.Sign(req.Header, req.URL.Path, actor(u), id, b)
		}
		req.Body = io.NopCloser(bytes.NewReader(b))
		req.ContentLength = int64(len(b))
		req.GetBody = nil
		return next.RoundTrip(req)
	}
}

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

// generate 每次运行独立构造 ADK 和 MCP 客户端。仅在协商后投影受控的业务工具结果，模型文本不解释为 UI。
func (s *engine) generate(ctx context.Context, u string, r *pb.Run) error {
	c, e := s.conversation(ctx, u, r.SessionId)
	if e != nil {
		return e
	}
	a := s.cfg.find(c.Agent)
	if !a.visible(u) {
		return invalid
	}
	prompt := r.Prompt
	for _, f := range r.Files {
		_, b, e := s.read(ctx, u, r.SessionId, f.Id)
		if e != nil {
			return e
		}
		prompt += "\n附件数据：" + string(b)
	}
	name := s.cfg.Models[a.Model]
	client := privateClient()
	client.Timeout = time.Duration(s.cfg.Runtime.TimeoutSeconds) * time.Second
	next := s.modelTransport
	if next == nil {
		next = http.DefaultTransport
	}
	client.Transport = adapt(next, "", "", s.cfg.Runtime.MaxOutputTokens)
	llm, e := openaimodel.NewModel(ctx, name, &openaimodel.ClientConfig{API: openaimodel.APIChatCompletions, BaseURL: "https://api.deepseek.com/", APIKey: modelKey(), HTTPClient: client})
	if e != nil {
		return e
	}
	update := func(delta string, fn func(*pb.Run), ui ...*pb.UIMessage) error {
		_, err := s.change(ctx, u, r.RunId, delta, func(x *pb.Run, _ string) (bool, error) {
			if x.State != "running" {
				return false, conflict
			}
			if fn != nil {
				fn(x)
			}
			return true, nil
		}, ui...)
		return err
	}
	var mu sync.Mutex
	var approval *pb.Approval
	toolStarts := map[string]time.Time{}
	displayed := map[string]bool{}
	var started time.Time
	var call int
	cfg := llmagent.Config{Name: a.Name, Model: llm, Instruction: a.instruction}
	cfg.BeforeModelCallbacks = []llmagent.BeforeModelCallback{func(_ agent.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
		mu.Lock()
		defer mu.Unlock()
		if approval != nil {
			return nil, conflict
		}
		req.Contents = compact(req.Contents, s.cfg.Runtime.ContextTurns)
		started = time.Now()
		call++
		return nil, nil
	}}
	if len(a.Tools) > 0 {
		mc := privateClient()
		mc.Transport = adapt(http.DefaultTransport, u, r.RunId, 0)
		set, e := mcptoolset.New(mcptoolset.Config{Transport: &mcp.StreamableClientTransport{Endpoint: os.Getenv("AGENT_API") + "/internal/agent/mcp", HTTPClient: mc, DisableStandaloneSSE: true, MaxRetries: -1}})
		if e != nil {
			return e
		}
		defer set.(io.Closer).Close()
		cfg.Toolsets = []tool.Toolset{tool.FilterToolset(set, tool.StringPredicate(a.Tools))}
		cfg.BeforeToolCallbacks = []llmagent.BeforeToolCallback{func(_ agent.Context, t tool.Tool, _ map[string]any) (map[string]any, error) {
			mu.Lock()
			defer mu.Unlock()
			if approval != nil {
				return nil, conflict
			}
			id := rand.Text()
			toolStarts[id] = time.Now()
			return nil, update("", func(x *pb.Run) {
				x.Tools = append(x.Tools, &pb.ToolStatus{Id: id, Name: t.Name(), State: "running"})
			})
		}}
		cfg.AfterToolCallbacks = []llmagent.AfterToolCallback{func(_ agent.Context, t tool.Tool, _, result map[string]any, err error) (map[string]any, error) {
			mu.Lock()
			defer mu.Unlock()
			var output struct{ Approval *pb.Approval }
			b, _ := json.Marshal(result["output"])
			_ = json.Unmarshal(b, &output)
			if err == nil && output.Approval != nil && output.Approval.Id != "" && output.Approval.Digest != "" {
				approval = output.Approval
			}
			// 每类工具只首次发布完整卡片，永不接受模型自填的指令或工具参数作为展示证据。
			var messages []*pb.UIMessage
			if err == nil && !displayed[t.Name()] {
				messages = cardMessages(r, t.Name(), b)
				displayed[t.Name()] = len(messages) > 0
			}
			return nil, update("", func(x *pb.Run) {
				for _, v := range x.Tools {
					if v.Name == t.Name() && v.State == "running" {
						v.State = "completed"
						if err != nil {
							v.State = "failed"
						}
						v.ElapsedMs = time.Since(toolStarts[v.Id]).Milliseconds()
						break
					}
				}
				if approval != nil {
					x.Approval = approval
					x.State = "waiting"
				}
			}, messages...)
		}}
	}
	ag, e := llmagent.New(cfg)
	if e != nil {
		return e
	}
	run, e := runner.New(runner.Config{AppName: a.Name, Agent: ag, SessionService: s.sessions, AutoCreateSession: true})
	if e != nil {
		return e
	}
	var text strings.Builder
	var last time.Time
	partial := false
	used := 0
	flush := func() error {
		if text.Len() == 0 {
			return nil
		}
		e := update(text.String(), nil)
		last = time.Now()
		text.Reset()
		return e
	}
	for ev, err := range run.Run(ctx, u, r.SessionId, genai.NewContentFromText(prompt, "user"), agent.RunConfig{StreamingMode: agent.StreamingModeSSE, MaxLLMCalls: s.cfg.Runtime.MaxLLMCalls}) {
		if err != nil {
			return err
		}
		if ev.ErrorCode != "" {
			return busy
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
		// 只在模型的最终事件记录一次用量。供应商未上报时保留调用编号，计数字段留空。
		if meta := ev.UsageMetadata; !ev.Partial && call > used && (meta != nil || ev.Content != nil && ev.Content.Role == "model") {
			used = call
			v := &pb.Usage{Id: fmt.Sprintf("%s-%d", r.RunId, call), Model: name, ElapsedMs: time.Since(started).Milliseconds()}
			if meta != nil && meta.PromptTokenCount > 0 {
				v.InputTokens = &meta.PromptTokenCount
			}
			if meta != nil && meta.CandidatesTokenCount > 0 {
				v.OutputTokens = &meta.CandidatesTokenCount
			}
			if e = update("", func(x *pb.Run) { x.Usage = append(x.Usage, v) }); e != nil {
				return e
			}
		}
	}
	if e = flush(); e != nil {
		return e
	}
	x, _, e := s.load(ctx, u, r.RunId, nil)
	if e != nil {
		return e
	}
	if x.State == "waiting" {
		return nil
	}
	if x.Text == "" {
		return busy
	}
	if len(x.Text) <= 32768 {
		f, e := s.upload(ctx, u, r.SessionId, "回复.txt", []byte(x.Text))
		if e != nil {
			return e
		}
		return update("", func(x *pb.Run) { x.Files = append(x.Files, f) })
	}
	return nil
}
