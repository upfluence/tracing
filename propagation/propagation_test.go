package propagation_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/baggage"
	"github.com/upfluence/tracing/propagation"
	pbaggage "github.com/upfluence/tracing/propagation/baggage"
	"github.com/upfluence/tracing/propagation/tracecontext"
	"github.com/upfluence/tracing/record"
)

func TestMapCarrier(t *testing.T) {
	c := propagation.MapCarrier{}

	assert.Empty(t, c.Get("foo"))

	c.Set("foo", "bar")

	assert.Equal(t, "bar", c.Get("foo"))
}

func TestComposite(t *testing.T) {
	var (
		p = propagation.Composite(tracecontext.NewPropagator(), pbaggage.NewPropagator())

		sc = record.SpanContext{
			TraceID:    record.TraceID{15: 1},
			SpanID:     record.SpanID{7: 1},
			TraceFlags: record.FlagsSampled,
		}
		ctx = tracing.ContextWithRemoteSpanContext(context.Background(), sc)

		carrier = propagation.MapCarrier{}
	)

	b, err := baggage.NewBaggage(baggage.Member{Key: "k", Value: "v"})

	require.NoError(t, err)

	p.Inject(baggage.ContextWith(ctx, b), carrier)

	assert.Equal(
		t,
		propagation.MapCarrier{
			"traceparent": "00-00000000000000000000000000000001-0000000000000001-01",
			"baggage":     "k=v",
		},
		carrier,
	)

	got := p.Extract(context.Background(), carrier)

	sc.Remote = true

	assert.Equal(t, sc, tracing.SpanContextFromContext(got))
	assert.Equal(t, b, baggage.FromContext(got))
}

func TestCompositeSingle(t *testing.T) {
	assert.Equal(
		t,
		tracecontext.NewPropagator(),
		propagation.Composite(tracecontext.NewPropagator()),
	)
}
