package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	pb "ddstarter/agent_go/gen/agent/v1"
	"ddstarter/agent_go/internal/delegation"
)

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
	s := testEngine(t)
	t.Setenv("DEEPSEEK_API_KEY", key)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			ID     json.RawMessage
			Method string
			Params struct{ ProtocolVersion string }
		}
		if json.NewDecoder(r.Body).Decode(&m) != nil {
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
			out = obj{"tools": []obj{{"name": "sample_number", "description": "Return the example number", "inputSchema": obj{"type": "object", "properties": obj{}}}}}
		case "tools/call":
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
	s.cfg.Assistants[0].Tools = []string{"sample_number"}
	s.cfg.Assistants[0].instruction = "只调用一次 sample_number 工具，用返回的数字回答。"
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
