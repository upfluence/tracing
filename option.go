package tracing

import (
	"time"

	"github.com/upfluence/stats"

	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
)

type config struct {
	collector collector.Collector
	sampler   sampler.Sampler
	resource  []record.Attribute
	idGen     IDGenerator
	clock     Clock
	stats     stats.Scope
}

// TracerOption configures a Tracer.
type TracerOption func(*config)

// WithCollector sets the collector receiving the finished spans. Without a
// collector NewTracer returns NoopTracer.
func WithCollector(c collector.Collector) TracerOption {
	return func(cfg *config) { cfg.collector = c }
}

// WithSampler sets the sampler deciding whether a span is recorded. Default
// is DefaultSampler.
func WithSampler(s sampler.Sampler) TracerOption {
	return func(cfg *config) { cfg.sampler = s }
}

// WithResource sets the attributes describing the entity producing the
// spans, e.g. the service name and version. They are set on every span as
// its Resource.
func WithResource(attrs ...record.Attribute) TracerOption {
	return func(cfg *config) {
		cfg.resource = mergeAttributes(cfg.resource, attrs...)
	}
}

// WithIDGenerator sets the generator of trace and span IDs.
func WithIDGenerator(g IDGenerator) TracerOption {
	return func(cfg *config) { cfg.idGen = g }
}

// WithClock sets the clock used to timestamp spans and events.
func WithClock(c Clock) TracerOption {
	return func(cfg *config) { cfg.clock = c }
}

// WithStatsScope measures the tracer in the root scope of the scope: its
// sampler and its collector are wrapped by the ones of the sampler/stats and
// collector/stats packages, whatever the order of the options. Do not also
// wrap them, the spans would be counted twice. By default nothing is measured.
func WithStatsScope(s stats.Scope) TracerOption {
	return func(cfg *config) { cfg.stats = s }
}

type spanOptions struct {
	kind      record.Kind
	attrs     []record.Attribute
	links     []record.Link
	startTime time.Time
	newRoot   bool
}

// SpanOption configures a span at start.
type SpanOption func(*spanOptions)

func newSpanOptions(opts []SpanOption) spanOptions {
	var so spanOptions

	for _, opt := range opts {
		opt(&so)
	}

	return so
}

// WithKind sets the kind of the span. Default is record.KindInternal.
func WithKind(k record.Kind) SpanOption {
	return func(so *spanOptions) { so.kind = k }
}

// WithAttributes sets attributes on the span at start, so that they are
// available to the sampler.
func WithAttributes(attrs ...record.Attribute) SpanOption {
	return func(so *spanOptions) { so.attrs = append(so.attrs, attrs...) }
}

// WithLinks links the span to other spans.
func WithLinks(links ...record.Link) SpanOption {
	return func(so *spanOptions) { so.links = append(so.links, links...) }
}

// WithStartTime sets the start time of the span. Default is the current
// time.
func WithStartTime(t time.Time) SpanOption {
	return func(so *spanOptions) { so.startTime = t }
}

// WithNewRoot makes the span the root of a new trace, ignoring the span
// found in the context.
func WithNewRoot() SpanOption {
	return func(so *spanOptions) { so.newRoot = true }
}

type endOptions struct {
	endTime time.Time
}

// EndOption configures a span when it ends.
type EndOption func(*endOptions)

// WithEndTime sets the end time of the span. Default is the current time.
func WithEndTime(t time.Time) EndOption {
	return func(eo *endOptions) { eo.endTime = t }
}
