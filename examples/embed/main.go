// Command embed demonstrates how to drive the downloader from another Go
// program through the public appservice package, without Cobra or Bubble Tea.
//
// Run it with:
//
//	go run ./examples/embed
//
// The run hits the GitHub API, so a GITHUB_TOKEN raises the rate limit.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/pkg/appservice"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	svc, err := appservice.New(appservice.Options{})
	if err != nil {
		log.Fatalf("init application service: %v", err)
	}

	components, err := svc.ListComponents(ctx)
	if err != nil {
		log.Fatalf("list components: %v", err)
	}
	fmt.Printf("catalog: %d components; default output: %s\n", len(components), svc.DefaultOutputPath())

	ids := []string{"rehlds", "reapi"}

	res, err := svc.Resolve(ctx, appservice.ResolveRequest{
		Requirements: []appservice.ResolveRequirement{{ID: "rehlds"}},
		TargetOS:     "linux",
	})
	if err != nil {
		log.Fatalf("resolve: %v", err)
	}
	for _, id := range res.Order {
		fmt.Printf("resolve: %s @ %q\n", id, res.Components[id].Version)
	}

	plan, err := svc.Plan(ctx, appservice.PlanRequest{ComponentIDs: ids, TargetOS: "linux"})
	if err != nil {
		log.Fatalf("plan: %v", err)
	}
	for _, c := range plan.Components {
		for _, a := range c.Artifacts {
			fmt.Printf("plan: %s @ %s -> %s (%d bytes)\n", c.Component.ID, a.Version, a.Name, a.Size)
		}
	}

	result, err := svc.Install(ctx, appservice.InstallRequest{
		ComponentIDs: ids,
		TargetOS:     "linux",
	}, func(ev appservice.ProgressEvent) {
		if ev.Status != "" {
			fmt.Printf("  [%s] %s\n", ev.SourceID, ev.Status)
		}
	})
	if err != nil {
		log.Fatalf("install: %v", err)
	}
	if result.Err != nil {
		// errors.Is works against the re-exported sentinels, e.g.
		// appservice.ErrNoActiveSources / ErrNoBinaryAsset.
		log.Printf("install finished with partial failures: %v", result.Err)
	}
	for _, c := range result.Components {
		for _, a := range c.Archives {
			if a.Err != nil {
				fmt.Printf("  %s: FAILED: %v\n", c.Component.ID, a.Err)
				continue
			}
			fmt.Printf("  %s: %s installed\n", c.Component.ID, a.Artifact.Version)
		}
	}

	if result.Err != nil && !errors.Is(result.Err, context.Canceled) {
		// A bot would report the failure to the user here.
		log.Fatalf("run had failures")
	}
}
