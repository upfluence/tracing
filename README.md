# Upfluence Tracing

A small distributed tracing library for Go. It provides the interfaces to
instrument an application, and a `collector.Collector` interface that tracing
backends implement in their own repositories. Like [`stats`](../stats) and
[`log`](../log), the core has no dependency outside of the standard library.

## Features

- **Explicit tracer**: injected like a `stats.Scope`, no global state
- **W3C / OpenTelemetry compatible model**: 16-byte trace IDs, 8-byte span IDs,
  span kinds and status codes, so exporting to OTLP, Tempo or Jaeger is a thin
  mapping
- **Pluggable backends**: implement a single `Collect(record.Span)` method
- **Sampling**: always on/off, trace-ID ratio, parent based, entry points only
- **Propagation**: W3C `traceparent`, `tracestate` and `baggage`
- **Cheap when off**: no collector or an unsampled span costs no attribute
  allocation, and propagation keeps working
- **Log correlation**: add the trace and span IDs to `upfluence/log` records
- **Test helpers**: in-memory collector, deterministic IDs and clock

## Installation

```bash
go get github.com/upfluence/tracing
```

## Quick Start

```go
package main

import (
	"context"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/record"
)

func main() {
	tracer := tracing.NewTracer(
		tracing.WithCollector(newCollector()), // provided by a backend
		tracing.WithResource(record.String("service.name", "ecommerce-server")),
	)

	ctx, span := tracer.Start(
		context.Background(),
		"fetch_orders",
		tracing.WithKind(record.KindClient),
	)
	defer span.End()

	orders, err := fetchOrders(ctx)

	span.SetAttributes(record.Int("orders.count", len(orders)))

	if err != nil {
		span.RecordError(err)
		span.SetStatus(record.StatusError, "fetch failed")
	}
}
```

The parent span is read from the context: spans started from `ctx` are
children of `span`.

## Tracers

`tracing.NewTracer` takes the following options:

| Option | Description |
|---|---|
| `WithCollector(c)` | Receives the finished spans. Without it `NewTracer` returns `NoopTracer`. |
| `WithSampler(s)` | Default is `DefaultSampler`, `ParentBased(EntryPoint(AlwaysOn))`, see [Sampling](#sampling). |
| `WithResource(attrs...)` | Describes the producer, e.g. `service.name`. Set as `Span.Resource`. |
| `WithIDGenerator(g)` | Default is random. |
| `WithClock(c)` | Default is `time.Now`. |
| `WithStatsScope(s)` | Measures the sampler and the collector, see [Metrics](#metrics). By default nothing is measured. |

Child tracers work like `stats.Scope.Scope`: the name is appended with a dot
and the attributes are added to every span they create.

```go
orders := tracer.Tracer("shopify", record.String("provider", "shopify")).Tracer("orders")

_, span := orders.Start(ctx, "fetch") // Span.Scope == "shopify.orders"
```

## Spans

| Method | Description |
|---|---|
| `SetAttributes(...)` | Attributes with an empty key or invalid value are dropped, the last value of a key wins. |
| `AddEvent(name, attrs...)` | Timestamped annotation. |
| `RecordError(err, attrs...)` | Adds an `exception` event, does not change the status. |
| `SetStatus(code, description)` | The description is only kept for `StatusError`, `StatusUnset` is ignored and `StatusOK` is final. |
| `SetName(name)` | Renames the span. |
| `End(...)` | Hands the span to the collector. Later calls on the span do nothing. |
| `IsRecording()` | Use it to skip computing expensive attributes. |

Start options: `WithKind`, `WithAttributes`, `WithLinks`, `WithStartTime` and
`WithNewRoot` (ignore the parent found in the context). Spans are safe for
concurrent use.

Attributes hold a bool, int64, float64 or string. `record.Any` picks the type
from the value, and falls back to its `Error()`, `String()` or `fmt.Sprint`
representation. Pointers are dereferenced, and the attributes built from a nil
value are dropped.

## Sampling

```go
tracing.WithSampler(sampler.ParentBased(sampler.EntryPoint(sampler.Ratio(0.1))))
```

By default only the entry points of a service start a trace: the root spans
of kind server or consumer, i.e. the incoming requests and the processing of
messages or queued work. The other root spans, e.g. the calls made by a
background goroutine, are not recorded, and neither are their children nor the
services they call, which receive an unsampled trace context. Give a
background job a trace by starting each iteration as a consumer span, as
OpenTelemetry does for the processing of messages:

```go
ctx, span := tracer.Start(ctx, "crm.forwarder.flush", tracing.WithKind(record.KindConsumer))
```

| Sampler | Description |
|---|---|
| `sampler.AlwaysOn`, `sampler.AlwaysOff` | |
| `sampler.Ratio(f)` | Samples a fraction of the traces, decided only by the trace ID so every service takes the same decision. Ignores the parent. |
| `sampler.ParentBased(root, opts...)` | Follows the parent decision, delegates to `root` for root spans. Each of the four parent cases can be overridden. |
| `sampler.EntryPoint(s, opts...)` | Drops the root spans that are not entry points, i.e. not of the kinds given by `WithEntryPointKinds` (server and consumer by default). Delegates to `s` for the others. |
| `stats.NewSampler(s, scope)` | From `sampler/stats`. Counts the decisions of `s`, see [Metrics](#metrics). |

A sampler returns one of three decisions: `Drop`, `RecordOnly` (recorded, but
the sampled flag is not set for downstream services) or `RecordAndSample`.
Dropped spans still carry a span context so propagation works.

## Metrics

The metrics are recorded in the `upfluence/stats` scope given to the tracer and
to the batch collectors:

```go
tracer := tracing.NewTracer(
	tracing.WithCollector(batch.WrapBatchCollector(exporter, batch.WithScope(scope))),
	tracing.WithStatsScope(scope),
)
```

`WithStatsScope` wraps the sampler and the collector of the tracer with
`stats.NewSampler` of `sampler/stats` and `stats.NewCollector` of
`collector/stats`. Use these to measure only one of them, or one collector of
several, but not together with `WithStatsScope`: the spans would be counted
twice.

| Metric | Recorded by | Description |
|---|---|---|
| `tracing_sampling_decisions_total{decision,parent,kind}` | `sampler/stats` | Spans started, dropped ones included. `decision` is `drop`, `record_only` or `record_and_sample`, `parent` is `none`, `local` or `remote`. |
| `tracing_spans_collected_total` | `collector/stats` | Finished spans handed to the collector. |
| `tracing_batch_exported_spans_total{collector}` | `collector/batch` | Spans exported without an error. |
| `tracing_batch_dropped_spans_total{collector,reason}` | `collector/batch` | Spans lost. `reason` is `queue_full`, `export_failed` or `closed`, for the spans collected after `Close`. |
| `tracing_batch_queued_spans{collector}` | `collector/batch` | Spans waiting to be exported. |
| `tracing_batch_export_total{collector,status}` | `collector/batch` | Calls to the `BatchCollector`. `status` is `success` or `failed`. |
| `tracing_batch_export_duration_seconds{collector}` | `collector/batch` | Duration of these calls. |

To get the sampling rate of the traces started by a service, only look at the
`server` and `consumer` spans whose `parent` is `none`: the default sampler
drops the other root spans.

The metrics are registered in the root scope of the given scope, without its
namespace and tags, so that they have the same names in every application.

The `collector` label is set by `batch.WithName`, `default` otherwise. Give each
batch collector of an application its own name, or they overwrite the
`tracing_batch_queued_spans` of each other.

## Propagation

```go
var p = propagation.Composite(tracecontext.NewPropagator(), baggage.NewPropagator())
```

(`tracecontext` is `propagation/tracecontext`, `baggage` is
`propagation/baggage`.)

`Inject` writes the span context and the baggage of a context to a
`propagation.Carrier`, `Extract` reads them back. For HTTP, use the
[`ext/http`](#http) wrappers which do it for you. For other transports,
implement `propagation.Carrier` (`Get` and `Set`, with lowercase keys) over
the metadata; `propagation.MapCarrier` is backed by a map.

`Extract` never fails: an invalid header is ignored and the context is
returned as is.

## HTTP

`ext/http` wraps the standard library. Import it with an alias since its
name is `http`:

```go
import tracinghttp "github.com/upfluence/tracing/ext/http"
```

Server: `NewHandler` extracts the trace context and the baggage from the
request headers, starts a server span and puts it in the request context.

```go
srv := &http.Server{
	Handler: tracinghttp.NewHandler(mux, tracer),
}
```

`WithTraceIDHeader("X-Trace-Id")` returns the ID of the traces started by the
handler, sampled or not, in a response header, so that the clients can report
it. The callers sending a trace context already know it and don't get it.

Client: `NewTransport` starts a client span, a child of the span in the
request context, and injects the trace context and the baggage in the
request headers. The request given to the transport is not modified.

```go
client := &http.Client{
	Transport: tracinghttp.NewTransport(http.DefaultTransport, tracer),
}

req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

resp, err := client.Do(req)
```

The spans follow the OpenTelemetry HTTP conventions: the attributes are
`http.request.method`, `url.scheme`, `server.address`, `server.port`,
`url.path`, `http.route` and `http.response.status_code`. The query string
is never recorded. Client responses with a status of 400 or above, and
server responses with a status of 500 or above, set the span status to
error, as do transport errors. A handler that panics leaves its span
unended, so it is not collected. Spans are named after the method, and after the matched route
for a handler wrapping a `http.ServeMux` (`GET /orders/{id}`). A client span
ends when the response headers are received, not when the body is read.

Options, for both wrappers: `WithPropagator`, `WithSpanNameFormatter` and
`WithFilter` (to leave out requests such as health checks).
`tracinghttp.HeaderCarrier` adapts `http.Header` to a `propagation.Carrier`.

## Baggage

Application data that travels with the request, as per the W3C Baggage
specification. Unlike `TraceState`, which is reserved to tracing vendors,
baggage is meant to be read and written by applications.

```go
b, err := baggage.NewBaggage(baggage.Member{Key: "tenant", Value: "acme"})

ctx = baggage.ContextWith(ctx, b)

m, ok := baggage.FromContext(ctx).Get("tenant")
```

A `Baggage` is immutable: `Set` and `Delete` return a new value. Do not put
sensitive data in it, it is sent to every service the request goes through.

## Logs

`logextractor` adds the span identifiers to the records of a `upfluence/log`
logger, as the fields `tracing.trace_id` and `tracing.span_id`.

```go
logger := log.NewLogger(
	log.WithSink(sink),
	log.WithContextExtractor(
		logextractor.NewExtractor(logextractor.WithBaggageKeys("tenant")), // tracing.baggage.tenant
	),
)

logger.WithContext(ctx).Info("order fetched")
```

Only the baggage keys you list are logged.

## Implementing a collector

A backend implements `collector.Collector` in its own repository and only
imports `collector` and `record`:

```go
type Collector interface {
	io.Closer

	Collect(record.Span)
}
```

- `Collect` is called on the goroutine that ended the span and **must not
  block**. Buffer the spans and export them in the background, or drop them.
- The `record.Span` can be shared with other collectors, see
  `collector/multi`. Retain it if needed but treat it, and its slices, as
  read-only.
- `Close` flushes and releases the resources. Stop creating spans before
  closing the collector.

```go
type exporter struct {
	spans chan record.Span
	done  chan struct{}
}

func (e *exporter) Collect(s record.Span) {
	select {
	case e.spans <- s:
	default: // buffer full, drop the span
	}
}

func (e *exporter) Close() error {
	close(e.spans)
	<-e.done

	return nil
}
```

A backend that exports spans over the network only has to implement
`batch.BatchCollector` and wrap it with `batch.WrapBatchCollector`, which
does the buffering:

```go
type BatchCollector interface {
	Collect(context.Context, []record.Span) error
}

c := batch.WrapBatchCollector(
	exporter,
	batch.WithPolicy(batch.Policy{MaxSpans: 256, FlushAfter: 2 * time.Second}),
	batch.WithErrorHandler(func(err error) { logger.WithError(err).Error("export failed") }),
)
```

`Collect` only appends the span to a bounded queue and never blocks. A single
background goroutine exports a batch as soon as `MaxSpans` spans are queued,
or, when a size estimator is given with `batch.WithSizer`, as soon as
`MaxBytes` bytes are queued (a span larger than `MaxBytes` is exported
alone). A partial batch is exported once its oldest span has waited
`FlushAfter`. Each export is bounded by `Timeout`.
When the backend is too slow and `MaxQueue` spans are waiting, new spans are
dropped and `batch.ErrQueueFull` is reported to the error handler. `Close`
exports what is left and returns the errors, then closes the
`BatchCollector` if it implements `io.Closer`. `batch.DefaultPolicy` holds
the defaults, used for the zero fields of a policy.

`collector/multi.NewCollector(a, b)` sends every span to several collectors, and
`collector.NoopCollector` discards them. `collector/log.NewCollector(logger)` writes
each span as a log record, which is handy to check an instrumentation
without a tracing backend:

```go
tracer := tracing.NewTracer(
	tracing.WithCollector(logcollector.NewCollector(logger, logcollector.WithLevel(record.Info))),
)
```

## Testing

`tracingtest` provides an in-memory collector whose `Spans()` are sorted
deterministically, a sequential ID generator and a manual clock, so whole
spans can be asserted:

```go
var (
	c      = tracingtest.NewCollector()
	tracer = tracing.NewTracer(
		tracing.WithCollector(c),
		tracing.WithIDGenerator(tracingtest.NewIDGenerator()),
		tracing.WithClock(tracingtest.NewClock(t0)),
	)
)

_, span := tracer.Start(ctx, "foo")

span.End()

assert.Equal(t, []record.Span{{ /* ... */ }}, c.Spans())
```

## Packages

| Package | Description |
|---|---|
| `tracing` | `Tracer`, `Span`, options and context helpers |
| `record` | Data types: IDs, `SpanContext`, `TraceState`, `Attribute`, `Span`. Standard library only. |
| `collector` | The `Collector` interface and `NoopCollector` |
| `collector/batch` | Queues spans and exports them in batches to a `BatchCollector` |
| `collector/log` | Writes the spans to a `log.Logger`, for development |
| `collector/multi` | Fan-out to several collectors |
| `collector/stats` | Counts the spans handed to a collector |
| `sampler` | Sampling strategies |
| `sampler/stats` | Counts the decisions of a sampler |
| `baggage` | W3C baggage |
| `propagation` | `Propagator`, `Carrier`, `MapCarrier`, `Composite` |
| `propagation/tracecontext` | W3C `traceparent` and `tracestate` |
| `propagation/baggage` | W3C `baggage` header |
| `ext/http` | `http.RoundTripper` and `http.Handler` wrappers, `HeaderCarrier` |
| `logextractor` | `upfluence/log` integration |
| `tracingtest` | Test helpers |
