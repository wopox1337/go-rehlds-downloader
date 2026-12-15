package download

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func isOfficialAMXXPlan(plan entity.ComponentPlan) bool {
	if len(plan.Artifacts)+len(plan.Failures) == 0 {
		return false
	}
	for _, a := range plan.Artifacts {
		if !entity.OfficialAMXXSource(plan.Component, a.Source) {
			return false
		}
	}
	for _, f := range plan.Failures {
		if !entity.OfficialAMXXSource(plan.Component, f.Source) {
			return false
		}
	}
	return true
}

func hasLocalOnly(result *Result) bool {
	for _, a := range result.Archives {
		if a.Artifact.LocalOnly {
			return true
		}
	}
	return false
}

func transientOnly(result *Result) bool {
	for _, a := range result.Archives {
		if a.Err != nil && !errors.Is(a.Err, entity.ErrAssetTransient) {
			return false
		}
	}
	return true
}

func failAMXX(r *Result, err error) {
	r.Err = err
	for i := range r.Archives {
		if r.Archives[i].Err == nil || errors.Is(r.Archives[i].Err, entity.ErrAssetTransient) && errors.Is(err, entity.ErrAssetTransient) {
			r.Archives[i].Err = fmt.Errorf("AMX Mod X bundle was not installed: %w", err)
		}
	}
}

func (r *Result) artifacts() []entity.Artifact {
	out := make([]entity.Artifact, len(r.Archives))
	for i, a := range r.Archives {
		out[i] = a.Artifact
	}
	return out
}
func (r *Result) archivePaths() []string {
	out := make([]string, len(r.Archives))
	for i, a := range r.Archives {
		out[i] = a.SavedPath
	}
	return out
}

func (h *Handler) restoreAMXX(ctx context.Context, r *Result, cmd Command) (func(), error) {
	if h.amxxCache == nil || h.forceRefresh {
		return nil, fmt.Errorf("verified local AMX Mod X cache unavailable")
	}
	preserveDir := ""
	if cmd.PreserveArchives {
		preserveDir = effectiveOutputDir(cmd)
	}
	paths, cleanup, err := h.amxxCache.Restore(ctx, r.artifacts(), preserveDir)
	if err != nil {
		return nil, err
	}
	r.Err = nil
	for i := range r.Archives {
		ar := &r.Archives[i]
		ar.SavedPath = paths[i]
		ar.Err = nil
		ar.Reused = true
		if cmd.Reporter != nil {
			cmd.Reporter(ar.Artifact.SourceID(r.Component.ID), ar.Artifact.Size, ar.Artifact.Size, "Reused verified AMXX "+ar.Artifact.Version)
		}
	}
	slog.Warn("reused verified local AMX Mod X bundle", "tag", r.Archives[0].Artifact.Version)
	return cleanup, nil
}
