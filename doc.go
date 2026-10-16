// Package tracing provides the interfaces to instrument an application with
// distributed traces.
//
// A Tracer creates Spans. Finished spans are handed to a
// collector.Collector, which is implemented by the tracing backends. The
// tracer is injected explicitly, there is no global tracer, the same way a
// stats.Scope is: only the parent span is read from the context.
//
//	tracer := tracing.NewTracer(
//		tracing.WithCollector(c),
//		tracing.WithResource(record.String("service.name", "ecommerce-server")),
//	)
//
//	ctx, span := tracer.Start(ctx, "fetch_orders", tracing.WithKind(record.KindClient))
//	defer span.End()
//
//	span.SetAttributes(record.Int("orders.count", n))
//
// When no collector is configured, or when a span is not sampled, the
// returned span records nothing but still carries a span context so that
// propagation keeps working.
package tracing
