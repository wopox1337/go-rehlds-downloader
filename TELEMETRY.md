# Optional CLI and TUI analytics

Official releases ship with Google Analytics 4 and Yandex Metrica configured.
They send diagnostics directly to both providers when a tracked command exits.
In the TUI, diagnostics are selected on the welcome screen and start only
when you press Enter. Press `t` before Enter to turn them off for that run.
Returning to the welcome screen and disabling diagnostics discards buffered events.
CLI commands that send by release default print a notice to stderr. Help, version,
completion and unrecognized commands send nothing.

Set `REHLDS_TELEMETRY=0` or `DO_NOT_TRACK=1` to disable diagnostics in either mode.
Source builds have no packaged provider settings. A custom runtime collector URL
requires explicit opt-in in CLI mode and replaces direct delivery for that run.

In scriptable mode, for a single invocation with consent set both variables (PowerShell users can use
`$env:REHLDS_TELEMETRY = '1'` and `$env:REHLDS_TELEMETRY_URL = 'https://…/v1/events'`):

```sh
REHLDS_TELEMETRY=1 REHLDS_TELEMETRY_URL=https://collector.example.org/v1/events \
  ./go-rehlds-downloader --list
```

Use an explicit `REHLDS_TELEMETRY=0` to turn it off even in an early official release. This doesn't
change GitHub/catalog requests the downloader needs to do its job. Disclose the destination and honor the selected release and user settings.

| Event | Information |
| --- | --- |
| `downloader_run` | Allowlisted operation and outcome, release version, host OS/architecture, coarse duration bucket |
| `downloader_phase` | TUI milestones and release-preview result; archive resolution/transfer/install attempt and failure counts; fixed error groups such as missing archive, timeout, HTTP 4xx/5xx, disk, extraction and patching |
| `downloader_operation` | Allowlisted sub-operation attempts, failures, and the slowest duration bucket in this run. Covers release cache/API, download staging and HTTP headers/body, and the actual install operations. |
| `downloader_choice` | A fixed built-in menu option and its final snapshot state: offered without a confirmed selection, selected, or confirmed but not selected |

There are no paths, repository or custom component names, manifest values, URLs supplied
by the user, command arguments, error text, keys, usernames or device IDs.
Each batch uses a fresh random identifier to group events within one run.
Direct delivery exposes the connection IP to both analytics providers. When using
a relay, only the relay receives the downloader IP and it does not forward it.
Embedded `pkg/appservice` clients do not report by default. Direct delivery runs
both providers in parallel, waits at most four seconds and has no retries.
A failed delivery prints a message on stderr and leaves the exit code unchanged.

## Operator setup

1. Set the repository Actions variable `GA4_MEASUREMENT_ID` to the downloader's
   GA4 web stream ID. Add its [Measurement Protocol API secret](https://developers.google.com/analytics/devguides/collection/protocol/ga4/sending-events)
   as the Actions secret `GA4_API_SECRET`.
2. Enable [Measurement Protocol](https://yandex.ru/dev/metrika/ru/data-import/measurement-upload)
   for Yandex Metrica counter `115061478`, add its token as the Actions secret
   `METRIKA_MEASUREMENT_SECRET`, and create JavaScript goals named `downloader_run`,
   `downloader_phase`, `downloader_operation` and `downloader_choice`.
3. Publish through the Release workflow. It requires both providers for tagged
   releases. The credentials authorize writes to the dedicated analytics resources
   and are recoverable from the published executable. Use separate tokens for
   this project. After publishing, run the packaged executable with `--list` and
   check `downloader_run` in both services. A successful HTTP response only
   confirms receipt by the provider.
4. Register GA4 dimensions for operation, outcome, release_version, host_os,
   host_arch, stage, duration_bucket, component and choice_state as needed.
   Use item_count and failed_count for custom metrics. Look at the install
   phase for successful installs and failure counts.

For custom deployments, the optional relay can still be built with
`go build -trimpath -o bin/telemetry-relay ./cmd/telemetry-relay`. Configure
`GA4_MEASUREMENT_ID` / `GA4_API_SECRET` and / or
`METRIKA_COUNTER_ID` / `METRIKA_MEASUREMENT_SECRET` on the relay. The
default listen address is `127.0.0.1:8080` (override via `TELEMETRY_LISTEN`).
Put it behind an HTTPS reverse proxy exposing `POST /v1/events` and
optionally `GET /healthz`. Set `REHLDS_TELEMETRY_URL` to that HTTPS event URL
on clients. Do not enable IP or request-body logging for the relay endpoint.

## Reports worth building first

- **Funnel:** Filter to TUI runs, then compare distinct run IDs that reached
  welcome → target OS → selection → confirmation → download → done. Count the
  terminal-too-small stage separately. SDK/browser analytics are not part of this
  funnel. These are counts of runs with diagnostics enabled.
- **Failures:** For preview, resolution, transfer and installation, divide
  `SUM(failed_count)` by `SUM(item_count)` within the corresponding summary
  stage. Compare by release and host platform. Break down the numerator with the
  fixed `*_error` stages, but do **not** sum both detailed and summary stages as
  a single error total. Treat zero attempts as no data. A TUI exit with code 0
  is not proof that all selected archives were installed.
- **Choices:** Per built-in option, report `selected / (selected + not_selected)`
  and show the number of unconfirmed `offered` runs separately. The last menu
  snapshot counts, not every keypress. The menu presents the catalog; “not
  selected” does not establish that the person noticed a particular row.
- Event and failure alerts are an operator setting, not a feature of this
  binary. Use volume and rate together (for example ≥10 attempts and >10%
  failures), and exclude deliberate cancellations from regression alerts.

## Free local tracing with Perfetto

Set a new file path before starting either mode. This writes a
[Chrome JSON trace](https://perfetto.dev/docs/getting-started/other-formats) at
exit, with monotonic timings for stages, progress through the TUI, and failure
markers and aggregate counts. Parallel asset operations have separate trace lanes. The local trace shows nested cache/API calls, transfer headers/body and atomic promotion, and each installer operation (extract, patch, copy, move, create directory, delete). It never uploads full traces or high-cardinality data. Open it in [Perfetto UI](https://ui.perfetto.dev/)
using **Open trace file**. No account or uploading from the downloader is
required; the file is independent of analytics and contains no paths, credentials,
or raw error text. Existing files are not overwritten. The trace is an
operation timeline, not a CPU profiler, and a hard kill or hang may prevent a
final report.

```sh
DO_NOT_TRACK=1 REHLDS_TRACE_FILE=slow-run.json ./go-rehlds-downloader --component reapi
```

## Private Prometheus metrics and alerts

Set `TELEMETRY_METRICS_LISTEN=127.0.0.1:9091` on the relay and scrape
`http://127.0.0.1:9091/metrics` from same-host Prometheus or Grafana Alloy.
Do not proxy that route publicly. The public ingestion listener does not
serve metrics. With the private listener enabled, the relay can also run
in aggregate-only mode without GA4 or Metrica credentials; add the vendor
credentials when ready. Counters start over on process restart; scrape them
regularly and query with `rate` or `increase`.

Ready-to-adapt Prometheus rules:

```yaml
groups:
  - name: rehlds-downloader
    rules:
      - alert: DownloaderStageRegression
        expr: |
          (
            sum by (stage) (increase(downloader_stage_failures_total{stage=~"tui_preview|resolve_artifacts|download_artifacts|install_artifacts|op_.*"}[30m]))
            /
            clamp_min(sum by (stage) (increase(downloader_stage_attempts_total{stage=~"tui_preview|resolve_artifacts|download_artifacts|install_artifacts|op_.*"}[30m])), 1)
          ) > 0.10
          and on (stage)
          sum by (stage) (increase(downloader_stage_attempts_total{stage=~"tui_preview|resolve_artifacts|download_artifacts|install_artifacts|op_.*"}[30m])) >= 10
        for: 5m
        annotations:
          summary: 'Elevated downloader failure rate at {{ $labels.stage }}'
      - alert: DownloaderAnalyticsDeliveryFailed
        expr: sum(increase(downloader_relay_requests_total{result="vendor_failure"}[15m])) >= 3
        for: 5m
        annotations:
          summary: Downloader telemetry relay cannot forward to its provider
```

These rules only alert after loading them into Prometheus/Grafana and
configuring a notification channel. The collector does not send notifications
by itself. Do not treat telemetry as authoritative uptime/security data; the
dataset excludes non-consenting users and runs that did not send a report.
