package observability

import (
	"errors"
	"fmt"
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
	tracer := &Tracer{provider.Tracer(scope), []byte("test")}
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
