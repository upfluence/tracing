// Package stats measures the decisions of a sampler.
package stats

import (
	"sync"

	"github.com/upfluence/stats"

	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
)

const (
	decisionLabel = "decision"
	parentLabel   = "parent"
	kindLabel     = "kind"

	parentNone   = "none"
	parentLocal  = "local"
	parentRemote = "remote"
)

type decisionKey struct {
	decision sampler.Decision
	parent   string
	kind     record.Kind
}

type statsSampler struct {
	sampler   sampler.Sampler
	decisions stats.CounterVector

	mu sync.RWMutex

	// counters caches the counters of decisions, read each time a span
	// starts.
	counters map[decisionKey]stats.Counter
}

// NewSampler returns a sampler counting the decisions of s in the
// tracing_sampling_decisions_total counter, labelled by decision, parent
// (none, local or remote) and kind of the span. It is registered in the root
// scope of scope, without its namespace and tags, to have the same name in
// every application. Wrap the outermost sampler, the one given to the tracer,
// to count every span.
func NewSampler(s sampler.Sampler, scope stats.Scope) sampler.Sampler {
	return &statsSampler{
		sampler: s,
		decisions: scope.RootScope().Scope("tracing", nil).CounterVector(
			"sampling_decisions_total",
			[]string{decisionLabel, parentLabel, kindLabel},
		),
		counters: make(map[decisionKey]stats.Counter),
	}
}

func (ss *statsSampler) ShouldSample(p sampler.Parameters) sampler.Result {
	res := ss.sampler.ShouldSample(p)

	ss.counter(
		decisionKey{
			decision: res.Decision,
			parent:   parentType(p.ParentContext),
			kind:     p.Kind,
		},
	).Inc()

	return res
}

func (ss *statsSampler) counter(k decisionKey) stats.Counter {
	ss.mu.RLock()
	c, ok := ss.counters[k]
	ss.mu.RUnlock()

	if ok {
		return c
	}

	c = ss.decisions.WithLabels(k.decision.String(), k.parent, k.kind.String())

	ss.mu.Lock()
	ss.counters[k] = c
	ss.mu.Unlock()

	return c
}

func parentType(parent record.SpanContext) string {
	switch {
	case !parent.IsValid():
		return parentNone
	case parent.Remote:
		return parentRemote
	}

	return parentLocal
}
