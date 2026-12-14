package port

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

type diagnosticsKey struct{}

// WithDiagnostics attaches a run-local operational observer. The embedded
// service has no observer unless an entry point explicitly attaches one.
func WithDiagnostics(ctx context.Context, observe func(string, time.Duration, int, int)) context.Context {
	return context.WithValue(ctx, diagnosticsKey{}, observe)
}

// Observe reports a fixed phase label, elapsed time and aggregate counts.
// Do not pass names, locations, error messages or any other user input.
func Observe(ctx context.Context, phase string, elapsed time.Duration, total, failed int) {
	if fn, ok := ctx.Value(diagnosticsKey{}).(func(string, time.Duration, int, int)); ok {
		fn(phase, elapsed, total, failed)
	}
}

// Span contains timing and a run-local lane. Labels must be fixed operation
// codes and must never include input, paths, error strings or credentials.
type Span struct {
	Name      string
	Started   time.Time
	Elapsed   time.Duration
	Lane      int
	Failed    bool
	Cancelled bool
}

type spanObserver struct {
	close func(Span)
	lane  atomic.Int32
}
type spanObserverKey struct{}
type laneKey struct{}

func WithSpans(ctx context.Context, record func(Span)) context.Context {
	return context.WithValue(ctx, spanObserverKey{}, &spanObserver{close: record})
}

// BeginSpan records one timed operation. A concurrently dispatched operation
// gets its own lane, inherited by its child operations. Call end exactly once.
func BeginSpan(ctx context.Context, name string, parallel bool) (context.Context, func(error)) {
	o, ok := ctx.Value(spanObserverKey{}).(*spanObserver)
	if !ok {
		return ctx, func(error) {}
	}
	lane, _ := ctx.Value(laneKey{}).(int)
	if parallel {
		lane = 4 + int(o.lane.Add(1))
		ctx = context.WithValue(ctx, laneKey{}, lane)
	}
	if lane == 0 {
		lane = 3
	}
	started := time.Now()
	return ctx, func(err error) {
		cancelled := errors.Is(err, context.Canceled)
		o.close(Span{Name: name, Started: started, Elapsed: time.Since(started), Lane: lane, Failed: err != nil && !cancelled, Cancelled: cancelled})
	}
}
