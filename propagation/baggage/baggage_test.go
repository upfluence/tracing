package baggage

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing/baggage"
	"github.com/upfluence/tracing/propagation"
)

func TestInject(t *testing.T) {
	b, err := baggage.NewBaggage(
		baggage.Member{Key: "k1", Value: "a b"},
		baggage.Member{Key: "k2", Value: "v"},
	)

	require.NoError(t, err)

	for _, tt := range []struct {
		name string
		have baggage.Baggage
		want propagation.MapCarrier
	}{
		{
			name: "empty baggage",
			want: propagation.MapCarrier{},
		},
		{
			name: "members",
			have: b,
			want: propagation.MapCarrier{"baggage": "k1=a%20b,k2=v"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			carrier := propagation.MapCarrier{}

			NewPropagator().Inject(baggage.ContextWith(context.Background(), tt.have), carrier)

			assert.Equal(t, tt.want, carrier)
		})
	}
}

func TestExtract(t *testing.T) {
	var (
		existing, _ = baggage.NewBaggage(baggage.Member{Key: "old", Value: "1"})
		extracted   = mustBaggage(t, baggage.Member{Key: "k", Value: "a b"})
	)

	for _, tt := range []struct {
		name string
		have propagation.MapCarrier
		want baggage.Baggage
	}{
		{
			name: "no header keeps the existing baggage",
			have: propagation.MapCarrier{},
			want: existing,
		},
		{
			name: "invalid header keeps the existing baggage",
			have: propagation.MapCarrier{"baggage": "garbage"},
			want: existing,
		},
		{
			name: "header replaces the existing baggage",
			have: propagation.MapCarrier{"baggage": "k=a%20b"},
			want: extracted,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewPropagator().Extract(
				baggage.ContextWith(context.Background(), existing),
				tt.have,
			)

			assert.Equal(t, tt.want, baggage.FromContext(ctx))
		})
	}
}

func mustBaggage(t *testing.T, ms ...baggage.Member) baggage.Baggage {
	t.Helper()

	b, err := baggage.NewBaggage(ms...)

	require.NoError(t, err)

	return b
}
