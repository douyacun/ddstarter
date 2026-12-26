// Package models 适配 DeepSeek 模型传输。
package models

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"iter"
	"net/http"
	"os"
	"strconv"
	"time"

	"ddstarter/agent_go/internal/contract"
	"ddstarter/agent_go/internal/observability"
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
	llm, err := openaimodel.NewModel(ctx, name, &openaimodel.ClientConfig{API: openaimodel.APIChatCompletions, BaseURL: "https://api.deepseek.com/", APIKey: Key(), HTTPClient: client})
	if err != nil {
		return nil, err
	}
	return tracedModel{llm}, nil
}

// ADK 的 AfterModel 回调使用外层 Agent 上下文。在模型调用结束前记录最终消息，保持流式事件原样传递。
type tracedModel struct{ model.LLM }

func (m tracedModel) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		for ev, err := range m.LLM.GenerateContent(ctx, req, stream) {
			if err == nil && ev != nil && !ev.Partial {
				observability.CaptureOutput(ctx, ev.Content)
			}
			if !yield(ev, err) {
				return
			}
		}
	}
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
	observability.CaptureRequest(r.Context(), body["messages"])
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
