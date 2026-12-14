package telemetry

import (
	"context"
	"fmt"
	"os"
	"time"
)

// The release workflow injects write-only credentials scoped to the downloader.
var (
	ReleaseGA4MeasurementID string
	ReleaseGA4APISecret     string
	ReleaseMetricaCounterID string
	ReleaseMetricaSecret    string
)

func directConfigured() bool {
	return gaID.MatchString(ReleaseGA4MeasurementID) && ReleaseGA4APISecret != "" &&
		yandexID.MatchString(ReleaseMetricaCounterID) && ReleaseMetricaSecret != ""
}

func (r *Reporter) sendDirect(run Run) {
	// Generate a fresh identifier for every batch, without persisting an ID.
	id, err := newRunID()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	providers := []provider{
		googleProvider(r.client, googleEndpoint, ReleaseGA4MeasurementID, ReleaseGA4APISecret),
		yandexProvider(r.client, yandexEndpoint, ReleaseMetricaCounterID, ReleaseMetricaSecret),
	}
	if !sendToProviders(ctx, id, run, providers) {
		fmt.Fprintln(os.Stderr, "Could not deliver diagnostics to Google Analytics or Yandex Metrica.")
	}
}
