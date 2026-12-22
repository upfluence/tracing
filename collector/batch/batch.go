// Package batch turns a collector receiving batches of spans into a
// collector.Collector. Collect only appends the span to a bounded queue; a
// background goroutine exports the queued spans, either when a full batch is
// available, by number of spans or by payload size, or when the oldest queued
// span has waited long enough.
//
// It is meant for backends that export spans over the network, so they do
// not have to handle buffering, timeouts and shutdown themselves.
package batch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/upfluence/stats"

	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/record"
)

// ErrQueueFull is reported to the error handler when spans were dropped
// because the queue was full, i.e. the backend is slower than the
// application produces spans.
var ErrQueueFull = errors.New("batch: queue full")

// BatchCollector receives batches of finished spans, typically to export
// them to a tracing backend. It is called by a single goroutine at a time.
// The context is canceled after Policy.Timeout.
//
// The spans can be retained but must be treated as read-only.
type BatchCollector interface { //nolint:revive // name given by the API
	Collect(context.Context, []record.Span) error
}

// Policy defines when spans are exported. Zero fields take the value of
// DefaultPolicy.
type Policy struct {
	// MaxSpans is the maximum number of spans of a batch. A batch is
	// exported as soon as this many spans are queued.
	MaxSpans int

	// MaxBytes is the maximum payload size of a batch, as estimated by the
	// function given to WithSizer. A batch is exported as soon as this many
	// bytes are queued, and a span is never added to a batch that it would
	// make exceed it, unless it is larger than MaxBytes on its own, in which
	// case it is exported alone. It is ignored without a sizer.
	MaxBytes int

	// MaxQueue is the maximum number of queued spans. Spans collected while
	// the queue is full are dropped. It is at least MaxSpans.
	MaxQueue int

	// FlushAfter is the maximum age of the oldest queued span: once it has
	// waited this long, the queued spans are exported even if the batch is
	// not full. A span waits at most this long before its export starts,
	// unless a previous export is slower.
	FlushAfter time.Duration

	// Timeout bounds each call to the BatchCollector.
	Timeout time.Duration
}

// DefaultPolicy is the policy used for the zero fields of a Policy.
var DefaultPolicy = Policy{
	MaxSpans:   512,
	MaxBytes:   4 * 1024 * 1024,
	MaxQueue:   2048,
	FlushAfter: 5 * time.Second,
	Timeout:    30 * time.Second,
}

func (p Policy) withDefaults() Policy {
	if p.MaxSpans <= 0 {
		p.MaxSpans = DefaultPolicy.MaxSpans
	}

	if p.MaxBytes <= 0 {
		p.MaxBytes = DefaultPolicy.MaxBytes
	}

	if p.MaxQueue <= 0 {
		p.MaxQueue = DefaultPolicy.MaxQueue
	}

	if p.MaxQueue < p.MaxSpans {
		p.MaxQueue = p.MaxSpans
	}

	if p.FlushAfter <= 0 {
		p.FlushAfter = DefaultPolicy.FlushAfter
	}

	if p.Timeout <= 0 {
		p.Timeout = DefaultPolicy.Timeout
	}

	return p
}

type entry struct {
	span record.Span
	size int
	at   time.Time
}

type batcher struct {
	bc      BatchCollector
	policy  Policy
	sizer   func(record.Span) int
	onError func(error)
	scope   stats.Scope
	name    string
	metrics queueMetrics

	mu          sync.Mutex
	queue       []entry
	queuedBytes int
	dropped     int
	closed      bool

	wake chan struct{}
	stop chan struct{}
	done chan struct{}

	closeOnce sync.Once
	closeErr  error
}

// Option configures the collector.
type Option func(*batcher)

// WithPolicy sets the policy deciding when spans are exported. Default is
// DefaultPolicy.
func WithPolicy(p Policy) Option {
	return func(b *batcher) { b.policy = p }
}

// WithSizer sets the function estimating the payload size of a span, which
// enables Policy.MaxBytes. The estimate should not be lower than the actual
// size. Default is no size limit.
func WithSizer(fn func(record.Span) int) Option {
	return func(b *batcher) { b.sizer = fn }
}

// WithErrorHandler sets the function called with the errors of the
// BatchCollector and with ErrQueueFull when spans were dropped. It is
// called from the background goroutine, never from Collect. Default is to
// print the error with the standard logger.
func WithErrorHandler(fn func(error)) Option {
	return func(b *batcher) { b.onError = fn }
}

// WithScope sets the stats scope of the metrics of the collector, prefixed
// with tracing_batch and labelled by collector, see WithName: the
// exported_spans_total and dropped_spans_total counters, the latter labelled
// by reason (queue_full, export_failed or closed), the queued_spans gauge, and
// the export_total counter, labelled by status, and export_duration_seconds
// histogram of the calls to the BatchCollector.
//
// They are registered in the root scope of s, without its namespace and tags,
// to have the same names in every application. Default is stats.NoopScope.
func WithScope(s stats.Scope) Option {
	return func(b *batcher) { b.scope = s }
}

// WithName sets the collector label of the metrics. The collectors of an
// application must have different names, otherwise they overwrite the
// queued_spans gauge of each other. Default is "default".
func WithName(n string) Option {
	return func(b *batcher) { b.name = n }
}

// WrapBatchCollector returns a collector queueing the spans and exporting
// them to bc in batches, see Policy.
//
// Closing the collector exports the queued spans, returning the errors of
// the exports, and then closes bc if it implements io.Closer. Spans
// collected after Close are ignored.
func WrapBatchCollector(bc BatchCollector, opts ...Option) collector.Collector {
	var b = batcher{
		bc: bc,
		onError: func(err error) {
			log.Printf("tracing: batch collector: %v", err)
		},
		scope: stats.NoopScope,
		name:  "default",
		wake:  make(chan struct{}, 1),
		stop:  make(chan struct{}),
		done:  make(chan struct{}),
	}

	for _, opt := range opts {
		opt(&b)
	}

	b.policy = b.policy.withDefaults()

	scope := b.scope.RootScope().Scope(
		"tracing_batch",
		map[string]string{"collector": b.name},
	)

	b.metrics = newQueueMetrics(scope)
	b.bc = instrumentCollector(b.bc, scope)

	go b.run()

	return &b
}

// Collect queues the span, or drops it if the queue is full. It never
// blocks.
func (b *batcher) Collect(s record.Span) {
	e := entry{span: s, at: time.Now()}

	if b.sizer != nil {
		e.size = b.sizer(s)
	}

	b.mu.Lock()

	if b.closed {
		b.mu.Unlock()

		b.metrics.closed.Inc()

		return
	}

	if len(b.queue) >= b.policy.MaxQueue {
		b.dropped++

		b.mu.Unlock()

		b.metrics.full.Inc()

		return
	}

	first := len(b.queue) == 0

	b.queue = append(b.queue, e)
	b.queuedBytes += e.size
	b.metrics.queued.Update(int64(len(b.queue)))

	wake := first || b.full()

	b.mu.Unlock()

	if wake {
		select {
		case b.wake <- struct{}{}:
		default:
		}
	}
}

// full reports whether a batch can be cut regardless of the age of the
// spans. b.mu must be held.
func (b *batcher) full() bool {
	return len(b.queue) >= b.policy.MaxSpans ||
		(b.sizer != nil && b.queuedBytes >= b.policy.MaxBytes)
}

func (b *batcher) Close() error {
	b.closeOnce.Do(func() { b.closeErr = b.close() })

	return b.closeErr
}

func (b *batcher) close() error {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()

	close(b.stop)
	<-b.done

	var errs []error

	for batch := b.take(true); batch != nil; batch = b.take(true) {
		errs = append(errs, b.export(batch))
	}

	errs = append(errs, b.droppedError())

	if c, ok := b.bc.(io.Closer); ok {
		errs = append(errs, c.Close())
	}

	return errors.Join(errs...)
}

func (b *batcher) run() {
	defer close(b.done)

	timer := time.NewTimer(b.policy.FlushAfter)

	defer timer.Stop()

	for {
		select {
		case <-b.stop:
			return
		case <-b.wake:
		case <-timer.C:
		}

		b.flush(false)

		timer.Reset(b.nextWait())
	}
}

// nextWait returns how long until the oldest queued span reaches
// FlushAfter, FlushAfter if the queue is empty.
func (b *batcher) nextWait() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(b.queue) == 0 {
		return b.policy.FlushAfter
	}

	return max(b.policy.FlushAfter-time.Since(b.queue[0].at), time.Millisecond)
}

// flush exports the batches that are ready: the full ones and the ones
// holding a span older than FlushAfter, or all of them if all is set.
func (b *batcher) flush(all bool) {
	for batch := b.take(all); batch != nil; batch = b.take(all) {
		if err := b.export(batch); err != nil {
			b.onError(err)
		}
	}

	if err := b.droppedError(); err != nil {
		b.onError(err)
	}
}

// take removes a batch from the queue, at most MaxSpans spans and, with a
// sizer, MaxBytes bytes unless the first span alone is larger. It returns nil
// if the queue is empty, or if the batch is not ready: it is not full, its
// oldest span is younger than FlushAfter and all is not set.
func (b *batcher) take(all bool) []record.Span {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(b.queue) == 0 {
		return nil
	}

	if !all && !b.full() &&
		time.Since(b.queue[0].at) < b.policy.FlushAfter {
		return nil
	}

	var (
		n     int
		bytes int
	)

	for n < len(b.queue) && n < b.policy.MaxSpans {
		if b.sizer != nil && n > 0 &&
			bytes+b.queue[n].size > b.policy.MaxBytes {
			break
		}

		bytes += b.queue[n].size
		n++
	}

	batch := make([]record.Span, n)

	for i := range n {
		batch[i] = b.queue[i].span
	}

	b.queue = slices.Delete(b.queue, 0, n)
	b.queuedBytes -= bytes
	b.metrics.queued.Update(int64(len(b.queue)))

	return batch
}

func (b *batcher) droppedError() error {
	b.mu.Lock()

	n := b.dropped
	b.dropped = 0

	b.mu.Unlock()

	if n == 0 {
		return nil
	}

	return fmt.Errorf("%w: %d spans dropped", ErrQueueFull, n)
}

func (b *batcher) export(batch []record.Span) error {
	ctx, cancel := context.WithTimeout(context.Background(), b.policy.Timeout)

	defer cancel()

	if err := b.bc.Collect(ctx, batch); err != nil {
		return fmt.Errorf("export %d spans: %w", len(batch), err)
	}

	return nil
}
