package sampler

import (
	"slices"

	"github.com/upfluence/tracing/record"
)

// DefaultEntryPointKinds are the kinds of the spans EntryPoint lets start a
// trace by default: the incoming requests and messages.
var DefaultEntryPointKinds = []record.Kind{record.KindServer, record.KindConsumer}

type entryPoint struct {
	sampler Sampler
	kinds   []record.Kind
}

// EntryPointOption configures EntryPoint.
type EntryPointOption func(*entryPoint)

// WithEntryPointKinds sets the kinds of the spans allowed to start a trace.
// Default is DefaultEntryPointKinds.
func WithEntryPointKinds(kinds ...record.Kind) EntryPointOption {
	return func(ep *entryPoint) { ep.kinds = slices.Clone(kinds) }
}

// EntryPoint returns a sampler only letting the entry points of a service
// start a trace: the root spans of the given kinds, server and consumer by
// default, i.e. the incoming requests and the processing of messages or
// queued work. The other root spans, e.g. the outgoing calls of a
// background goroutine, are dropped, and so are their children under
// ParentBased. The decision for the entry points, and for the spans with a
// parent, is delegated to s.
func EntryPoint(s Sampler, opts ...EntryPointOption) Sampler {
	var ep = entryPoint{sampler: s, kinds: DefaultEntryPointKinds}

	for _, opt := range opts {
		opt(&ep)
	}

	return ep
}

func (ep entryPoint) ShouldSample(p Parameters) Result {
	if p.ParentContext.IsValid() || slices.Contains(ep.kinds, p.Kind) {
		return ep.sampler.ShouldSample(p)
	}

	return Result{Decision: Drop, TraceState: p.ParentContext.TraceState}
}
