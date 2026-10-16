package tracing

import (
	"context"

	"github.com/upfluence/tracing/record"
)

type spanKey struct{}

// ContextWithSpan returns a context carrying the span, which becomes the
// parent of the spans started from it.
func ContextWithSpan(ctx context.Context, s Span) context.Context {
	return context.WithValue(ctx, spanKey{}, s)
}

// SpanFromContext returns the span carried by the context or NoopSpan if
// there is none.
func SpanFromContext(ctx context.Context) Span {
	if s, ok := ctx.Value(spanKey{}).(Span); ok {
		return s
	}

	return NoopSpan
}

// SpanContextFromContext returns the span context of the span carried by the
// context. It is invalid if there is none.
func SpanContextFromContext(ctx context.Context) record.SpanContext {
	return SpanFromContext(ctx).Context()
}

// ContextWithRemoteSpanContext returns a context whose parent is the given
// span context, flagged as remote. It is meant for propagators that extract
// the span context of an incoming request.
func ContextWithRemoteSpanContext(
	ctx context.Context,
	sc record.SpanContext,
) context.Context {
	sc.Remote = true

	return ContextWithSpan(ctx, nonRecordingSpan{sc: sc})
}
