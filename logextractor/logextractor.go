// Package logextractor correlates logs with traces: it provides a
// log.ContextExtractor adding the identifiers of the current span, and
// optionally some baggage members, to the records of a logger.
//
//	logger := log.NewLogger(
//		log.WithSink(sink),
//		log.WithContextExtractor(logextractor.NewExtractor()),
//	)
//
//	logger.WithContext(ctx).Info("order fetched")
package logextractor

import (
	"context"

	"github.com/upfluence/log"
	logrecord "github.com/upfluence/log/record"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/baggage"
)

const (
	// TraceIDKey is the key of the field holding the trace ID.
	TraceIDKey = "tracing.trace_id"

	// SpanIDKey is the key of the field holding the span ID.
	SpanIDKey = "tracing.span_id"

	// BaggageKeyPrefix is prepended to the key of the baggage members to
	// build the key of their field.
	BaggageKeyPrefix = "tracing.baggage."
)

type extractor struct {
	baggageKeys []string
}

// Option configures the extractor.
type Option func(*extractor)

// WithBaggageKeys adds the members of the baggage with the given keys to the
// records, in fields keyed by BaggageKeyPrefix followed by the key. Absent
// members are skipped. Only the listed members are logged since baggage can
// carry data that should not end up in logs.
func WithBaggageKeys(keys ...string) Option {
	return func(e *extractor) { e.baggageKeys = append(e.baggageKeys, keys...) }
}

// NewExtractor returns a log.ContextExtractor adding the fields tracing.trace_id and tracing.span_id
// of the span carried by the context, nothing if there is none. The fields
// are added whatever the level of the record.
func NewExtractor(opts ...Option) log.ContextExtractor {
	var e extractor

	for _, opt := range opts {
		opt(&e)
	}

	return e
}

func (e extractor) Extract(ctx context.Context, _ logrecord.Level) []logrecord.Field {
	var fs []logrecord.Field

	if sc := tracing.SpanContextFromContext(ctx); sc.IsValid() {
		fs = append(
			fs,
			logrecord.StringField{Key: TraceIDKey, Value: sc.TraceID.String()},
			logrecord.StringField{Key: SpanIDKey, Value: sc.SpanID.String()},
		)
	}

	if len(e.baggageKeys) == 0 {
		return fs
	}

	b := baggage.FromContext(ctx)

	for _, k := range e.baggageKeys {
		if m, ok := b.Get(k); ok {
			fs = append(
				fs,
				logrecord.StringField{Key: BaggageKeyPrefix + k, Value: m.Value},
			)
		}
	}

	return fs
}
