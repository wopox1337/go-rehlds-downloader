package port

import (
	"context"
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

// Choice describes a menu option, not a component name supplied by the user.
// The telemetry adapter has its own fixed allowlist.
type Choice struct {
	ID    string
	State string
}

type choicesKey struct{}

func WithChoices(ctx context.Context, observe func([]Choice)) context.Context {
	return context.WithValue(ctx, choicesKey{}, observe)
}

func ObserveChoices(ctx context.Context, choices []Choice) {
	if fn, ok := ctx.Value(choicesKey{}).(func([]Choice)); ok {
		fn(choices)
	}
}
