package appservice

import (
	"context"
	"fmt"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ManifestRequest identifies the declarative environment manifest to derive
// desired state from. Exactly one source must be provided.
type ManifestRequest struct {
	// Path loads the manifest from a file (e.g. "server.yaml").
	Path string
	// Contents parses the manifest document inline (embedded configs, bots).
	// When set, Path is optional and only used as a diagnostic label.
	Contents []byte
}

// DesiredState is the application-level desired environment derived from a
// validated manifest: merged profile + explicit requirements plus the target
// they apply to. Requirements drop straight into ResolveRequest,
// PlanRequest or InstallRequest — no separate planning path exists.
type DesiredState struct {
	Requirements []ResolveRequirement
	TargetOS     string
	TargetGame   string
}

// loadManifest resolves the request's manifest source into a validated entity
// manifest. It is the single loading point shared by DesiredState and
// ResolveManifest.
func (s *Service) loadManifest(req ManifestRequest) (entity.Manifest, error) {
	switch {
	case len(req.Contents) > 0:
		m, err := s.application.Manifests.ParseManifest(req.Contents)
		if err != nil {
			return entity.Manifest{}, err
		}
		return m, nil
	case req.Path != "":
		m, err := s.application.Manifests.LoadManifest(req.Path)
		if err != nil {
			return entity.Manifest{}, err
		}
		return m, nil
	default:
		return entity.Manifest{}, fmt.Errorf("%w: manifest request carries neither path nor contents", ErrInvalidManifest)
	}
}

// toResolveRequirements maps domain requirements onto the public DTO shape,
// preserving pins, constraints and provenance labels verbatim.
func toResolveRequirements(in []entity.VersionRequirement) []ResolveRequirement {
	out := make([]ResolveRequirement, 0, len(in))
	for _, r := range in {
		out = append(out, ResolveRequirement{ID: r.ID, Version: r.Version, Constraint: r.Constraint, Source: r.Source})
	}
	return out
}

// DesiredState derives the desired-state request from a manifest against the
// effective catalog: the referenced profile's requirements merge with the
// explicit ones (explicit wins per component id), game/platform resolve
// against the catalog registry. The derivation is pure — resolution happens
// separately via Resolve/Plan/Install. Failures are typed sentinels
// (ErrInvalidManifest, ErrUnknownProfile, ErrUnknownGame).
func (s *Service) DesiredState(ctx context.Context, req ManifestRequest) (DesiredState, error) {
	m, err := s.loadManifest(req)
	if err != nil {
		return DesiredState{}, err
	}
	res, err := s.application.Desire.Handle(ctx, m)
	if err != nil {
		return DesiredState{}, err
	}
	return DesiredState{
		Requirements: toResolveRequirements(res.Requirements),
		TargetOS:     string(res.TargetOS),
		TargetGame:   res.TargetGame.ID,
	}, nil
}

// ResolveManifest derives the desired state from a manifest and immediately
// resolves it through the existing resolver pipeline, returning concrete
// versions in install order. It is pure domain work (no network/filesystem)
// so it feeds dry-run and preview flows; Plan/Install consume the same
// requirements afterwards.
func (s *Service) ResolveManifest(ctx context.Context, req ManifestRequest) (Resolution, error) {
	state, err := s.DesiredState(ctx, req)
	if err != nil {
		return Resolution{}, err
	}
	return s.Resolve(ctx, ResolveRequest{
		Requirements: state.Requirements,
		TargetGame:   state.TargetGame,
		TargetOS:     state.TargetOS,
	})
}
