package baggage

import "context"

type contextKey struct{}

// ContextWith returns a context carrying the baggage.
func ContextWith(ctx context.Context, b Baggage) context.Context {
	return context.WithValue(ctx, contextKey{}, b)
}

// FromContext returns the baggage carried by the context, an empty baggage
// if there is none.
func FromContext(ctx context.Context) Baggage {
	b, _ := ctx.Value(contextKey{}).(Baggage)

	return b
}
