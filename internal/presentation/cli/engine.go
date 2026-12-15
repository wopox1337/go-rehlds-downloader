package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/wopox1337/golang-rehlds-downloader/internal/app"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/command/download"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/getplan"
	"github.com/wopox1337/golang-rehlds-downloader/internal/usecase/query/resolve"
)

const engineHelp = "assemble a new server from layers: hlds-public, hlds-legacy, or rehlds (uses Steam Legacy)"

func withEngine(ctx context.Context, application *app.Application, name string, t entity.Target, addons []entity.VersionRequirement) ([]entity.VersionRequirement, error) {
	engine := entity.ServerEngine(name)
	reqs, err := engine.EngineRequirements(t)
	if err != nil {
		return nil, err
	}
	for _, addon := range addons {
		switch {
		case addon.ID == "hlds":
			return nil, usagef("choose either --engine or an explicit hlds component")
		case addon.ID == "rehlds" && engine == entity.EngineReHLDS:
			reqs[1] = addon // allow an explicit version pin on the overlay
		default:
			reqs = append(reqs, addon)
		}
	}
	resolution, err := application.Resolve.Handle(ctx, resolve.Query{Requirements: reqs, Target: t})
	if err != nil {
		return nil, err
	}
	if _, replaced := resolution.Components["rehlds"]; replaced && engine != entity.EngineReHLDS {
		return nil, fmt.Errorf("%w: selected add-ons require ReHLDS; choose --engine rehlds", entity.ErrIncompatibleTarget)
	}
	return reqs, nil
}

// installEngine resolves and executes a single plan so progress counts the
// actual layers and transitive dependencies rather than catalog source rows.
func installEngine(ctx context.Context, application *app.Application, cmd download.Command, output io.Writer) ([]download.Result, error) {
	plan, err := application.Plan.Handle(ctx, getplan.Query{
		Requirements: cmd.Requirements, TargetOS: cmd.TargetOS, TargetGame: cmd.TargetGame, ModularBase: true,
	})
	if err != nil {
		return nil, err
	}
	progress := newProgressRenderer(output, nil, cmd.TargetOS)
	for _, component := range plan.Components {
		if component.Err != nil {
			return nil, component.Err
		}
		for _, fail := range component.Failures {
			return nil, fmt.Errorf("resolve %s: %w", component.Component.ID, fail.Err)
		}
		for _, artifact := range component.Artifacts {
			key := artifact.SourceID(component.Component.ID)
			progress.sources[key] = progressSource{label: artifact.Name, terminalEvents: 1}
			progress.total++
		}
	}
	fmt.Fprintf(output, "%s %d %s · %s\n", downloadTitleStyle.Render("Preparing"), progress.total, plural("archive", progress.total), displayDownloadTarget(target(cmd.TargetOS, cmd.TargetGame)))
	cmd.Reporter = progress.Report
	defer progress.Finish()
	return application.Download.HandlePlan(ctx, cmd, plan)
}
