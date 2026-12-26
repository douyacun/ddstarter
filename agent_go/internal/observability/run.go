package observability

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	pb "ddstarter/proto/gen/go/agent/v1"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const scope = "agent_go"

// Tracer 管理项目内的运行追踪，空指针表示关闭。
type Tracer struct {
	tracer  trace.Tracer
	key     []byte
	capture bool
}
type runKey struct{}

// Run 为每次实际执行分配独立追踪，审批重试共享业务编号。
func (t *Tracer) Run(ctx context.Context, kind, user, revision string, r *pb.Run) (context.Context, func(*pb.Run, error)) {
	if t == nil {
		return ctx, func(*pb.Run, error) {}
	}
	mac := hmac.New(sha256.New, t.key)
	mac.Write([]byte(user))
	attrs := []attribute.KeyValue{
		attribute.String("langfuse.trace.name", kind), attribute.String("langfuse.session.id", r.SessionId),
		attribute.String("langfuse.user.id", hex.EncodeToString(mac.Sum(nil)[:16])),
		attribute.String("langfuse.trace.metadata.run_id", r.RunId),
		attribute.String("langfuse.trace.metadata.revision", revision),
	}
	ctx = context.WithValue(ctx, runKey{}, attrs)
	ctx, span := t.tracer.Start(ctx, kind, trace.WithNewRoot(), trace.WithAttributes(attrs...))
	if t.capture {
		ctx = context.WithValue(ctx, captureKey{}, true)
		if kind == "dialogue" && r.Prompt != "" {
			record(ctx, "input", r.Prompt)
		}
	}
	return ctx, func(final *pb.Run, err error) {
		defer span.End()
		state := "unknown"
		if err == nil && final != nil {
			state = final.State
			if kind == "dialogue" && final.Text != "" {
				record(ctx, "output", final.Text)
			}
		}
		span.SetAttributes(attribute.String("langfuse.trace.metadata.status", state), attribute.String("langfuse.observation.metadata.status", state))
		switch state {
		case "failed", "interrupted", "unknown":
			span.SetStatus(codes.Error, state)
		}
	}
}

// FinishContext 终态写入沿用工作线程的取消策略，只继承本轮追踪。
func FinishContext(worker, run context.Context) context.Context {
	attrs, ok := run.Value(runKey{}).([]attribute.KeyValue)
	if !ok {
		return worker
	}
	ctx := context.WithValue(trace.ContextWithSpan(worker, trace.SpanFromContext(run)), runKey{}, attrs)
	if run.Value(captureKey{}) == true {
		ctx = context.WithValue(ctx, captureKey{}, true)
	}
	return ctx
}

// A2UI 按一次卡片写入创建子跨度，开启采集时记录卡片数据与提交成功的指令。
func (t *Tracer) A2UI(ctx context.Context, frames []*pb.UIMessage) func(error) {
	attrs, ok := ctx.Value(runKey{}).([]attribute.KeyValue)
	if t == nil || !ok || len(frames) == 0 {
		return func(error) {}
	}
	tool := frames[0].GetToolName()
	child, span := t.tracer.Start(ctx, "a2ui.publish", trace.WithAttributes(attrs...), trace.WithAttributes(
		attribute.String("langfuse.observation.metadata.tool", tool),
		attribute.Int("langfuse.observation.metadata.frames", len(frames))))
	return func(err error) {
		captureCard(child, frames, err)
		status := "completed"
		if err != nil {
			status = "failed"
			span.SetStatus(codes.Error, "")
		}
		span.SetAttributes(attribute.String("langfuse.observation.metadata.status", status))
		span.End()
	}
}

// Metadata 仅接收调用方指定的运行字段。
func Metadata(ctx context.Context, k, v string) {
	if v != "" {
		trace.SpanFromContext(ctx).SetAttributes(attribute.String("langfuse.trace.metadata."+k, v))
	}
}
