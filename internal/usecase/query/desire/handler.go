package desire

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/port"
)

// Result is the application-level desired-state request derived from a
// manifest: the merged component requirements plus the target they apply to.
// Its fields map 1:1 onto getplan.Query / download.Command inputs so callers
// can pass it straight to the existing resolver/application service. It
// carries desired requirements only — resolved versions appear later, in a
// Resolution/DownloadPlan.
type Result struct {
	// Requirements are the merged profile + explicit requirements in
	// deterministic merge order (see entity.MergeVersionRequirements).
	Requirements []entity.VersionRequirement
	// TargetOS is the requested platform ("" = every OS).
	TargetOS entity.OS
	// TargetGame is the resolved catalog game entry (zero value = no game
	// constraint).
	TargetGame entity.Game
}

// Handler builds a desired-state request from a validated manifest against
// the effective catalog. The transformation is pure: no provider, network or
// filesystem operations occur — resolution happens downstream.
type Handler struct {
	catalog port.ComponentCatalog
}

// NewHandler creates the handler. catalog must not be nil; profiles and games
// are looked up against its composed view.
func NewHandler(catalog port.ComponentCatalog) *Handler {
	return &Handler{catalog: catalog}
}

// Handle combines the manifest's target game/platform, referenced profile
// requirements and explicit requirements into one structured request.
//
// Failures are typed sentinels so callers can classify them with errors.Is:
// entity.ErrInvalidManifest for malformed documents, entity.ErrUnknownProfile
// for stale profile references and entity.ErrUnknownGame for game ids outside
// the catalog registry.
func (h *Handler) Handle(ctx context.Context, m entity.Manifest) (Result, error) {
	if h.catalog == nil {
		return Result{}, errors.New("desired-state derivation is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	// Defensive: loaders validate on load, but the request may come from any
	// source (API callers, tests), so never trust unvalidated documents here.
	if err := m.Validate(); err != nil {
		return Result{}, fmt.Errorf("%w: %s", entity.ErrInvalidManifest, err)
	}

	requirements, err := m.EffectiveRequirements(h.catalog.FindProfile)
	if err != nil {
		slog.Error("manifest profile resolution failed", "profile", m.Profile, "error", err)
		return Result{}, err
	}

	result := Result{
		Requirements: requirements,
		TargetOS:     m.Platform,
	}
	if id := strings.TrimSpace(m.Game); id != "" {
		game, ok := h.findGame(id)
		if !ok {
			err := fmt.Errorf("%w: %q", entity.ErrUnknownGame, id)
			slog.Error("manifest game resolution failed", "game", id, "error", err)
			return Result{}, err
		}
		result.TargetGame = game
	}

	slog.Info("desired state derived",
		"requirements", len(result.Requirements),
		"profile", m.Profile,
		"game", result.TargetGame.ID,
		"platform", result.TargetOS,
	)
	return result, nil
}

func (h *Handler) findGame(id string) (entity.Game, bool) {
	for _, g := range h.catalog.Games() {
		if g.ID == id {
			return g, true
		}
	}
	return entity.Game{}, false
}
