package observability

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	pb "ddstarter/proto/gen/go/agent/v1"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/genai"
)

type captureKey struct{}

const maxContent = 64 << 10

var privateField = regexp.MustCompile("(?i)password|passwd|secret|token|authorization|cookie|api[_-]?key|credential|signature|private[_-]?key|attachment|inline_data|image_url|base64|^dsn$")
var privateText = regexp.MustCompile(`(?i)(bearer\s+|(?:password|passwd|token|secret|api[_-]?key|authorization|cookie)["']?\s*[:=]\s*["']?(?:(?:bearer|basic)\s+)?)[^\s"',;]+|(?:sk-|pk-lf-)[a-z0-9_-]{10,}|data:[^\s,]+;base64,[a-z0-9+/=]+`)

// scrub 只处理序列化后的副本。工具参数和 MCP 文本可能嵌套 JSON。
func scrub(v any, depth int) any {
	if depth > 24 {
		return "[omitted]"
	}
	switch x := v.(type) {
	case map[string]any:
		for k, y := range x {
			if privateField.MatchString(k) {
				x[k] = "[redacted]"
			} else {
				x[k] = scrub(y, depth+1)
			}
		}
	case []any:
		for i, y := range x {
			x[i] = scrub(y, depth+1)
		}
	case string:
		s := strings.TrimSpace(x)
		if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
			var nested any
			if json.Unmarshal([]byte(s), &nested) == nil {
				b, _ := json.Marshal(scrub(nested, depth+1))
				return string(b)
			}
		}
		return privateText.ReplaceAllString(x, "[redacted]")
	}
	return v
}

// record 只向本轮受控 span 写入预览，不改变原始请求、工具对象或流式响应。
func record(ctx context.Context, field string, v any) {
	if ctx.Value(captureKey{}) != true || !trace.SpanFromContext(ctx).IsRecording() {
		return
	}
	b, err := json.Marshal(v)
	var snapshot any
	if err != nil || json.Unmarshal(b, &snapshot) != nil {
		return
	}
	b, err = json.Marshal(scrub(snapshot, 0))
	if err != nil {
		return
	}
	if len(b) > maxContent {
		n := maxContent / 2
		for !utf8.RuneStart(b[n]) {
			n--
		}
		b, _ = json.Marshal(map[string]any{"truncated": true, "preview": string(b[:n])})
	}
	trace.SpanFromContext(ctx).SetAttributes(attribute.String("dd.capture."+field, string(b)))
}

// CaptureRequest 读取实际发送的消息，忽略请求头、模型参数和二进制内容。
func CaptureRequest(ctx context.Context, raw json.RawMessage) {
	if ctx.Value(captureKey{}) != true {
		return
	}
	var messages []map[string]any
	if json.Unmarshal(raw, &messages) != nil {
		return
	}
	for _, m := range messages {
		for k := range m {
			switch k {
			case "role", "content", "name", "tool_calls", "tool_call_id":
			default:
				delete(m, k)
			}
		}
		if parts, ok := m["content"].([]any); ok {
			var texts []string
			for _, part := range parts {
				if p, ok := part.(map[string]any); ok && p["type"] == "text" {
					if text, ok := p["text"].(string); ok {
						texts = append(texts, text)
					}
				}
			}
			m["content"] = strings.Join(texts, "\n")
		}
	}
	record(ctx, "input", messages)
}

// CaptureOutput 只取最终可见回复和结构化工具调用，跳过思考及文件。
func CaptureOutput(ctx context.Context, c *genai.Content) {
	if ctx.Value(captureKey{}) != true || c == nil {
		return
	}
	var text strings.Builder
	var calls []any
	for _, p := range c.Parts {
		if p == nil || p.Thought {
			continue
		}
		text.WriteString(p.Text)
		if f := p.FunctionCall; f != nil {
			args, _ := json.Marshal(f.Args)
			calls = append(calls, map[string]any{"id": f.ID, "type": "function", "function": map[string]any{"name": f.Name, "arguments": string(args)}})
		}
	}
	msg := map[string]any{"role": "assistant", "content": text.String()}
	if len(calls) > 0 {
		msg["tool_calls"] = calls
	}
	if len(calls) > 0 || text.Len() > 0 {
		record(ctx, "output", []any{msg})
	}
}

// CaptureTool 使用 ADK 调用编号关联并行工具，不导出原始异常。
func CaptureTool(ctx agent.Context, t tool.Tool, args, result map[string]any, err error) (map[string]any, error) {
	if ctx.Value(captureKey{}) == true {
		if args == nil {
			args = map[string]any{}
		}
		record(ctx, "input", args)
		var content any = result
		if err != nil {
			content = map[string]bool{"failed": true}
		}
		record(ctx, "output", map[string]any{"role": "tool", "tool_call_id": ctx.FunctionCallID(), "name": t.Name(), "content": content})
	}
	return nil, nil
}

// CaptureUIAction 记录实际调用参数和已保存的公开结果。失败或提交不明时不发送工具响应和异常。
func CaptureUIAction(ctx context.Context, name string, args map[string]any, result any, final *pb.Run, err error) {
	if ctx.Value(captureKey{}) != true {
		return
	}
	record(ctx, "input", map[string]any{"name": name, "arguments": args})
	output := map[string]any{"state": "unknown"}
	if err == nil && final != nil {
		output["state"] = final.State
		switch final.State {
		case "completed", "waiting":
			output["result"] = result
			output["text"] = final.Text
		case "failed":
			output["reason"] = final.Reason
		}
	}
	record(ctx, "output", output)
}

// captureCard 只读取服务端投影后的数据和有序 JSON 指令，不采集原始 MCP 响应或回退文案。
func captureCard(ctx context.Context, frames []*pb.UIMessage, err error) {
	if ctx.Value(captureKey{}) != true || !trace.SpanFromContext(ctx).IsRecording() {
		return
	}
	var model struct {
		UpdateDataModel struct{ Value json.RawMessage }
	}
	if json.Unmarshal(frames[len(frames)-1].GetPayload(), &model) != nil || len(model.UpdateDataModel.Value) == 0 {
		return
	}
	record(ctx, "input", map[string]any{"tool": frames[0].GetToolName(), "data": model.UpdateDataModel.Value})
	if err != nil {
		record(ctx, "output", map[string]bool{"failed": true})
		return
	}
	commands := make([]json.RawMessage, len(frames))
	for i, frame := range frames {
		commands[i] = frame.GetPayload()
	}
	record(ctx, "output", commands)
}
