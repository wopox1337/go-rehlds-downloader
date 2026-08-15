# AGENTS.md

Guidance for AI agents working in this repository.

## Project overview

A CLI/TUI utility that downloads the latest binary releases of the ReHLDS ecosystem components (ReHLDS, ReGameDLL, Metamod-R, ReAPI, ReSemiclip, ReUnion, ReChecker) from GitHub, plus optional extras such as the ReGameDLL bot assets (`regamedll_bots`, pinned direct files in the ReGameDLL_CS repo, downloaded via the direct client).

The codebase follows **Clean Architecture** with **CQS** (command/query separation) and is written in Go 1.22. The TUI is built on **The Elm Architecture** (bubbletea MVU, similar to MVI).

## Commands

- Build (current OS): `make build` → `bin/go-rehlds-downloader` (or `go build -o bin/go-rehlds-downloader ./cmd/downloader/`)
- Run tests: `make test` / `go test ./...`
- Vet: `go vet ./...`
- Release (all platforms): `goreleaser release --clean` (config: `.github/.goreleaser.yaml`); dry run without publishing: `goreleaser build --snapshot`; validate config: `goreleaser check`
- Clean artifacts: `make clean` (removes `bin/`, `dist/`, `downloader`, `*.log`, `rehlds_output/`, `.releases-cache.json`)

Always run `go build ./... && go vet ./... && go test ./...` after making changes.

## Repository layout

```
cmd/downloader/              — entry point; switches between TUI (no args) and CLI (any args)
pkg/appservice/              — public embeddable application service (the only public package; the app API for bots/GitHub Actions/alternative CLIs)
  internal/
    app/                       — dependency wiring (composition root): Application struct + Options
    domain/                    — pure layer: entities and ports (interfaces)
      entity/                  — Component, Release, Asset, Catalog (+ tests)
      port/                    — ComponentCatalog, FileStorage, ReleaseRepository, ProgressReporter
      version/                 — semantic versions and constraints (no component knowledge)
    usecase/                   — CQS: command (download) and queries (getrelease, listcomponents)
    infrastructure/            — adapters: github API client, cache decorator, filesystem storage, config, logging
    presentation/
      cli/                     — cobra root command + console mode (any CLI arg switches to this mode)
      tui/                     — bubbletea router model + screens (The Elm Architecture)
        screens/               — one package per screen: welcome, ostarget, selection, confirm, download, done
        shared/                — styles, keys, geometry, tables, and typed transition messages (msg.go)
  internal/infrastructure/config/components.yaml      — embedded component catalog (default/primary source of truth)
  internal/infrastructure/config/loader.go            — catalog composition: default + `--catalog` sources (local/remote)
  internal/infrastructure/config/remote.go            — remote HTTPS catalog fetch + `.catalog-cache.json` TTL cache
  internal/domain/entity/catalog.go                   — first-class Catalog model + ComposeCatalogs rules
```

## Layer rules

- **Dependencies point inward**: `domain` imports nothing from the repo (only the stdlib and pure third-party libraries such as the SemVer implementation used by `internal/domain/version`); `usecase` imports only `domain`; `infrastructure` implements `domain/port` interfaces; `presentation` and `app` wire everything together.
- `pkg/appservice` is the **only public package** and the stable application API for embedders (bots, GitHub Actions, alternative CLIs). It wraps `internal/app` handlers with structured results, progress events and typed errors; external programs import nothing else. Do not expose new public API outside `pkg/appservice` without a roadmap issue. Keep the CLI/TUI as adapters over the same handlers `pkg/appservice` wraps — never add presentation logic to the service.
- Do not let `usecase` or `domain` import `internal/infrastructure`.
- Handlers in `usecase/` depend on ports (interfaces), not concrete adapters.
- `infrastructure` must not import `presentation`; presentation only talks to `app` and `domain`.
- Tests live next to the code they cover (`foo_test.go` in the same package). The TUI and CLI layers are unit-testable because they depend on ports and receive inputs via `tea.Msg` / args.
- Typed failure modes live in `internal/domain/entity/errors.go` as sentinel errors (`ErrNoComponents`, `ErrNoActiveSources`, `ErrNoBinaryAsset`); usecases wrap them with `%w`, and `pkg/appservice` re-exports them so embedders can classify errors with `errors.Is`. Prefer adding sentinels over stringly error matching.

## TUI: The Elm Architecture (bubbletea MVU)

The TUI is the biggest layer; follow these rules when touching it.

- bubbletea implements **The Elm Architecture** (Model–Update–View, MVU, conceptually similar to MVI). A `tea.Model` holds state, its `Update` receives `tea.Msg` values and returns a new state plus commands, and `View` renders the state as a string.
- The root router in `tui.go` (`model` struct) owns the shared chrome (title, step bar/tabs) and routes **typed transition messages** to the active screen. It does NOT contain screen logic.
- Each screen is a standalone package under `screens/` implementing `tea.Model` with its own `Init/Update/View`. Screens must not import the router or each other — they communicate only through typed messages.
- Screen transitions are defined as typed messages in `shared/msg.go`: `ContinueMsg`, `OSSelectedMsg`, `SelectionConfirmedMsg`, `DownloadRequestedMsg`, `BackMsg`, `QuitMsg` (plus `download.FinishedMsg`). The router pattern-matches them in `tui.go:Update`.
- Adding a new screen: create `screens/<name>/`, implement `tea.Model`, add a `screenID` constant, register routing cases in `tui.go`, and add a transition message to `shared/msg.go` if the flow needs one.
- `tui.Run` starts the program with `tea.WithAltScreen()` and `tea.WithMouseAllMotion()` (mouse reporting is used for click/scroll).
- Shared UI pieces (styles, key bindings, geometry, table helpers) live in `shared/` — reuse them instead of duplicating styles.
- Terminal size is clamped by `clampTerminalSize` (`minTerminalWidth=84`, `minTerminalHeight=24`, `maxTerminalHeight=50`); screens lay out on `tea.WindowSizeMsg` and the router forwards the clamped size in `switchTo`.
- Keep screens side-effect-light: async work (release resolution, downloads) is done via commands/goroutines that emit `tea.Msg` back into the model; screens must stay decoupled from `usecase` internals (they receive handlers through the router deps).
- Write tests for every screen by sending `tea.Msg` directly and asserting state transitions; keep them isolated from the real GitHub API.

## Key conventions

- Branches follow **Conventional Branches**: `feat/<issue>-<slug>` for new features, `fix/<issue>-<slug>` for bug fixes, `chore/…`/`docs/…` for the rest. Use `feat/`, not `feature/`.
- English identifier and doc-comment style already used in the codebase; keep comments concise and only where they add value.
- Errors are wrapped with `%w` (`fmt.Errorf("...: %w", err)`).
- Logging uses `log/slog` (stdlib) via the process-wide default logger. All logs go to `downloader.log`, truncated on each run. Level is set by `--log-level` flag or `LOG_LEVEL` env var (debug|info|warn|error). Log meaningful events in infrastructure/usecase/presentation layers (startup, release resolution, download progress/finish, screen transitions, errors). `logging.Setup` lives in `internal/infrastructure/logging`; do not import it from `domain`.
- Component metadata defaults to the embedded catalog at `internal/infrastructure/config/components.yaml` (`go:embed`). A user-managed `components.yaml` beside the executable takes precedence; `--export-components` writes the embedded starter catalog there and refuses to overwrite an existing file.
- The effective catalog is **composed** (see `internal/infrastructure/config/loader.go` / `internal/domain/entity/catalog.go`): the primary catalog (embedded or external `components.yaml`) keeps bare component IDs, while additional sources passed via `--catalog` / `app.Options.Catalogs` / `appservice.Options.Catalogs` (local YAML path or HTTPS URL, repeatable) must declare a `catalog: { id: ... }` header and contribute **catalog-qualified IDs** (`catalogID:componentID`). Composition is deterministic (`entity.Catalog` + `entity.ComposeCatalogs`): component order = catalog order then declaration order; errors are typed sentinels (`ErrMissingCatalogID`, `ErrDuplicateCatalogID`, `ErrDuplicateComponentID`, `ErrNoCatalogs`). Remote catalogs are fetched HTTPS-only (size-limited to 1 MiB, redirects must stay HTTPS), cached in `.catalog-cache.json` with the release-cache TTL (`--cache-ttl`/`CACHE_TTL`), and distinguish schema errors (`ErrInvalidCatalog`) from network failures (`ErrRemoteCatalogFetch`, with stale-cache fallback). `port.ComponentCatalog.Catalogs()` exposes provenance; `pkg/appservice` re-exports `ListCatalogs` and the sentinels. The CLI/TUI/appservice consume only the effective catalog — never individual source files.
- **Games** are first-class catalog metadata. A catalog may declare a top-level `games:` registry (`entity.Game`: `id` canonical, `name` display, `dir` install directory defaulting to the id). A registry makes the catalog's compatibility contract strict: component `games:` references to undeclared ids, duplicate ids and empty ids are rejected at parse time (`ErrInvalidCatalog`). Without a registry the legacy free-form behavior is kept and `entity.ComposeGames` derives the effective game list from component declarations (declared games first in catalog order, derived after). The effective games are exposed via `port.ComponentCatalog.Games()` and `appservice.ListGames`. A run target is an `entity.Target{Game, Platform}`; `entity.Component.CompatibleWithTarget` / `IncompatibleReason` evaluate it from `games:` + `supported_os:` before resolution. The CLI `--game` flag (see `parseTargetGame` in `internal/presentation/cli/app.go`) filters `--list`/`--all` to compatible components and is validated against the catalog games; explicit `--component` requests for an incompatible component fail with `ErrIncompatibleTarget`. `usecase/query/getplan.Query.TargetGame` and `usecase/command/download.Command.TargetGame` carry the target; when set, its `GameDir` drives the `{{ .GameDir }}` template for the whole run, otherwise the per-component `games:` fallback is used (`postInstall` in `usecase/command/download/handler.go`). The appservice accepts `TargetGame` in `PlanRequest`/`InstallRequest`, returns compatibility per component via `ListComponentsForTarget` (`ComponentAvailability`), and rejects unknown game ids with `ErrUnknownGame`.
- A component exposes its download sources exclusively via `sources:` — a required list where each entry has `kind` (provider kind, `github` or `http`), `url` plus optional `os`, `variant` and `asset_pattern` (in that field order; e.g. AMX Mod X ships `base`/`cstrike` variants per OS as one component). There is no single-URL `source` fallback. The run's target OS is one of `linux`/`win32` or empty; `entity.Component.ActiveSources(targetOS)` filters the list (empty = every source of every OS, the default; `--os` in CLI / the OS step in TUI select one). `entity.Component.EffectiveOS` is only a legacy fallback for callers that pass no explicit source. Each active source is resolved and downloaded as its own archive (`entity.SourceKeyFor` / `shared.SourceKey` identify a source as `componentID:label`; sources without an OS/variant label keep the bare component ID). `port.ReleaseRepository.GetLatestRelease` takes the concrete `entity.ComponentSource`. Resolution is provider-driven: `internal/infrastructure/source.Resolver` implements `port.SourceResolver` and dispatches each source to the `port.ReleaseProvider` registered for its `entity.SourceKind` (`github` → the GitHub API client, `http` → the direct client) in `app.New`. Provider selection is **kind-driven, not URL-driven**; `classifyURL` in `internal/infrastructure/source/classify.go` is only a transitional fallback for untyped sources (legacy user catalogs). Adding a new provider = new infrastructure adapter + `kind:` in the catalog + `Register` call in `app.go` — no `domain`/`usecase` changes.
- **Versions** are optional, version-specific component metadata declared via a `versions:` block (`entity.ComponentVersion` + `entity.ComponentDependency` in `internal/domain/entity/version.go`, parsed/validated in `internal/infrastructure/config/catalog.go`). A component **without** `versions` keeps the legacy latest-only behavior; an explicitly present (even empty) list is validated at load time (`entity.ComponentVersions.Validate`): blank/duplicate version ids and dependencies without/duplicate ids are rejected with `ErrInvalidCatalog`. `yanked: true` (+ optional `yanked_reason`) marks an unavailable version. Declarations are **metadata only** — no constraint evaluation or resolution (that lands with #109/#110/#111) and download/install behavior is unchanged. The appservice `Component` DTO mirrors the metadata (`Versions`/`Dependencies`/`Yanked`); keep it in sync with the entity model.
- **Semantic versions and constraints** live in the standalone domain package `internal/domain/version` (`Version` + `Constraint`, backed by the well-tested `Masterminds/semver/v3`). It has no component/catalog/download/presentation knowledge. `Parse`/`ParseConstraint` return typed sentinels (`ErrInvalidVersion`, `ErrInvalidConstraint`) wrapping the input; matching is deterministic: exact (`1.2.3`/`=`), comparisons (`>`, `>=`, `<`, `<=`, `!=`), compatible `^`, tilde `~`, wildcards (`1.2.x`, `*`), hyphen ranges and AND/OR (comma, space, `||`). Prereleases match only when the constraint mentions one or `Constraint.AllowPrerelease()` opts in; an empty constraint equals `*` and matches every release version. The resolver (#111) consumes this package; catalog version ids stay free-form until then.
- Only the binary `.zip` asset per release is downloaded; debug builds (`.7z`) and signatures (`.asc`) are filtered out (asset names vary per component, e.g. `rehlds-bin-*.zip` vs `reunion-*.zip`). The asset is chosen per source by its `asset_pattern` glob: `entity.ComponentSource.RenderAssetPattern(targetOS)` fills the `{{ .OS }}` variable (source `os` wins over the run's target OS) and `entity.Release.SelectAsset(pattern)` matches it against the release assets, falling back to `Release.PrimaryAsset()` (first `.zip`/`.tar.gz`) when no pattern is set. A multi-source component downloads one such asset per active source.
- `port.ProgressReporter` and `port.FileStorage.DownloadAsset` carry a `sourceID` (the `componentID:label` key) instead of the bare component ID so multi-archive components can report progress per source.
- `./rehlds_output/` is the runtime-owned default output directory (`download.DefaultOutputDir` in `usecase/command/download`, surfaced as `app.Application.DefaultOutPath` / `appservice.DefaultOutputPath`); archives are staged there and final install files are assembled under `./rehlds_output/dist/`. The output directory is application configuration, **not** component metadata: CLI `--output` and `appservice.InstallRequest.OutputPath` override it via `download.Command.OutputDir`. The legacy per-component `download_path` catalog key is rejected with a migration error.
- `usecase/query/getplan.Handler` builds an immutable `entity.DownloadPlan` (component order = command order; per-source artifacts in catalog order; per-source `SourceFailure` and component-level `Err` record resolution failures without aborting the run). `usecase/command/download.Handler.Handle` runs a **three-phase** pipeline on that plan: resolve releases + select artifacts (plan), download every artifact concurrently (network I/O), then each archive's `install_plan` is applied **serially in the exact component order of the command** (the `--component` list order, or catalog order for `--all`/TUI). Each component declares its install steps as a declarative `entity.InstallPlan` (`op: extract|create_dir|copy|move|delete|patch`); `internal/infrastructure/installer.Execute` runs it operation-by-operation (OS-filtered) against `entity.InstallContext`, and `port.Installer` is the single port the download handler drives. This serial ordering is required for idempotency — concurrent install would let a faster download clobber a config file a slower one already patched (e.g. `regamedll` ships `cstrike/game_init.cfg` while `regamedll_bots` patches `bot_enable`/`hostage_ai_enable` into it). Do not move `postInstall` back into the concurrent phase. `download.ArchiveResult` carries the resolved `entity.Artifact` (not raw release metadata); `Result`/`ArchiveResult` shapes are the CLI/TUI contract.
- `GITHUB_TOKEN` env var is optional but recommended to raise GitHub API rate limits.
- Resolved releases are cached in `.releases-cache.json` (next to the binary, falling back to the OS user cache dir) by `internal/infrastructure/cache` — a decorator over `port.ReleaseRepository` that leaves `usecase`/`domain` untouched. Cache keys include the source URL (`componentID|URL`) so per-OS/per-variant builds of the same component do not collide. Freshness window defaults to `1h`, overridable via `CACHE_TTL` env or `--cache-ttl` flag; `--refresh` forces fresh resolution. On API/network errors an expired entry is served as a fallback so repeat runs make 0 GitHub API calls and stay usable under rate limits.
- Download speed can be throttled for testing via `--rate-limit` flag or `RATE_LIMIT` env (bytes/s, accepts `k`/`m` binary suffixes, e.g. `500k`); `0`/unset means unlimited. Throttling is applied per-component inside `filesystem.Storage.DownloadAsset` so the TUI/CLI progress reporters show real speeds.
- CLI mode is triggered by *any* argument, not just flags: `len(os.Args) > 1` in `cmd/downloader/main.go`.
- CLI download progress is a single mutex-protected live status line on stderr; do not print every internal install/patch event. The Lip Gloss summary on stdout is the user-facing record of installed archives, versions, timing, and final `dist/` directory; technical detail belongs in `downloader.log`.
- `cli.Version` is the build version (default `dev`), injected by GoReleaser via `-X ...internal/presentation/cli.Version={{ .Version }}` and surfaced through the `version` command and cobra's `-v`/`--version` flag.
- `README.md` documents the user-facing behavior (modes, flags, env vars, config, architecture). When behavior changes, update the README and AGENTS.md together.

## Gotchas

- Build artifacts are git-ignored (`/bin/`, `/dist/`, old `/downloader`); never commit them.
- Interrupted downloads leave `*.part` files, which are cleaned up on SIGINT/SIGTERM (`CleanupPartFiles` in `internal/infrastructure/filesystem/storage.go`).
- Do not add `make release`/`make build-<os>` targets to the Makefile: release builds are intentionally handled by GoReleaser only.
- `--log-level`, `--cache-ttl`, `--refresh`, `--rate-limit`, and `--catalog` are applied during startup: the cobra root command in `internal/presentation/cli/app.go` declares them (so `--help` stays truthful) and the composition root in `cmd/downloader/main.go` reads the parsed values before wiring logging and the application graph. `--export-components` is also handled in the composition root and exits before application wiring; archives are removed by default after installation, while `--preserve-archives` is applied by `cli.Run` itself to keep them.
- The CI workflow (`.github/workflows/ci.yml`) skips runs for docs-only changes (`**/*.md`, `docs/**`, `LICENSE` via `paths-ignore`); do not wait for CI to pass on such commits.
- fish shell completion (Cobra) only works for commands on `PATH`. Until the project ships native packages (winget / Homebrew), the documented workaround is a symlink from a `PATH` dir into `./bin/` — see the "Shell completion" section in README.md. Remove that section once installers place the binary in `PATH`.
