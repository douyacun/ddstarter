// Package observability 为助手导出运行元数据和显式启用的脱敏内容。
package observability

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"ddstarter/agent_go/internal/config"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.36.0"
)

// Start 在 Runner 初始化前接入 ADK 使用的全局 TracerProvider。
// 导出在后台批量执行，退出时用独立超时刷新已完成的 spans。
func Start(ctx context.Context) (func(), *Tracer, error) {
	cfg, err := config.LoadLangfuse()
	if err != nil {
		return nil, nil, err
	}
	if cfg.TracesURL == "" {
		return func() {}, nil, nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte(cfg.PublicKey + ":" + cfg.SecretKey))
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(cfg.TracesURL),
		otlptracehttp.WithHeaders(map[string]string{
			"Authorization":                "Basic " + auth,
			"x-langfuse-ingestion-version": "4",
		}),
		otlptracehttp.WithHTTPClient(&http.Client{
			Timeout: 5 * time.Second,
			// 保证项目凭据只发往配置的 OTLP 端点。
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}),
	)
	if err != nil {
		return nil, nil, err
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewSchemaless(semconv.ServiceName(scope))),
		sdktrace.WithSpanProcessor(adkSpanProcessor{sdktrace.NewBatchSpanProcessor(exporter)}),
	)
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	return func() {
		otel.SetTracerProvider(previous)
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := provider.Shutdown(shutdown); err != nil {
			slog.Warn("Langfuse 追踪刷新失败")
		}
	}, &Tracer{provider.Tracer(scope), []byte(cfg.SecretKey), cfg.CaptureInput}, nil
}

// 只导出本次运行内的 ADK 和应用记录。原生事件、错误描述及属性可能包含原文。
type adkSpanProcessor struct{ sdktrace.SpanProcessor }

func (p adkSpanProcessor) OnStart(ctx context.Context, s sdktrace.ReadWriteSpan) {
	if s.InstrumentationScope().Name == "gcp.vertex.agent" {
		if attrs, ok := ctx.Value(runKey{}).([]attribute.KeyValue); ok {
			s.SetAttributes(attrs...)
			kind := "agent"
			switch {
			case strings.HasPrefix(s.Name(), "generate_content "):
				kind = "generation"
			case strings.HasPrefix(s.Name(), "execute_tool "):
				kind = "tool"
			}
			s.SetAttributes(attribute.String("langfuse.observation.type", kind))
		}
	}
	p.SpanProcessor.OnStart(ctx, s)
}

type filtered struct {
	sdktrace.ReadOnlySpan
	attrs []attribute.KeyValue
}

func (f filtered) Attributes() []attribute.KeyValue { return f.attrs }
func (f filtered) Events() []sdktrace.Event         { return nil }
func (f filtered) Status() sdktrace.Status {
	return sdktrace.Status{Code: f.ReadOnlySpan.Status().Code}
}
func (p adkSpanProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	switch s.InstrumentationScope().Name {
	case scope, "gcp.vertex.agent":
	default:
		return
	}
	var attrs []attribute.KeyValue
	linked := false
	for _, a := range s.Attributes() {
		k := string(a.Key)
		if k == "langfuse.trace.metadata.run_id" {
			linked = true
		}
		switch k {
		case "dd.capture.input", "dd.capture.output":
			attrs = append(attrs, attribute.String("langfuse.observation."+strings.TrimPrefix(k, "dd.capture."), a.Value.AsString()))
		case "langfuse.observation.metadata.tool", "langfuse.observation.metadata.frames", "langfuse.trace.name", "langfuse.user.id", "langfuse.session.id", "langfuse.observation.type", "langfuse.observation.metadata.status",
			"langfuse.trace.metadata.run_id", "langfuse.trace.metadata.revision", "langfuse.trace.metadata.status", "langfuse.trace.metadata.agent",
			"langfuse.trace.metadata.error", "langfuse.trace.metadata.decision", "langfuse.trace.metadata.source_run_id",
			"gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens", "gen_ai.request.model", "gen_ai.response.model", "gen_ai.agent.name", "gen_ai.tool.name":
			attrs = append(attrs, a)
		}
	}
	if linked {
		if s.Status().Code == codes.Error {
			attrs = append(attrs, attribute.String("langfuse.observation.level", "ERROR"))
		}
		p.SpanProcessor.OnEnd(filtered{s, attrs})
	}
}
