// Package propagation defines how the trace context and the baggage are
// carried across process boundaries, e.g. in HTTP headers or in RPC
// metadata.
package propagation

import "context"

// Carrier is the medium holding the propagated values, typically headers
// or metadata. Keys are lowercase.
type Carrier interface {
	// Get returns the value associated with the key, an empty string if
	// there is none.
	Get(string) string

	// Set sets the value associated with the key.
	Set(string, string)
}

// Propagator injects values of a context into a carrier and extracts them
// back.
type Propagator interface {
	// Inject writes the values of ctx to the carrier. It does nothing if
	// there is nothing to propagate.
	Inject(context.Context, Carrier)

	// Extract returns a context derived from ctx and holding the values read
	// from the carrier. Invalid values are ignored: it returns ctx as is
	// rather than failing the request.
	Extract(context.Context, Carrier) context.Context
}

// MapCarrier is a Carrier backed by a map.
type MapCarrier map[string]string

func (mc MapCarrier) Get(k string) string    { return mc[k] }
func (mc MapCarrier) Set(k string, v string) { mc[k] = v }

type composite []Propagator

// Composite returns a propagator calling all the given propagators in order.
func Composite(ps ...Propagator) Propagator {
	if len(ps) == 1 {
		return ps[0]
	}

	return composite(ps)
}

func (c composite) Inject(ctx context.Context, carrier Carrier) {
	for _, p := range c {
		p.Inject(ctx, carrier)
	}
}

func (c composite) Extract(ctx context.Context, carrier Carrier) context.Context {
	for _, p := range c {
		ctx = p.Extract(ctx, carrier)
	}

	return ctx
}
