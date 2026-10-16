package tracing

import (
	"encoding/binary"
	"math/rand/v2"
	"time"

	"github.com/upfluence/tracing/record"
)

// Clock provides the current time. It is compatible with timeutil.Clock.
type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// IDGenerator generates the identifiers of the traces and the spans. The
// generated identifiers must be valid and, for trace IDs, uniformly random
// for the Ratio sampler to be accurate. Implementations must be safe for
// concurrent use.
type IDGenerator interface {
	NewTraceID() record.TraceID
	NewSpanID() record.SpanID
}

type randomIDGenerator struct{}

func (randomIDGenerator) NewTraceID() record.TraceID {
	var id record.TraceID

	for !id.IsValid() {
		binary.BigEndian.PutUint64(id[:8], rand.Uint64()) //nolint:gosec
		binary.BigEndian.PutUint64(id[8:], rand.Uint64()) //nolint:gosec
	}

	return id
}

func (randomIDGenerator) NewSpanID() record.SpanID {
	var id record.SpanID

	for !id.IsValid() {
		binary.BigEndian.PutUint64(id[:], rand.Uint64()) //nolint:gosec
	}

	return id
}
