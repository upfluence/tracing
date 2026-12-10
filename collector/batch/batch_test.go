package batch

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing/record"
)

type fakeBatchCollector struct {
	err   error
	block chan struct{}

	started chan struct{}
	calls   chan struct{}

	mu          sync.Mutex
	batches     [][]string
	hadDeadline bool
	closed      int
}

func newFake() *fakeBatchCollector {
	return &fakeBatchCollector{
		started: make(chan struct{}, 1),
		calls:   make(chan struct{}, 1000),
	}
}

func (f *fakeBatchCollector) Collect(ctx context.Context, ss []record.Span) error {
	select {
	case f.started <- struct{}{}:
	default:
	}

	if f.block != nil {
		<-f.block
	}

	var names = make([]string, len(ss))

	for i, s := range ss {
		names[i] = s.Name
	}

	_, ok := ctx.Deadline()

	f.mu.Lock()
	f.batches = append(f.batches, names)
	f.hadDeadline = ok
	f.mu.Unlock()

	f.calls <- struct{}{}

	return f.err
}

func (f *fakeBatchCollector) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.closed++

	return nil
}

func (f *fakeBatchCollector) got() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.batches
}

func wait(t *testing.T, ch <-chan struct{}) {
	t.Helper()

	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timeout")
	}
}

func spans(names ...string) []record.Span {
	var ss = make([]record.Span, len(names))

	for i, n := range names {
		ss[i] = record.Span{Name: n}
	}

	return ss
}

func collect(c interface{ Collect(record.Span) }, names ...string) {
	for _, s := range spans(names...) {
		c.Collect(s)
	}
}

func TestPolicyWithDefaults(t *testing.T) {
	for _, tt := range []struct {
		name string
		have Policy
		want Policy
	}{
		{
			name: "zero value",
			want: DefaultPolicy,
		},
		{
			name: "custom values are kept",
			have: Policy{
				MaxSpans:   10,
				MaxBytes:   100,
				MaxQueue:   20,
				FlushAfter: time.Second,
				Timeout:    time.Minute,
			},
			want: Policy{
				MaxSpans:   10,
				MaxBytes:   100,
				MaxQueue:   20,
				FlushAfter: time.Second,
				Timeout:    time.Minute,
			},
		},
		{
			name: "queue is at least a batch",
			have: Policy{MaxSpans: 4096},
			want: Policy{
				MaxSpans:   4096,
				MaxBytes:   DefaultPolicy.MaxBytes,
				MaxQueue:   4096,
				FlushAfter: DefaultPolicy.FlushAfter,
				Timeout:    DefaultPolicy.Timeout,
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.have.withDefaults())
		})
	}
}

func TestCloseExportsQueuedSpansInBatches(t *testing.T) {
	var (
		f = newFake()
		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 2, FlushAfter: time.Hour}),
		)
	)

	collect(c, "s1", "s2", "s3", "s4", "s5")

	require.NoError(t, c.Close())

	assert.Equal(t, [][]string{{"s1", "s2"}, {"s3", "s4"}, {"s5"}}, f.got())
	assert.True(t, f.hadDeadline)
}

func TestFullBatchIsExportedWithoutWaiting(t *testing.T) {
	var (
		f = newFake()
		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 2, FlushAfter: time.Hour}),
		)
	)

	collect(c, "s1", "s2")

	wait(t, f.calls)

	assert.Equal(t, [][]string{{"s1", "s2"}}, f.got())
	require.NoError(t, c.Close())
}

func TestIntervalExportsPartialBatch(t *testing.T) {
	var (
		f = newFake()
		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 100, FlushAfter: 10 * time.Millisecond}),
		)
	)

	collect(c, "s1")

	wait(t, f.calls)

	assert.Equal(t, [][]string{{"s1"}}, f.got())
	require.NoError(t, c.Close())
}

func TestQueueFullDropsSpans(t *testing.T) {
	var (
		f = newFake()

		mu   sync.Mutex
		errs []error

		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 1, MaxQueue: 2, FlushAfter: time.Hour}),
			WithErrorHandler(func(err error) {
				mu.Lock()
				defer mu.Unlock()

				errs = append(errs, err)
			}),
		)
	)

	f.block = make(chan struct{})

	collect(c, "s1")

	// The worker holds s1 while exporting: the queue is empty again.
	wait(t, f.started)

	collect(c, "s2", "s3", "s4", "s5")

	close(f.block)

	closeErr := c.Close()

	assert.Equal(t, [][]string{{"s1"}, {"s2"}, {"s3"}}, f.got())

	// The dropped spans are reported once, by the worker or by Close.
	mu.Lock()
	defer mu.Unlock()

	errs = append(errs, closeErr)

	var reported []error

	for _, err := range errs {
		if err != nil {
			reported = append(reported, err)
		}
	}

	require.Len(t, reported, 1)
	require.ErrorIs(t, reported[0], ErrQueueFull)
	assert.ErrorContains(t, reported[0], "2 spans dropped")
}

func TestExportErrorsAreReported(t *testing.T) {
	var (
		errBoom = errors.New("boom")

		f = newFake()

		reported = make(chan error, 1)

		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 2, FlushAfter: time.Hour}),
			WithErrorHandler(func(err error) { reported <- err }),
		)
	)

	f.err = errBoom

	collect(c, "s1", "s2")

	select {
	case err := <-reported:
		require.ErrorIs(t, err, errBoom)
		require.ErrorContains(t, err, "export 2 spans")
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timeout")
	}

	require.NoError(t, c.Close())
}

func TestClose(t *testing.T) {
	var (
		errBoom = errors.New("boom")

		f = newFake()
		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 10, FlushAfter: time.Hour}),
		)
	)

	f.err = errBoom

	collect(c, "s1")

	firstErr := c.Close()

	require.ErrorIs(t, firstErr, errBoom)

	// Closing again returns the same result without closing twice, and the
	// spans collected afterwards are ignored.
	collect(c, "s2")

	assert.Equal(t, firstErr, c.Close())
	assert.Equal(t, [][]string{{"s1"}}, f.got())
	assert.Equal(t, 1, f.closed)
}

func TestConcurrentCollect(t *testing.T) {
	var (
		f = newFake()
		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 50, MaxQueue: 10000, FlushAfter: time.Millisecond}),
		)

		wg sync.WaitGroup
	)

	wg.Add(8)

	for range 8 {
		go func() {
			defer wg.Done()

			for range 100 {
				c.Collect(record.Span{Name: "s"})
			}
		}()
	}

	wg.Wait()

	require.NoError(t, c.Close())

	var total int

	for _, batch := range f.got() {
		total += len(batch)

		assert.LessOrEqual(t, len(batch), 50)
	}

	assert.Equal(t, 800, total)
}

func sizeOfName(s record.Span) int { return len(s.Name) }

func TestSizeLimitCutsBatches(t *testing.T) {
	var (
		f = newFake()
		c = WrapBatchCollector(
			f,
			WithSizer(sizeOfName),
			WithPolicy(Policy{
				MaxSpans:   100,
				MaxBytes:   5,
				FlushAfter: time.Hour,
			}),
		)
	)

	// "toolong" is larger than MaxBytes and is exported alone.
	collect(c, "aa", "bb", "cc", "toolong", "d")

	require.NoError(t, c.Close())

	assert.Equal(t, [][]string{{"aa", "bb"}, {"cc"}, {"toolong"}, {"d"}}, f.got())
}

func TestSizeLimitExportsWithoutWaiting(t *testing.T) {
	var (
		f = newFake()
		c = WrapBatchCollector(
			f,
			WithSizer(sizeOfName),
			WithPolicy(Policy{
				MaxSpans:   100,
				MaxBytes:   4,
				FlushAfter: time.Hour,
			}),
		)
	)

	collect(c, "aa", "bb")

	wait(t, f.calls)

	assert.Equal(t, [][]string{{"aa", "bb"}}, f.got())
	require.NoError(t, c.Close())
}

func TestSizeLimitIgnoredWithoutSizer(t *testing.T) {
	var (
		f = newFake()
		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 100, MaxBytes: 1, FlushAfter: time.Hour}),
		)
	)

	collect(c, "aa", "bb", "cc")

	require.NoError(t, c.Close())

	assert.Equal(t, [][]string{{"aa", "bb", "cc"}}, f.got())
}

func TestFlushAfterIsTheAgeOfTheOldestSpan(t *testing.T) {
	var (
		f = newFake()
		c = WrapBatchCollector(
			f,
			WithPolicy(Policy{MaxSpans: 100, FlushAfter: 100 * time.Millisecond}),
		)
	)

	collect(c, "s1")

	time.Sleep(60 * time.Millisecond)

	collect(c, "s2")

	wait(t, f.calls)

	// s1 reached its age while s2 was queued: they leave together.
	assert.Equal(t, [][]string{{"s1", "s2"}}, f.got())

	collect(c, "s3")

	wait(t, f.calls)

	assert.Equal(t, [][]string{{"s1", "s2"}, {"s3"}}, f.got())
	require.NoError(t, c.Close())
}
