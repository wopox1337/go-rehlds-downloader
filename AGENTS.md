# AGENTS.md

Guidance for AI agents working in this repository.

## Project overview

A CLI/TUI utility that downloads the latest binary releases of the ReHLDS ecosystem components (ReHLDS, ReGameDLL, Metamod-R, ReAPI, ReSemiclip, ReUnion, ReChecker) from GitHub.

The codebase follows **Clean Architecture** with **CQS** (command/query separation) and is written in Go 1.22.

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
internal/
  app/                       — dependency wiring (composition root)
  domain/                    — pure layer: entities and ports (interfaces)
    entity/                  — Component, Release, Asset (+ tests)
    port/                    — ComponentCatalog, FileStorage, ReleaseRepository, ProgressReporter
  usecase/                   — CQS: command (download) and queries (getrelease, listcomponents)
  infrastructure/            — adapters: GitHub API client, cache decorator, filesystem storage, config, logging
  presentation/              — cli/ (flag parsing) and tui/ (bubbletea model)
configs/components.json      — component catalog source of truth
```

## Layer rules

- **Dependencies point inward**: `domain` has no imports; `usecase` imports only `domain`; `infrastructure` implements `domain/port` interfaces; `presentation` and `app` wire everything together.
- Do not let `usecase` or `domain` import `internal/infrastructure`.
- Handlers in `usecase/` depend on ports (interfaces), not concrete adapters.

## Key conventions

- English identifier and doc-comment style already used in the codebase; keep comments concise and only where they add value.
- Errors are wrapped with `%w` (`fmt.Errorf("...: %w", err)`).
- Logging uses `log/slog` (stdlib) via the process-wide default logger. All logs go to `downloader.log`, truncated on each run. Level is set by `--log-level` flag or `LOG_LEVEL` env var (debug|info|warn|error). Log meaningful events in infrastructure/usecase/presentation layers (startup, release resolution, download progress/finish, screen transitions, errors). `logging.Setup` lives in `internal/infrastructure/logging`; do not import it from `domain`.
- Component metadata is defined in **two places** that must stay in sync: `configs/components.json` and the embedded copy at `internal/infrastructure/config/components.json` (loaded via `go:embed`). Update both when changing the catalog, then rebuild.
- Only the binary `.zip` asset per release is downloaded; debug builds (`.7z`) and signatures (`.asc`) are filtered out (asset names vary per component, e.g. `rehlds-bin-*.zip` vs `reunion-*.zip`).
- `./rehlds_output/` is the default download directory.
- `GITHUB_TOKEN` env var is optional but recommended to raise GitHub API rate limits.
- Resolved releases are cached in `.releases-cache.json` (next to the binary, falling back to the OS user cache dir) by `internal/infrastructure/cache` — a decorator over `port.ReleaseRepository` that leaves `usecase`/`domain` untouched. Freshness window defaults to `1h`, overridable via `CACHE_TTL` env or `--cache-ttl` flag; `--refresh` forces fresh resolution. On API/network errors an expired entry is served as a fallback so repeat runs make 0 GitHub API calls and stay usable under rate limits.
- Download speed can be throttled for testing via `--rate-limit` flag or `RATE_LIMIT` env (bytes/s, accepts `k`/`m` binary suffixes, e.g. `500k`); `0`/unset means unlimited. Throttling is applied per-component inside `filesystem.Storage.DownloadAsset` so the TUI/CLI progress reporters show real speeds.

## Gotchas

- Build artifacts are git-ignored (`/bin/`, `/dist/`, old `/downloader`); never commit them.
- Interrupted downloads leave `*.part` files, which are cleaned up on SIGINT/SIGTERM (`CleanupPartFiles` in `internal/infrastructure/filesystem/storage.go`).
- CLI mode is triggered by *any* argument, not just flags: `len(os.Args) > 1` in `cmd/downloader/main.go`.
