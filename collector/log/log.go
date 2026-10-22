// Package log provides a collector writing the finished spans to a
// log.Logger. It is meant for development and for debugging instrumentation
// without a tracing backend.
//
// Each span is logged as one record whose fields describe it:
//
//	tracing.name, tracing.trace_id, tracing.span_id, tracing.parent_span_id,
//	tracing.kind, tracing.status, tracing.status_description,
//	tracing.duration, tracing.scope and one tracing.attributes.<key> field
//	per attribute.
//
// Empty values, the parent of root spans for example, are omitted. Events,
// links and the resource are not logged.
package log

import (
	"github.com/upfluence/log"
	logrecord "github.com/upfluence/log/record"

	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/record"
)

const (
	nameKey              = "tracing.name"
	traceIDKey           = "tracing.trace_id"
	spanIDKey            = "tracing.span_id"
	parentSpanIDKey      = "tracing.parent_span_id"
	kindKey              = "tracing.kind"
	statusKey            = "tracing.status"
	statusDescriptionKey = "tracing.status_description"
	durationKey          = "tracing.duration"
	scopeKey             = "tracing.scope"
	attributeKeyPrefix   = "tracing.attributes."
)

type logCollector struct {
	logger log.Logger
	level  logrecord.Level
}

// Option configures the collector.
type Option func(*logCollector)

// WithLevel sets the level of the records. Default is logrecord.Debug since
// a record is written for every span.
func WithLevel(lvl logrecord.Level) Option {
	return func(c *logCollector) { c.level = lvl }
}

// NewCollector returns a collector logging each span with the logger. The sink of the
// logger must not block, as Collect is called when the span ends. Closing
// the collector does not close the logger.
func NewCollector(l log.Logger, opts ...Option) collector.Collector {
	var c = logCollector{logger: l, level: logrecord.Debug}

	for _, opt := range opts {
		opt(&c)
	}

	return &c
}

func (c *logCollector) Close() error { return nil }

func (c *logCollector) Collect(s record.Span) {
	c.logger.WithFields(fields(s)...).Logf(c.level, "span %q finished", s.Name)
}

func fields(s record.Span) []logrecord.Field {
	fs := []logrecord.Field{
		logrecord.StringField{Key: nameKey, Value: s.Name},
		logrecord.StringField{Key: traceIDKey, Value: s.SpanContext.TraceID.String()},
		logrecord.StringField{Key: spanIDKey, Value: s.SpanContext.SpanID.String()},
	}

	if s.Parent.IsValid() {
		fs = append(
			fs,
			logrecord.StringField{Key: parentSpanIDKey, Value: s.Parent.SpanID.String()},
		)
	}

	fs = append(
		fs,
		logrecord.StringField{Key: kindKey, Value: s.Kind.String()},
		logrecord.StringField{Key: statusKey, Value: s.Status.Code.String()},
	)

	if s.Status.Description != "" {
		fs = append(
			fs,
			logrecord.StringField{Key: statusDescriptionKey, Value: s.Status.Description},
		)
	}

	fs = append(
		fs,
		logrecord.StringField{Key: durationKey, Value: s.Duration().String()},
	)

	if s.Scope != "" {
		fs = append(fs, logrecord.StringField{Key: scopeKey, Value: s.Scope})
	}

	for _, a := range s.Attributes {
		fs = append(fs, attributeField(attributeKeyPrefix+a.Key, a.Value))
	}

	return fs
}

func attributeField(k string, v record.Value) logrecord.Field {
	switch v.Type() {
	case record.TypeBool:
		return logrecord.BoolField{Key: k, Value: v.AsBool()}
	case record.TypeInt64:
		return logrecord.Int64Field{Key: k, Value: v.AsInt64()}
	case record.TypeFloat64:
		return logrecord.Float64Field{Key: k, Value: v.AsFloat64()}
	}

	return logrecord.StringField{Key: k, Value: v.String()}
}
