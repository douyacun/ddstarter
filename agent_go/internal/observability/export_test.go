package observability

import (
	"encoding/json"
	"errors"
	"fmt"
	"google.golang.org/genai"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pb "ddstarter/proto/gen/go/agent/v1"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// TestExportBoundary 核对 ADK 正文、原始用户、错误和工具参数不出现在导出数据中。
func TestExportBoundary(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(adkSpanProcessor{recorder}))
	tracer := &Tracer{provider.Tracer(scope), []byte("test"), false}
	r := &pb.Run{RunId: "run", SessionId: "session", Prompt: "hidden-question", Text: "hidden-answer", State: "completed"}
	ctx, end := tracer.Run(t.Context(), "dialogue", "hidden-account", "rev", r)
	_, s := provider.Tracer("gcp.vertex.agent").Start(ctx, "generate_content demo")
	s.SetAttributes(attribute.String("gen_ai.input.messages", "hidden-adk"), attribute.String("langfuse.observation.output", "hidden-tool"))
	s.RecordError(errors.New("hidden-event"))
	s.SetStatus(codes.Error, "hidden-status")
	s.End()
	end(r, nil)
	spans := recorder.Ended()
	if len(spans) != 2 {
		t.Fatal("缺少对话或模型记录")
	}
	for _, span := range spans {
		data := fmt.Sprint(span.Attributes(), span.Events(), span.Status())
		if strings.Contains(data, "hidden-") || !strings.Contains(data, "langfuse.trace.metadata.run_id") {
			t.Fatal("未隔离原始数据或丢失运行标识")
		}
	}
}

// TestA2UITrace 检查终态追踪关联、元数据白名单与错误脱敏。
func TestA2UITrace(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(adkSpanProcessor{rec}))
	tracer := &Tracer{provider.Tracer(scope), []byte("test"), false}
	r := &pb.Run{RunId: "run", SessionId: "session"}
	ctx, end := tracer.Run(t.Context(), "dialogue", "account", "rev", r)
	tracer.A2UI(ctx, testFrames("list_roles"))(nil)
	tracer.A2UI(FinishContext(t.Context(), ctx), testFrames("member_text"))(errors.New("hidden"))
	end(r, nil)
	spans := rec.Ended()
	if len(spans) != 3 {
		t.Fatal("卡片追踪数量异常")
	}
	for i, tool := range []string{"list_roles", "member_text"} {
		s := spans[i]
		data := fmt.Sprint(s.Attributes(), s.Status())
		if strings.Contains(data, "langfuse.observation.input") || strings.Contains(data, "langfuse.observation.output") || s.Name() != "a2ui.publish" || s.Parent().SpanID() != spans[2].SpanContext().SpanID() || !strings.Contains(data, tool) || !strings.Contains(data, "metadata.frames") || strings.Contains(data, "hidden") || (s.Status().Code == codes.Error) != (i == 1) {
			t.Fatal("卡片追踪关联或脱敏错误")
		}
	}
}

// TestOptionalTracing 未配置时不启用导出，配置不完整时不能发送凭据。
func TestOptionalTracing(t *testing.T) {
	for _, k := range []string{"LANGFUSE_BASE_URL", "LANGFUSE_PUBLIC_KEY", "LANGFUSE_SECRET_KEY"} {
		t.Setenv(k, "")
	}
	shutdown, tracer, err := Start(t.Context())
	if err != nil || tracer != nil {
		t.Fatal("默认不应启用导出")
	}
	shutdown()
	t.Setenv("LANGFUSE_SECRET_KEY", "secret")
	if _, _, err = Start(t.Context()); err == nil {
		t.Fatal("未拒绝缺项配置")
	}
	t.Setenv("LANGFUSE_PUBLIC_KEY", "public")
	t.Setenv("LANGFUSE_BASE_URL", "http://example.org")
	if _, _, err = Start(t.Context()); err == nil {
		t.Fatal("未拒绝远程明文导出")
	}
}

// TestSlowCollector 导出端卡住时业务仍能完成；关闭时刷新已排队的记录。
func TestSlowCollector(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "public" || p != "secret" || r.URL.Path != "/api/public/otel/v1/traces" || r.Header.Get("x-langfuse-ingestion-version") != "4" {
			t.Error("OTLP 协议不符")
		}
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		w.WriteHeader(400)
	}))
	defer srv.Close()
	t.Setenv("LANGFUSE_BASE_URL", srv.URL)
	t.Setenv("LANGFUSE_PUBLIC_KEY", "public")
	t.Setenv("LANGFUSE_SECRET_KEY", "secret")
	t.Setenv("OTEL_BSP_SCHEDULE_DELAY", "10")
	shutdown, tracer, err := Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer shutdown()
	defer close(release)
	r := &pb.Run{RunId: "demo", State: "completed"}
	_, finish := tracer.Run(t.Context(), "dialogue", "account", "rev", r)
	finish(r, nil)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("未收到异步导出")
	}
	done := make(chan struct{})
	go func() {
		_, finish := tracer.Run(t.Context(), "dialogue", "account", "rev", r)
		finish(r, nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("导出阻塞了业务")
	}
}

// TestCapturedContent 只有受控采集可写正文，保留调用关联并过滤附件、凭据和思考块。
func TestCapturedContent(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(adkSpanProcessor{rec}))
	tracer := &Tracer{provider.Tracer(scope), []byte("test"), true}
	r := &pb.Run{RunId: "demo", Prompt: "示例问题", Text: "示例回复", State: "completed"}
	ctx, end := tracer.Run(t.Context(), "dialogue", "account", "rev", r)
	model, span := provider.Tracer("gcp.vertex.agent").Start(ctx, "generate_content demo")
	CaptureRequest(model, []byte(`[{"role":"system","content":"示例系统指令"},{"role":"user","content":[{"type":"text","text":"Authorization: Bearer hidden-auth"},{"type":"image_url","image_url":{"url":"hidden-image"}}]},{"role":"tool","content":"{\"password\":\"hidden-password\",\"code\":42}"}]`))
	args := map[string]any{"apiKey": "hidden-key", "query": "example"}
	CaptureOutput(model, &genai.Content{Parts: []*genai.Part{{Text: "hidden-thinking", Thought: true}, {FunctionCall: &genai.FunctionCall{ID: "demo-call", Name: "lookup", Args: args}}}})
	span.End()
	end(r, nil)
	data := fmt.Sprint(rec.Ended()[0].Attributes(), rec.Ended()[1].Attributes())
	for _, item := range []string{"示例系统指令", "示例问题", "示例回复", "demo-call", "lookup", "example", "42", "langfuse.observation.input", "langfuse.observation.output"} {
		if !strings.Contains(data, item) {
			t.Errorf("缺少 %s", item)
		}
	}
	if strings.Contains(data, "hidden-") || args["apiKey"] != "hidden-key" {
		t.Fatal("泄露敏感内容或修改了原始参数")
	}
}

func TestContentLimit(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(adkSpanProcessor{rec}))
	tracer := &Tracer{provider.Tracer(scope), []byte("test"), true}
	r := &pb.Run{RunId: "demo", Prompt: strings.Repeat("中", maxContent)}
	_, end := tracer.Run(t.Context(), "dialogue", "account", "rev", r)
	end(r, nil)
	for _, a := range rec.Ended()[0].Attributes() {
		if a.Key == "langfuse.observation.input" {
			v := a.Value.AsString()
			if len(v) > maxContent || !json.Valid([]byte(v)) || !strings.Contains(v, "truncated") {
				t.Fatal("预览超限或 JSON 无效")
			}
			return
		}
	}
	t.Fatal("缺少预览")
}

// TestUIActionCapture 核验动作输入输出、关闭正文、确认等待和写入失败隔离。
func TestUIActionCapture(t *testing.T) {
	for _, tc := range []struct {
		state   string
		capture bool
		err     error
		want    string
	}{
		{"completed", true, nil, "公开结果"},
		{"waiting", true, nil, "公开结果"},
		{"failed", true, nil, "安全提示"},
		{"completed", true, errors.New("hidden-write"), "unknown"},
		{"completed", false, nil, ""},
	} {
		rec := tracetest.NewSpanRecorder()
		provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(adkSpanProcessor{rec}))
		tracer := &Tracer{provider.Tracer(scope), []byte("test"), tc.capture}
		r := &pb.Run{RunId: "demo", State: tc.state, Text: "动作回复", Reason: "安全提示"}
		ctx, end := tracer.Run(t.Context(), "ui_action", "account", "rev", r)
		args := map[string]any{"menus": []int{8}, "token": "hidden-token"}
		CaptureUIAction(ctx, "draft_role_menus", args, map[string]any{"name": "公开结果", "password": "hidden-password"}, r, tc.err)
		end(r, tc.err)
		var input, output string
		for _, a := range rec.Ended()[0].Attributes() {
			switch a.Key {
			case "langfuse.observation.input":
				input = a.Value.AsString()
			case "langfuse.observation.output":
				output = a.Value.AsString()
			}
		}
		if !tc.capture {
			if input != "" || output != "" {
				t.Fatal("关闭正文后仍有动作内容")
			}
			continue
		}
		success := tc.err == nil && tc.state != "failed"
		if !strings.Contains(input, "draft_role_menus") || !strings.Contains(input, `"menus":[8]`) || strings.Contains(input+output, "hidden-") || !strings.Contains(output, tc.want) || strings.Contains(output, "动作回复") != success || strings.Contains(output, "公开结果") != success {
			t.Errorf("动作采集异常 state=%s", tc.state)
		}
	}
}

func testFrames(tool string) []*pb.UIMessage {
	return []*pb.UIMessage{
		{ToolName: tool, Payload: []byte(`{"createSurface":{"surfaceId":"demo"}}`)},
		{ToolName: tool, Payload: []byte(`{"updateComponents":{"components":[]}}`)},
		{ToolName: tool, Fallback: "hidden-fallback", Payload: []byte(`{"updateDataModel":{"value":{"result":"{\"id\":42,\"password\":\"hidden-password\"}"}}}`)},
	}
}

// TestCardContent 核验正文仅写入发布子跨度、保持帧顺序，并隔离失败和敏感内容。
func TestCardContent(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(adkSpanProcessor{rec}))
	tracer := &Tracer{provider.Tracer(scope), []byte("test"), true}
	r := &pb.Run{RunId: "run", SessionId: "session"}
	ctx, end := tracer.Run(t.Context(), "dialogue", "account", "rev", r)
	frames := testFrames("list_roles")
	tracer.A2UI(ctx, frames)(nil)
	tracer.A2UI(FinishContext(t.Context(), ctx), frames)(errors.New("hidden-error"))
	end(r, nil)
	spans := rec.Ended()
	if len(spans) != 3 || !strings.Contains(string(frames[2].Payload), "hidden-password") {
		t.Fatal("追踪缺失或修改原始指令")
	}
	for i, s := range spans {
		var input, output string
		for _, a := range s.Attributes() {
			switch a.Key {
			case "langfuse.observation.input":
				input = a.Value.AsString()
			case "langfuse.observation.output":
				output = a.Value.AsString()
			}
		}
		if i == 2 {
			if input != "" || output != "" {
				t.Fatal("覆盖上层调用正文")
			}
			continue
		}
		if strings.Contains(input+output, "hidden-") || !strings.Contains(input, "list_roles") || !strings.Contains(input, "42") || !strings.Contains(input, "[redacted]") {
			t.Fatal("卡片输入丢失或敏感内容泄漏")
		}
		if i == 1 {
			if output != `{"failed":true}` {
				t.Fatal("失败时上报了未提交指令")
			}
			continue
		}
		var commands []map[string]json.RawMessage
		if json.Unmarshal([]byte(output), &commands) != nil || len(commands) != 3 || commands[0]["createSurface"] == nil || commands[1]["updateComponents"] == nil || commands[2]["updateDataModel"] == nil || !strings.Contains(output, "[redacted]") {
			t.Fatal("发布指令缺失或顺序错误")
		}
	}
}
