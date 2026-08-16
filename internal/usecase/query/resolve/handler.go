package resolve

import (
	"context"
	"errors"
	"log/slog"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// Handler resolves explicit component requirements into a deterministic graph
// of concrete versions. It is pure domain work: the resolver performs no
// network or filesystem side effects, so this query is safe for preview and
// dry-run flows.
type Handler struct {
	resolver *entity.Resolver
}

// NewHandler creates a resolve query handler. resolver is optional: when it is
// nil any query fails (resolution is unavailable).
func NewHandler(resolver *entity.Resolver) *Handler {
	return &Handler{resolver: resolver}
}

// Handle resolves the query. Cancellation is honoured up front so a cancelled
// context fails fast before the (pure, short) resolution runs. Failures are the
// typed resolver sentinels (ErrUnknownComponent, ErrIncompatibleTarget,
// ErrUnsatisfiable, ErrVersionNotFound, ErrVersionYanked, ErrDependencyCycle,
// ErrNoComponents).
func (h *Handler) Handle(ctx context.Context, q Query) (entity.Resolution, error) {
	if h.resolver == nil {
		return entity.Resolution{}, errors.New("dependency resolution is not available")
	}
	if err := ctx.Err(); err != nil {
		return entity.Resolution{}, err
	}
	resolution, err := h.resolver.Resolve(entity.ResolutionRequest{
		Requirements: q.Requirements,
		Target:       q.Target,
	})
	if err != nil {
		slog.Error("dependency resolution failed", "requirements", len(q.Requirements), "error", err)
		return entity.Resolution{}, err
	}
	slog.Info("dependency resolution succeeded", "resolved", len(resolution.Components), "requirements", len(q.Requirements))
	return resolution, nil
}
