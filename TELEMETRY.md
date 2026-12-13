# Optional CLI and TUI analytics

The downloader works without analytics and makes **no telemetry requests by default**.
For a single invocation with consent, set both variables (PowerShell users can use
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
| `downloader_phase` | Archive resolution, download and install, with aggregate total/failure counts; TUI wizard milestones and completion |

There are no paths, repository or component names, manifest values, URLs supplied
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
   Configure JS goals with identifiers `downloader_run` and `downloader_phase`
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
   host_os, host_arch, stage and duration_bucket as needed; item_count and
   failed_count can be custom metrics. Report successful installs from the
   install phase and failure counts, not merely the TUI process exit code.

No production URL is bundled. Until an operator deploys and configures a relay
and verifies the two reports, no live telemetry is configured.
