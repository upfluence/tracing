package tracing

import (
	"context"
	"slices"
	"strings"

	collectorstats "github.com/upfluence/tracing/collector/stats"
	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
	samplerstats "github.com/upfluence/tracing/sampler/stats"
)

// Tracer creates spans.
type Tracer interface {
	// Start creates a span named name, child of the span carried by ctx if
	// any, and returns a context carrying the new span.
	Start(context.Context, string, ...SpanOption) (context.Context, Span)

	// Tracer returns a child tracer. The name is appended to the name of the
	// tracer, separated by a dot, and is set as the scope of the spans. The
	// attributes are added to all the spans it creates.
	Tracer(string, ...record.Attribute) Tracer
}

type noopTracer struct{}

// NoopTracer is a tracer recording nothing. The spans it starts carry the
// span context of their parent so that propagation keeps working.
var NoopTracer Tracer = noopTracer{}

func (noopTracer) Start(ctx context.Context, _ string, opts ...SpanOption) (context.Context, Span) {
	if newSpanOptions(opts).newRoot {
		return ctx, NoopSpan
	}

	return ctx, nonRecordingSpan{sc: SpanContextFromContext(ctx)}
}

func (t noopTracer) Tracer(string, ...record.Attribute) Tracer { return t }

type tracer struct {
	cfg *config

	scope string
	attrs []record.Attribute
}

// DefaultSampler is the sampler of the tracers created without WithSampler:
// the spans follow the decision of their parent, and only the entry points,
// the server and consumer spans, start a trace. The other root spans, e.g.
// the calls of a background goroutine, are not recorded, and neither are
// their children nor the services they call. A background job worth tracing
// starts each iteration as a consumer span.
var DefaultSampler = sampler.ParentBased(sampler.EntryPoint(sampler.AlwaysOn))

// NewTracer creates a tracer. If no collector is given the NoopTracer is
// returned.
func NewTracer(opts ...TracerOption) Tracer {
	var cfg = config{
		sampler: DefaultSampler,
		idGen:   randomIDGenerator{},
		clock:   systemClock{},
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	if cfg.collector == nil {
		return NoopTracer
	}

	if cfg.stats != nil {
		cfg.sampler = samplerstats.NewSampler(cfg.sampler, cfg.stats)
		cfg.collector = collectorstats.NewCollector(cfg.collector, cfg.stats)
	}

	return &tracer{cfg: &cfg}
}

func (t *tracer) Tracer(name string, attrs ...record.Attribute) Tracer {
	return &tracer{
		cfg:   t.cfg,
		scope: joinScope(t.scope, name),
		attrs: mergeAttributes(slices.Clone(t.attrs), attrs...),
	}
}

func (t *tracer) Start(ctx context.Context, name string, opts ...SpanOption) (context.Context, Span) {
	var (
		so     = newSpanOptions(opts)
		parent record.SpanContext
	)

	if !so.newRoot {
		parent = SpanContextFromContext(ctx)
	}

	traceID := parent.TraceID

	if !parent.IsValid() {
		parent = record.SpanContext{}
		traceID = t.cfg.idGen.NewTraceID()
	}

	attrs := mergeAttributes(slices.Clone(t.attrs), so.attrs...)

	res := t.cfg.sampler.ShouldSample(
		sampler.Parameters{
			ParentContext: parent,
			TraceID:       traceID,
			Name:          name,
			Kind:          so.kind,
			Attributes:    attrs,
			Links:         so.links,
		},
	)

	sc := record.SpanContext{
		TraceID:    traceID,
		SpanID:     t.cfg.idGen.NewSpanID(),
		TraceFlags: parent.TraceFlags.WithSampled(res.Decision.IsSampled()),
		TraceState: res.TraceState,
	}

	if !res.Decision.IsRecording() {
		s := nonRecordingSpan{sc: sc}

		return ContextWithSpan(ctx, s), s
	}

	if so.startTime.IsZero() {
		so.startTime = t.cfg.clock.Now()
	}

	s := &recordingSpan{
		cfg: t.cfg,
		data: record.Span{
			Name:        name,
			Kind:        so.kind,
			SpanContext: sc,
			Parent:      parent,
			StartTime:   so.startTime,
			Attributes:  mergeAttributes(attrs, res.Attributes...),
			Links:       slices.Clone(so.links),
			Scope:       t.scope,
			Resource:    t.cfg.resource,
		},
	}

	return ContextWithSpan(ctx, s), s
}

func joinScope(parent, name string) string {
	return strings.Join(
		slices.DeleteFunc([]string{parent, name}, func(s string) bool { return s == "" }),
		".",
	)
}
