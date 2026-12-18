// Package mcps 构造独立的签名客户端并执行可信工具请求。
package mcps

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/delegation"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
)

// Actor 从引擎自己的用户键取出业务用户编号。
func Actor(u string) string { _, id, _ := strings.Cut(u, ":"); return id }

// Client 禁止内部委托跟随跳转离开配置地址。
func Client() *http.Client {
	return &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

type signedTransport struct{ owner, run string }

// RoundTrip 只为实际发送的 MCP 请求体签名，拒绝其他地址路径。
func (t signedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != "POST" || r.URL.Path != "/internal/agent/mcp" {
		return nil, contract.Invalid
	}
	b, e := io.ReadAll(r.Body)
	r.Body.Close()
	if e != nil {
		return nil, e
	}
	req := r.Clone(r.Context())
	delegation.Sign(req.Header, req.URL.Path, Actor(t.owner), t.run, b)
	req.Body = io.NopCloser(bytes.NewReader(b))
	req.ContentLength = int64(len(b))
	req.GetBody = nil
	return http.DefaultTransport.RoundTrip(req)
}

// Tools 为当前节点绑定操作者和运行编号，只开放声明且已授权的业务工具。
func Tools(u, id string, names []string) (tool.Toolset, io.Closer, error) {
	mc := Client()
	mc.Transport = signedTransport{u, id}
	set, err := mcptoolset.New(mcptoolset.Config{Transport: &mcp.StreamableClientTransport{
		Endpoint:   os.Getenv("AGENT_API") + "/internal/agent/mcp",
		HTTPClient: mc, DisableStandaloneSSE: true, MaxRetries: -1,
	}})
	if err != nil {
		return nil, nil, err
	}
	return tool.FilterToolset(set, tool.StringPredicate(names)), set.(io.Closer), nil
}

// CallUI 使用与 ADK 相同的项目签名和内部 MCP 入口。禁止重定向、重试和透传外部请求头。
func CallUI(ctx context.Context, u, id, name string, args map[string]any) ([]byte, error) {
	type obj = map[string]any
	b, e := json.Marshal(obj{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": obj{"name": name, "arguments": args}})
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", os.Getenv("AGENT_API")+"/internal/agent/mcp", bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	client := Client()
	client.Timeout = 8 * time.Second
	client.Transport = signedTransport{u, id}
	resp, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	var msg struct {
		ID     int
		Result struct {
			IsError           bool
			StructuredContent json.RawMessage
		}
	}
	body, e := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if e != nil || len(body) > 65536 || resp.StatusCode != 200 || json.Unmarshal(body, &msg) != nil || msg.ID != 1 || msg.Result.IsError {
		return nil, contract.Busy
	}
	return msg.Result.StructuredContent, nil
}
