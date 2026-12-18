// Package models 适配 DeepSeek 模型传输。
package models

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"ddstarter/agent_go/internal/contract"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/openaimodel"
)

// Key 优先使用标准环境变量，兼容本地 shell 导出的小写名称。
func Key() string {
	if key := os.Getenv("DEEPSEEK_API_KEY"); key != "" {
		return key
	}
	return os.Getenv("deepseek_api_key")
}

// New 为当前节点创建 DeepSeek 模型，模型客户端不携带业务签名。
func New(ctx context.Context, name string, client *http.Client) (model.LLM, error) {
	return openaimodel.NewModel(ctx, name, &openaimodel.ClientConfig{API: openaimodel.APIChatCompletions, BaseURL: "https://api.deepseek.com/", APIKey: Key(), HTTPClient: client})
}

// Client 限定单次输出与请求超时。next 仅用于测试替换供应商传输。
func Client(next http.RoundTripper, timeout time.Duration, tokens int) *http.Client {
	if next == nil {
		next = http.DefaultTransport
	}
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: transport{next, tokens}}
}

type transport struct {
	next   http.RoundTripper
	tokens int
}

// RoundTrip 关闭思考模式以兼容多轮工具调用。
func (t transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != "POST" {
		return nil, contract.Invalid
	}
	b, e := io.ReadAll(r.Body)
	r.Body.Close()
	if e != nil {
		return nil, e
	}
	req := r.Clone(r.Context())
	var body map[string]json.RawMessage
	if json.Unmarshal(b, &body) != nil {
		return nil, contract.Invalid
	}
	body["thinking"] = json.RawMessage(`{"type":"disabled"}`)
	body["max_tokens"] = json.RawMessage(strconv.Itoa(t.tokens))
	delete(body, "max_completion_tokens")
	b, e = json.Marshal(body)
	if e != nil {
		return nil, e
	}
	req.Body = io.NopCloser(bytes.NewReader(b))
	req.ContentLength = int64(len(b))
	req.GetBody = nil
	return t.next.RoundTrip(req)
}
