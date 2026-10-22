package tracing_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/baggage"
	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/propagation"
	pbaggage "github.com/upfluence/tracing/propagation/baggage"
	"github.com/upfluence/tracing/propagation/tracecontext"
	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
	"github.com/upfluence/tracing/tracingtest"
)

func newExampleTracer() (tracing.Tracer, *tracingtest.Collector) {
	var c = tracingtest.NewCollector()

	return tracing.NewTracer(
		tracing.WithCollector(c),
		tracing.WithResource(record.String("service.name", "ecommerce-server")),
		tracing.WithIDGenerator(tracingtest.NewIDGenerator()),
		tracing.WithClock(
			tracingtest.NewClock(time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)),
		),
	), c
}

func Example() {
	tracer, c := newExampleTracer()

	ctx, span := tracer.Start(
		context.Background(),
		"fetch_orders",
		tracing.WithKind(record.KindClient),
	)

	span.SetAttributes(record.Int("orders.count", 3))

	_, child := tracer.Start(ctx, "decode")

	child.RecordError(errors.New("unexpected field"))
	child.SetStatus(record.StatusError, "decode failed")
	child.End()

	span.End()

	for _, s := range c.Spans() {
		fmt.Printf(
			"%s kind=%s span=%s parent=%s status=%s\n",
			s.Name,
			s.Kind,
			s.SpanContext.SpanID,
			s.Parent.SpanID,
			s.Status.Code,
		)
	}

	// Output:
	// decode kind=internal span=0000000000000002 parent=0000000000000001 status=error
	// fetch_orders kind=client span=0000000000000001 parent=0000000000000000 status=unset
}

func ExampleTracer_Tracer() {
	tracer, c := newExampleTracer()

	shopify := tracer.Tracer("shopify", record.String("provider", "shopify"))
	orders := shopify.Tracer("orders")

	_, span := orders.Start(context.Background(), "fetch")

	span.End()

	s := c.Spans()[0]

	fmt.Println(s.Scope, s.Attributes[0].Key, s.Attributes[0].Value)

	// Output:
	// shopify.orders provider shopify
}

func Example_propagation() {
	var (
		tracer, _ = newExampleTracer()

		p = propagation.Composite(tracecontext.NewPropagator(), pbaggage.NewPropagator())

		carrier = propagation.MapCarrier{}
	)

	// Client side: inject the span context and the baggage in the request.
	b, _ := baggage.NewBaggage(baggage.Member{Key: "tenant", Value: "acme"})

	ctx, span := tracer.Start(
		baggage.ContextWith(context.Background(), b),
		"call",
		tracing.WithKind(record.KindClient),
	)

	p.Inject(ctx, carrier)

	span.End()

	fmt.Println(carrier["traceparent"])
	fmt.Println(carrier["baggage"])

	// Server side: extract them and continue the trace.
	serverCtx := p.Extract(context.Background(), carrier)

	_, serverSpan := tracer.Start(
		serverCtx,
		"handle",
		tracing.WithKind(record.KindServer),
	)

	m, _ := baggage.FromContext(serverCtx).Get("tenant")

	fmt.Println(serverSpan.Context().TraceID, m.Value)

	// Output:
	// 00-00000000000000000000000000000001-0000000000000001-01
	// tenant=acme
	// 00000000000000000000000000000001 acme
}

func Example_sampling() {
	// Sample 10% of the traces and follow the decision of the caller when
	// there is one.
	_ = tracing.NewTracer(
		tracing.WithCollector(collector.NoopCollector),
		tracing.WithSampler(sampler.ParentBased(sampler.Ratio(0.1))),
	)
}
