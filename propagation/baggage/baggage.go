// Package baggage propagates the baggage with the W3C baggage header.
package baggage

import (
	"context"

	"github.com/upfluence/tracing/baggage"
	"github.com/upfluence/tracing/propagation"
)

const header = "baggage"

type propagator struct{}

// NewPropagator returns the W3C Baggage propagator.
func NewPropagator() propagation.Propagator { return propagator{} }

func (propagator) Inject(ctx context.Context, c propagation.Carrier) {
	if b := baggage.FromContext(ctx); b.Len() > 0 {
		c.Set(header, b.String())
	}
}

// Extract replaces the baggage of ctx with the one read from the carrier.
// The context is returned as is when the header is missing or invalid.
func (propagator) Extract(ctx context.Context, c propagation.Carrier) context.Context {
	v := c.Get(header)

	if v == "" {
		return ctx
	}

	b, err := baggage.Parse(v)

	if err != nil {
		return ctx
	}

	return baggage.ContextWith(ctx, b)
}
