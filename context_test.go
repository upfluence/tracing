package tracing

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/upfluence/tracing/record"
)

func TestContext(t *testing.T) {
	var (
		bg = context.Background()

		tr, _, _ = newTestTracer()
		ctx, s   = tr.Start(bg, "foo")
	)

	assert.Equal(t, NoopSpan, SpanFromContext(bg))
	assert.Equal(t, record.SpanContext{}, SpanContextFromContext(bg))

	assert.Same(t, s, SpanFromContext(ctx))
	assert.Equal(t, sampledContext(1, 1), SpanContextFromContext(ctx))
}

func TestContextWithRemoteSpanContext(t *testing.T) {
	var (
		sc  = sampledContext(1, 1)
		ctx = ContextWithRemoteSpanContext(context.Background(), sc)

		want = sc
	)

	want.Remote = true

	assert.False(t, SpanFromContext(ctx).IsRecording())
	assert.Equal(t, want, SpanContextFromContext(ctx))
	assert.False(t, sc.Remote)
}
