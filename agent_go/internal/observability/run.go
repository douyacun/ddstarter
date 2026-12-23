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
	tracer trace.Tracer
	key    []byte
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
	return ctx, func(final *pb.Run, err error) {
		defer span.End()
		state := "unknown"
		if err == nil && final != nil {
			state = final.State
		}
		span.SetAttributes(attribute.String("langfuse.trace.metadata.status", state), attribute.String("langfuse.observation.metadata.status", state))
		switch state {
		case "failed", "interrupted", "unknown":
			span.SetStatus(codes.Error, state)
		}
	}
}

// Metadata 仅接收调用方指定的运行字段。
func Metadata(ctx context.Context, k, v string) {
	if v != "" {
		trace.SpanFromContext(ctx).SetAttributes(attribute.String("langfuse.trace.metadata."+k, v))
	}
}
