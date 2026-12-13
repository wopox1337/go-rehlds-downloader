# Optional CLI and TUI analytics

The downloader works without analytics and makes **no telemetry requests by default**.
In the TUI, press `t` on the welcome screen to enable diagnostics for this run,
then continue with Enter. Pressing Enter does not opt in. If the screen says
unavailable, there is no configured/allowed collector. Return to the welcome
screen and press `t` again to discard buffered reports and disable it.

In scriptable mode, for a single invocation with consent set both variables (PowerShell users can use
`$env:REHLDS_TELEMETRY = '1'` and `$env:REHLDS_TELEMETRY_URL = 'https://…/v1/events'`):

```sh
REHLDS_TELEMETRY=1 REHLDS_TELEMETRY_URL=https://collector.example.org/v1/events \
  ./go-rehlds-downloader --list
```

Set `DO_NOT_TRACK=1` or remove `REHLDS_TELEMETRY` to turn it off. This doesn't
change GitHub/catalog requests the downloader needs to do its job. Do not opt in
other users without explaining the destination and getting their consent.

| Event | Information |
| --- | --- |
| `downloader_run` | Allowlisted operation and outcome, release version, host OS/architecture, coarse duration bucket |
| `downloader_phase` | TUI milestones and release-preview result; archive resolution/transfer/install attempt and failure counts; fixed error groups such as missing archive, timeout, HTTP 4xx/5xx, disk, extraction and patching |
| `downloader_choice` | A fixed built-in menu option and its final snapshot state: offered without a confirmed selection, selected, or confirmed but not selected |

There are no paths, repository or custom component names, manifest values, URLs supplied
by the user, command arguments, error text, keys, usernames or device IDs.
The server uses a fresh random identifier per batch so phases can be grouped
within a run, not across runs. The collector necessarily receives the connection
IP; the application doesn't log/store it or forward it to either analytics
provider. Do not enable IP/body access logging at the edge for this endpoint.
Providers see the relay connection, not the downloader's connection. No telemetry
is collected from embedded `pkg/appservice` clients by default. Help, version
and shell completion do not report. Analytics is best-effort, with one client
request bounded to 750 ms, no retries, and no effect on exit codes.

## Operator setup

1. Use a dedicated GA4 stream and a dedicated Yandex Metrica counter to keep CLI
   sessions out of web traffic reports.
   Obtain the [GA4 Measurement Protocol API secret](https://developers.google.com/analytics/devguides/collection/protocol/ga4/sending-events)
   and the [Metrica Measurement Protocol secret](https://yandex.com/dev/metrika/en/data-import/measurement-upload).
   Configure JS goals with identifiers `downloader_run`, `downloader_phase` and `downloader_choice`
   in Metrica. The Metrica adapter creates a synthetic CLI session for each batch.
2. Build the relay with `go build -trimpath -o bin/telemetry-relay ./cmd/telemetry-relay`.
   Inject the pairs `GA4_MEASUREMENT_ID` / `GA4_API_SECRET` and
   `METRIKA_COUNTER_ID` / `METRIKA_MEASUREMENT_SECRET` using server secrets,
   never into a workflow build flag, client config, or release binary. A single
   complete pair can be used to stage an individual provider.
3. Put the relay behind an HTTPS reverse proxy. The default listen address is
   `127.0.0.1:8080` (override via `TELEMETRY_LISTEN`); expose only
   `POST /v1/events` and optionally `GET /healthz`. Enforce edge rate limits
   and monitor aggregate 429/502 counts; the relay itself caps input, concurrency
   and per-minute batches. An opt-in public endpoint is not a trusted security
   or billing boundary: blocked/spoofed reports are possible.
4. Send one opt-in test run to the dedicated collector and verify both events in
   GA4 and Metrica. HTTP success isn't evidence that reporting ingested an event.
   Register custom GA4 dimensions for operation, outcome, release_version,
   host_os, host_arch, stage, duration_bucket, component and choice_state as needed; item_count and
   failed_count can be custom metrics. Report successful installs from the
   install phase and failure counts, not merely the TUI process exit code.

Once the real collector is deployed, packagers may set the public URL at build time with `-ldflags="-X github.com/wopox1337/golang-rehlds-downloader/internal/infrastructure/telemetry.DefaultCollector=https://collector.example.org/v1/events"`. This does not opt anyone in. No production URL is currently bundled. Until an operator deploys and configures a relay
and verifies the two reports, no live telemetry is configured.

## Reports worth building first

- **Funnel:** Filter to TUI runs, then compare distinct run IDs that reached
  welcome → target OS → selection → confirmation → download → done. Count the
  terminal-too-small stage separately. SDK/browser analytics are not part of this
  funnel. These are counts of opted-in runs, **not unique people**.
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
markers and aggregate counts. Open it in [Perfetto UI](https://ui.perfetto.dev/)
using **Open trace file**. No account or uploading from the downloader is
required; the file is independent of analytics and contains no paths, credentials,
or raw error text. Existing files are not overwritten. The trace is an
operation timeline, not a CPU profiler, and a hard kill or hang may prevent a
final report.

```sh
DO_NOT_TRACK=1 REHLDS_TRACE_FILE=slow-run.json ./go-rehlds-downloader --component reapi
```
