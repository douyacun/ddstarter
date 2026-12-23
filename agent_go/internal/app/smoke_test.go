package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/proto/gen/go/agent/v1"
	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/delegation"
)

// transport 为模型和业务工具分别构建请求，两条链路不共享凭据。
type transport func(*http.Request) (*http.Response, error)

// RoundTrip 只代理本次请求。
func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

// signed 构造仅在进程内直接调用方法的测试请求。
func signed[T any](m *T) *connect.Request[T] {
	q := connect.NewRequest(m)
	delegation.Sign(q.Header(), "", "1", "", delegation.Body(m))
	return q
}

// TestDeepSeek 仅显式开启时请求真实模型，MCP 只提供进程内的合成样例。
func TestDeepSeek(t *testing.T) {
	if os.Getenv("AGENT_LIVE_TEST") != "1" {
		t.Skip("未开启真实模型测试")
	}
	key := os.Getenv("DEEPSEEK_API_KEY")
	if key == "" {
		t.Fatal("未配置模型凭据")
	}
	s := testEngine(t, "assistant")
	t.Setenv("DEEPSEEK_API_KEY", key)
	s.cfg.Assistants[0].Tools = []string{"sample_number"}
	checkSampleTool(t, s)
}

// TestToolSelection 通过真实 ADK 和 MCP、合成模型验证工具过滤和单轮调用预算，禁止访问外部模型。
func TestToolSelection(t *testing.T) {
	t.Run("explicit", func(t *testing.T) { checkToolSelection(t, false) })
	t.Run("discovery", func(t *testing.T) { checkToolSelection(t, true) })
}

func checkToolSelection(t *testing.T, discover bool) {
	s := testEngine(t, "assistant")
	if discover {
		if !s.cfg.Assistants[0].AllowsTool("sample_number") {
			t.Fatal("后台入口未开启自动发现")
		}
	} else {
		s.cfg.Assistants[0].Tools = []string{"sample_number"}
	}
	s.cfg.Runtime.MaxLLMCalls = 2
	var calls atomic.Int32
	s.modelTransport = transport(func(req *http.Request) (*http.Response, error) {
		b, err := io.ReadAll(req.Body)
		if err != nil || bytes.Contains(b, []byte("second_number")) != discover || !bytes.Contains(b, []byte("sample_number")) {
			t.Error("模型可用工具不符合配置")
			return nil, contract.Invalid
		}
		delta := `{"role":"assistant","content":"42"}`
		reason := "stop"
		if calls.Add(1) == 1 {
			delta = `{"role":"assistant","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"sample_number","arguments":"{}"}}]}`
			reason = "tool_calls"
		}
		stream := `data: {"id":"sample","object":"chat.completion.chunk","choices":[{"index":0,"delta":` + delta + `,"finish_reason":null}]}

data: {"id":"sample","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"` + reason + `"}],"usage":{"prompt_tokens":8,"completion_tokens":2,"total_tokens":10}}

data: [DONE]

`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream)), Request: req}, nil
	})
	checkSampleTool(t, s)
	if calls.Load() != 2 {
		t.Fatal("调用次数不符合预算")
	}
}

// checkSampleTool 用同一组合成工具核对离线模型和显式开启的付费联调，未选择的工具不得进入模型。
func checkSampleTool(t *testing.T, s *Engine) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			ID     json.RawMessage
			Method string
			Params struct {
				ProtocolVersion string
				Name            string
			}
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || delegation.Verify(r.Header, r.URL.Path, body) != 1 || r.Header.Get("X-Run") == "" || json.Unmarshal(body, &m) != nil {
			w.WriteHeader(400)
			return
		}
		type obj = map[string]any
		var out obj
		switch m.Method {
		case "server/discover":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(obj{"jsonrpc": "2.0", "id": m.ID, "error": obj{"code": -32601, "message": "方法不存在"}})
			return
		case "initialize":
			out = obj{"protocolVersion": m.Params.ProtocolVersion, "capabilities": obj{"tools": obj{}}, "serverInfo": obj{"name": "synthetic", "version": "1.0.0"}}
		case "tools/list":
			out = obj{"tools": []obj{{"name": "second_number", "description": "第二个可用工具", "inputSchema": obj{"type": "object", "properties": obj{}}}, {"name": "sample_number", "description": "Return the example number", "inputSchema": obj{"type": "object", "properties": obj{}}}}}
		case "tools/call":
			if m.Params.Name != "sample_number" {
				t.Error("调用了未选择工具")
				w.WriteHeader(403)
				return
			}
			out = obj{"content": []obj{{"type": "text", "text": "42"}}}
		default:
			w.WriteHeader(202)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(obj{"jsonrpc": "2.0", "id": m.ID, "result": out})
	}))
	defer srv.Close()
	t.Setenv("AGENT_API", srv.URL)
	s.cfg.Assistants[0].Instruction = "只调用一次 sample_number 工具，用返回的数字回答。"
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	c, e := s.CreateSession(ctx, signed(&pb.CreateSessionRequest{RequestId: rand.Text(), Agent: "assistant"}))
	if e != nil {
		t.Fatal(e)
	}
	x, e := s.CreateRun(ctx, signed(&pb.CreateRunRequest{SessionId: c.Msg.Item.SessionId, RequestId: rand.Text(), Prompt: "请查询示例数字，只回复数字。"}))
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.change(ctx, "demo:1", x.Msg.Run.RunId, "", func(r *pb.Run, _ string) (bool, error) { r.State = "running"; return true, nil })
	if e != nil {
		t.Fatal(e)
	}
	err := s.generate(ctx, "demo:1", r)
	result, e := s.change(t.Context(), "demo:1", r.RunId, "", func(r *pb.Run, _ string) (bool, error) {
		r.State = "completed"
		if err != nil {
			r.State = "failed"
		}
		return true, nil
	})
	if e != nil || err != nil {
		t.Fatalf("生成失败 %T %T", e, err)
	}
	if strings.TrimSpace(result.Text) != "42" || len(result.Usage) != 2 || len(result.Tools) != 1 || result.Tools[0].State != "completed" {
		t.Fatalf("文本长度 %d，用量 %d，工具 %d", len(result.Text), len(result.Usage), len(result.Tools))
	}
}
