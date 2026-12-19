# Go ReHLDS Downloader

[![CI](https://img.shields.io/github/actions/workflow/status/wopox1337/go-rehlds-downloader/ci.yml?branch=main&label=CI&logo=github)](https://github.com/wopox1337/go-rehlds-downloader/actions/workflows/ci.yml?query=branch%3Amain)
[![Go version](https://img.shields.io/github/go-mod/go-version/wopox1337/go-rehlds-downloader?logo=go)](https://go.dev/)
[![Release](https://img.shields.io/github/v/release/wopox1337/go-rehlds-downloader)](https://github.com/wopox1337/go-rehlds-downloader/releases/latest)
[![Release downloads](https://img.shields.io/github/downloads/wopox1337/go-rehlds-downloader/total)](https://github.com/wopox1337/go-rehlds-downloader/releases)
[![License](https://img.shields.io/github/license/wopox1337/go-rehlds-downloader)](./LICENSE)
[![Visitors](https://visitor-badge.laobi.icu/badge?page_id=wopox1337.golang-rehlds-downloader)](https://github.com/wopox1337/go-rehlds-downloader)

A terminal tool that downloads the latest **ReHLDS** ecosystem components for
you — no hunting through GitHub Releases pages by hand.

Pick what you need from an interactive menu (or pass a list on the command
line), confirm, and the tool downloads the latest `.zip` archives of all
selected components **in parallel**, installs their contents into `dist/`, and
removes the temporary archives.

## Motivation

Keeping a Counter-Strike 1.6 server on modern builds means keeping track of
seven different projects — ReHLDS, ReGameDLL, Metamod-R, ReAPI and friends.
Every one of them publishes a release on its own schedule, and visiting each
page to grab the newest archive gets old fast.

This tool bundles all of them into one catalog, resolves the latest release
from the GitHub API, and downloads the binary archives in parallel. It doubles
as a demo of **Clean Architecture** and **CQS** (command/query separation) in
Go, with a bubbletea-powered TUI and a scriptable CLI sharing the same
application core.

## What you can download

By default the tool knows about these 9 components (the list lives in
`internal/infrastructure/config/components.yaml` and supports YAML comments with `#`):

| Component       | Source              |
|-----------------|---------------------|
| ReHLDS          | rehlds/ReHLDS       |
| ReGameDLL       | rehlds/ReGameDLL_CS |
| ReGameDLL Bots  | rehlds/ReGameDLL_CS extras — zBot profiles + improved hostage AI (direct downloads; also enables bots in `cstrike/game_init.cfg`) |
| Metamod-R       | rehlds/Metamod-R    |
| ReAPI           | rehlds/ReAPI        |
| ReSemiclip      | rehlds/ReSemiclip   |
| ReUnion         | rehlds/ReUnion      |
| ReChecker       | rehlds/ReChecker    |
| AMX Mod X       | [AlliedModders/amxmodx](https://github.com/alliedmodders/amxmodx/releases) |

GitHub components pick only the **binary** asset of a release via their
`asset_pattern` glob (`*-bin-*.zip`-style), so debug builds (`.7z`) and
signatures (`.asc`) never match; direct-download components fetch exactly the
archive their URL points to (`.zip` or `.tar.gz`). The built-in AMX Mod X source selects the latest complete 1.10 build from official GitHub releases. Its base and Counter-Strike archives always come from the same tag.

Components may expose **multiple sources** (per OS and/or gamemod). AMX Mod X,
for example, is a single component whose `sources:` list carries `base` and
`cstrike` variants for both linux and win32. By default the tool downloads
**every active source of every OS** (so you get both linux and win32 archives);
you can restrict a run to one OS with `--os linux` / `--os win32` (CLI) or the
OS selection step (TUI), and to one target game with `--game cstrike` /
`--game valve` (CLI). A component that does not support the selected target is
skipped from `--all` runs and rejected with a clear error when named
explicitly.

## Features

- Interactive list — pick components with `↑`/`↓` and `SPACE`
- 6-step flow: **Intro → OS → Select → Confirm → Download → Done**, plus an
  optional per-component version picker (`v`)
- Mouse support (scroll + click) in terminals with mouse reporting
- Parallel downloads — every component downloads at the same time
- Live progress bars with percentages for each component
- Cancel anytime with `ESC` / `q` / `Ctrl+C`
- CLI mode for scripts and automation (`--all`, `--component rehlds,reapi`, `--os linux`), with explicit version pins (`--component rehlds@3.15.0.896`)
- Release caching — repeat runs make **zero** GitHub API calls while the cache
  is fresh (default `1h`)
- Optional rate limiting for testing (`--rate-limit 500k`)
- Everything is logged to a `<binary-name>.log` file next to the binary

### Archive integrity

Before an archive is installed, the downloader checks GitHub's SHA-256
digest when the upstream release exposes one. Direct HTTP sources can pin
a trusted 64-character digest with `sha256:` in the source entry. The same
check applies when reusing an existing archive. A mismatch fails that
source; a failed refresh does not overwrite the previous archive.
For sources without a checksum, the log says verification was unavailable.
A size check is not a substitute for SHA-256.

The installer confines operations to `dist/`, writes extracted files and
configuration updates through temporary files, and rejects non-regular
archive members selected for installation. A multi-file install can still
be partially applied on failure; use a fresh output directory.

## Requirements

- **Go 1.26.11+** (to build from source)
- Internet access (GitHub API and download CDN)
- A terminal with ANSI colors (for the TUI mode)

Optionally:

- `GITHUB_TOKEN` — a personal GitHub token to raise the API rate limit
  (without a token GitHub allows about 60 requests/hour per IP)

## Building

```sh
make build
# or
go build -o bin/go-rehlds-downloader ./cmd/downloader/
```

The binary lands at `bin/go-rehlds-downloader`.

## Running

The program has two modes in one binary:

| Mode | How to run | Description |
|------|------------|-------------|
| **TUI** | `./bin/go-rehlds-downloader` | Interactive interface (default) |
| **CLI** | `./bin/go-rehlds-downloader --all` | Console mode — any argument switches to it |

### Start with a clean GoldSrc server (no SteamCMD)

The interactive installer takes you through **OS → game → engine → add-ons →
install plan**. Choose the current HLDS build, Steam Legacy, or ReHLDS on a
Steam Legacy base. Add-ons that don't match the game or engine are disabled;
highlight one to see why. For example, Day of Defeat keeps its own GameDLL and
does not offer ReGameDLL_CS or its bundled bots. On a new Counter-Strike server,
select ReHLDS to use ReGameDLL_CS; choosing its bots also selects ReGameDLL_CS.
ReHLDS overlay support in this
catalog is currently limited to Counter-Strike 1.6.

```sh
go-rehlds-downloader --engine hlds-public --game valve --os linux --output ./half-life
go-rehlds-downloader --engine hlds-legacy --game dod --os windows --output ./dod
go-rehlds-downloader install --engine rehlds --game cstrike --os linux --component regamedll_bots --output ./server
go-rehlds-downloader plan --engine rehlds --game cstrike --os linux
```

Games: `valve`, `cstrike`, `dod`, `tfc`, `dmc`, `ricochet`, `gearbox`, and
`czero`. The wizard and `--engine` compose independently packaged runtime,
engine, base game data, and the selected game from
[GoldSrc Builds](https://hlds-run.github.io/goldsrc-builds/). The installer
checks the asset sizes and SHA-256 digests and stages the clean tree before
installing any add-ons. It never silently substitutes a different Steam branch.
Use a fresh output directory to assemble a new server. To select add-ons for
an existing server, omit `--engine` or choose **Existing server · add-ons only**.
Installing the files does not launch a server.

Existing scripts can still use `--component hlds` to install the full public
archive or `--component hlds@steam_legacy` for the full Steam Legacy archive.
For a ReHLDS overlay on a full archive, use
`--component hlds@steam_legacy,rehlds`: pairing ReHLDS with public HLDS is not
supported. `--all` remains an add-ons-only download.

### TUI mode

```sh
./bin/go-rehlds-downloader
# or
make tui
```

The app needs a real terminal — run it from an interactive terminal window,
not inside a pipe or an editor emulator without a TTY.

#### Controls

| Key | Action |
|-----|--------|
| `↑` / `↓` or `j` / `k` | Move through the component / OS list |
| `SPACE` | Select / deselect a component, choose an OS |
| `a` | Select all compatible add-ons |
| `d` | Deselect all components (Select step) |
| `v` | Open the version picker for the highlighted component (Select step) |
| `ENTER` | Confirm the current step or start installation from the plan |
| `ESC` / `BACKSPACE` | Go back |
| `?` | Full key help |
| `Q` / `Ctrl+C` | Quit |
| Any key | Leave the final screen |

Mouse works in terminals with mouse reporting (iTerm2, kitty, WezTerm,
Alacritty, Windows Terminal, Cursor/VSCode): scroll or click inside the visible
screen content. The surrounding frame and resize warning do not accept clicks.

The flow starts with the **server OS**. Choose **Linux x86** or **Windows x86**
to open the game and engine selectors. **All platforms** downloads add-on
archives without choosing or replacing a server base.

On the **Select** step, pressing `v` on a highlighted component opens the
**version picker** (available for components with declared `versions:`):
choose an explicit version or keep latest. Pinned selections are resolved
through the dependency resolver exactly like the CLI's `id@version` pins.

If the list overflows the window height, a hint appears under the table
(`▲ N above · ▼ N below`) and the list scrolls with `↑/↓`, `j/k` or the mouse
wheel.

Progress bars for every component are shown while downloading. Components with
multiple sources (like AMX Mod X) expand into one row per source, each with its
own progress bar; multi-OS runs show one row per OS-variant. The TUI stages downloads in the executable directory and extracts installed
files into a sibling `dist/` directory.

### CLI mode

```sh
# Help
./bin/go-rehlds-downloader --help

# List available components
./bin/go-rehlds-downloader --list

# Download everything
./bin/go-rehlds-downloader --all

# Download everything for Linux only
./bin/go-rehlds-downloader --all --os linux

# Download everything for Counter-Strike 1.6 on Linux
./bin/go-rehlds-downloader --all --game cstrike --os linux

# Download selected components (comma-separated ids)
./bin/go-rehlds-downloader --component rehlds,reapi,metamod_r

# Pin explicit versions for some components (latest for the rest)
./bin/go-rehlds-downloader --component rehlds@3.15.0.896,reapi

# Choose a destination folder and keep archives after install
./bin/go-rehlds-downloader --all --output ./my_server --preserve-archives

# Quick smoke test with one small component
./bin/go-rehlds-downloader --component reapi --output ./rehlds_output
```

**Target OS** (`--os`): `linux`, `win32`, or empty for **every OS** (the
default). With `--all` and no `--os` every OS source of every component is
resolved and downloaded; components that only ship for one OS are unaffected.

**Target game** (`--game`): restricts the run to the components that support
the selected game, e.g. `--game cstrike` or `--game valve`. With `--all` only
compatible components are selected; when a component is named explicitly with
`--component` and does not support the target game, the run is rejected before
any download (`error: component not compatible with the target`). `--list
--game valve` shows only the components available for that game. Leave `--game`
empty for "any game" (backward compatible default).

**Version selection** (`--component id@version`): an entry may pin an explicit
catalog version with an `@` suffix. Pinning at least one component routes the
**whole** selection through the shared dependency resolver (the same
application service `appservice.Resolve`/`Install` expose), so the resolved
set and the install order follow the deterministic resolution graph —
dependencies first — and every pin is validated and never silently overridden:

```sh
# pin one version, keep latest for the others
./bin/go-rehlds-downloader --component rehlds@3.15.0.896,reapi

# a pinned version's required dependencies are pulled in automatically
# (ReGameDLL 5.30 declares rehlds + reapi as required dependencies)
./bin/go-rehlds-downloader --component regamedll@5.30.0.814
```

Malformed requests (empty ids or versions, multiple `@`) and resolution
failures (unknown component, incompatible game/platform, unknown or yanked
version, unsatisfiable constraints, dependency cycles) are reported to stderr
**before any download**, with exit code `1`. An unpinned `--component` keeps
the legacy latest-release behavior exactly. Pinning requires `versions:`
metadata in the catalog: the default embedded catalog declares versions (each
mapped to a GitHub release `tag`) for **`rehlds` and `regamedll`**; for any
other component a pin fails with "version is not declared" — enable it by
[exporting and editing the catalog](#configuration) or loading a
[custom catalog](#modular-and-remote-catalogs).

During a CLI download, one live status line shows the current archive and its
transfer size. When it finishes, a compact colourised summary lists installed
archives, versions, elapsed time, and the final `dist/` directory. Detailed
install and patch steps remain in the binary-named log file.

**Component ids** (for `--component`):

| ID | Component |
|----|-----------|
| `rehlds` | ReHLDS |
| `regamedll` | ReGameDLL |
| `regamedll_bots` | ReGameDLL Bots — zBot profiles + improved hostage AI assets (patches `cstrike/game_init.cfg` with `bot_enable 1` and `hostage_ai_enable 1`) |
| `metamod_r` | Metamod-R |
| `reapi` | ReAPI |
| `resemiclip` | ReSemiclip |
| `reunion` | ReUnion |
| `rechecker` | ReChecker |
| `amxmodx` | AMX Mod X (base + cstrike per selected OS) |

## Where files are saved

- Archives are saved **flat** (no subfolders) into the runtime output
  directory (the executable directory in TUI mode, `./rehlds_output/` by
  default in CLI mode) while installation is in progress,
  then removed by default.
- Use `--preserve-archives` to keep downloaded archives for reuse.
- Final extracted files are assembled under a `dist/` subdirectory inside that
  directory, e.g. `./rehlds_output/dist/`.
- File names come from the release asset, e.g. `rehlds-bin-3.15.0.896.zip`.
- In CLI mode the destination can be overridden with `--output` — it applies to
  all selected components, and final files appear under `<output>/dist/`.
- Only binary `.zip` archives are downloaded; debug (`.7z`) and signatures
  (`.asc`) are ignored.

Example result:

```
rehlds_output/
└── dist/
    ├── cstrike/
    ├── addons/
    └── ...
```

**Processing order.** Archives are downloaded **in parallel**, but install
plans (archive extraction and config patches) are applied **serially in the
order the components are given** (the `--component` list order, or catalog
order for `--all`/TUI).
This guarantees a deterministic `dist/` tree: a component that writes a config
file and a component that patches the same file are processed one after the
other, so repeat runs always end up in the same state. For example,
`--component regamedll,regamedll_bots` always installs ReGameDLL first (which
ships `cstrike/game_init.cfg`) and only then lets ReGameDLL Bots enable
`bot_enable`/`hostage_ai_enable` in it — never the other way around.

## Configuration

The default component catalog is embedded into the binary via `go:embed` from
`internal/infrastructure/config/components.yaml`. To customize it without
rebuilding, export it once and edit the resulting file beside the executable:

```sh
./go-rehlds-downloader --export-components
# creates ./components.yaml next to ./go-rehlds-downloader
```

When a `components.yaml` file exists in the same directory as the executable,
it takes precedence over the embedded catalog in both TUI and CLI mode. The
export command never overwrites an existing file, so custom edits are safe.

The effective catalog can also be **composed** from additional local or remote
catalogs; see [Modular and remote catalogs](#modular-and-remote-catalogs).

```json
{
  "components": [
    {
      "id": "rehlds",
      "name": "ReHLDS",
      "sources": [{ "kind": "github", "url": "https://github.com/rehlds/ReHLDS" }]
    }
  ]
}
```

Fields:

- `id` — internal identifier (`rehlds`, `regamedll`, `regamedll_bots`,
  `metamod_r`, `reapi`, `resemiclip`, `reunion`, `rechecker`, `amxmodx`);
- `name` — the name shown in the menu;
- `sources` — the download sources of the component, a **required** list; each
  entry has `kind` (the provider that resolves the source: `github` for GitHub
  Releases, `http` for direct archive downloads), `url` (required) plus
  optional `os` (`linux`/`win32`), `variant` (e.g. `base`/`cstrike`) and
  `asset_pattern`. The chosen target OS filters this list: with no OS selected
  **every** source is resolved and downloaded, otherwise only sources whose
  `os` matches the selection. Each source is resolved by the provider selected
  for its `kind`; a source without `kind` is auto-detected from its URL as a
  legacy fallback;
- `asset_pattern` — optional glob (per source) used to pick the asset from a
  GitHub release, e.g. `*bin*.zip` or `*{{ .OS }}*.zip` (the `{{ .OS }}`
  variable is filled from the source's `os`, falling back to the run's target
  OS). When absent, the first `.zip`/`.tar.gz` asset of the release is used;
- `supported_os` — which OSes the component supports;
- `games` — the game ids the component installs for (e.g. `cstrike`). This
  drives target-game compatibility (`--game`, the API's `TargetGame`) and, when
  no games registry is declared, the `{{ .GameDir }}` template;
- `install_plan` — the declarative steps that assemble the archive into the
  output directory's `dist/` subfolder and patch config files after install.
  Each step is an operation with `op` (`extract`, `create_dir`, `copy`,
  `move`, `delete`, `make_executable`, `patch`) and an optional `os` filter.
  `make_executable` needs a regular-file `path` inside the installation root;
  `extract` needs
  `from` (glob inside the archive) and `to`, `patch` needs `file` plus
  `action` (`append_unique` / `replace_or_add`) and `value` (and `key` for
  `replace_or_add`). Paths support the `{{ .GameDir }}` template;
- `dependencies` — applies to every version, including direct archives with no
  version tags. Entries use the same schema as version-specific dependencies.
- `versions` — optional version-specific metadata (dependencies, yanked
  state, notes); see [Component versions](#component-versions). A component
  without a `versions` block keeps the legacy latest-only behavior.

The staging/output directory is runtime configuration, not component metadata:
archives are saved under `./rehlds_output/` by default (overridable with the
CLI `--output` flag or the appservice `OutputPath`) and installed files are
materialized under its `dist/` subdirectory.

### The games registry

A catalog may declare a top-level `games:` block that fixes the set of target
games the catalog knows how to install for, and gives them human-readable
names and install directories:

```yaml
catalog:
  id: mymod
  name: My Mod
games:
  - { id: cstrike, name: Counter-Strike 1.6 }
  - { id: valve, name: Half-Life, dir: valve }
components:
  - id: mymod_mod
    name: My Mod
    games: [cstrike, valve]
    sources:
      - { kind: http, url: https://example.org/mymod.zip }
```

Each entry has an `id` (canonical, used by `--game` and the API), an optional
`name` (display name) and an optional `dir` (game directory under the server
root; defaults to the id). A catalog that declares a games registry becomes a
strict compatibility contract: a component referencing an undeclared game id is
rejected at load time (`component ... references game ... which is not
declared`). Duplicate or empty game ids are also rejected. A catalog **without**
a games block keeps the legacy free-form behavior: any component game id is
accepted and derived on the fly into the effective game list, so existing
catalogs keep working unchanged.

Example of a multi-source component:

```yaml
{
  id: "amxmodx",
  name: "AMX Mod X",
  supported_os: ["linux", "win32"],
  sources:
    [
      { os: "linux", variant: "base", kind: "http", url: "<latest amxmodx base linux archive URL>" },
      { os: "linux", variant: "cstrike", kind: "http", url: "<latest amxmodx cstrike linux archive URL>" },
      { os: "win32", variant: "base", kind: "http", url: "<latest amxmodx base windows archive URL>" },
      { os: "win32", variant: "cstrike", kind: "http", url: "<latest amxmodx cstrike windows archive URL>" },
    ],
  install_plan:
    [
      { op: "extract", from: "addons/amxmodx/*", to: "{{ .GameDir }}/addons/amxmodx/" },
      { op: "patch", os: "linux", file: "{{ .GameDir }}/addons/metamod/plugins.ini", action: "append_unique", value: "linux addons/amxmodx/dlls/amxmodx_mm_i386.so" },
      { op: "patch", os: "win32", file: "{{ .GameDir }}/addons/metamod/plugins.ini", action: "append_unique", value: "win32 addons/amxmodx/dlls/amxmodx_mm.dll" },
    ],
}
```

### Component versions

A component may declare **version-specific metadata** with an optional
`versions:` block. Each entry carries a free-form version id, an optional
provider release `tag`, an optional human-readable `name`, an optional
`description`, version-specific `dependencies` and yanked state:

```yaml
components:
  - id: rehlds
    name: ReHLDS
    sources:
      - { kind: github, url: https://github.com/rehlds/ReHLDS }
    versions:
      - version: "3.15.0.896"
        tag: "3.15.0.896"
        name: Latest
        description: current stable line
        dependencies:
          - id: reapi
      - version: "3.11.0.777"
        yanked: true
        yanked_reason: superseded by 3.12.0.780
```

Version metadata semantics:

- `version` — required, unique per component, free-form (SemVer/constraint
  evaluation is a separate layer);
- `tag` — optional provider-specific release reference (typically the GitHub
  release tag). When a pinned/resolved version declares a tag, the downloader
  fetches exactly that tagged release instead of latest; a declared version
  without a tag cannot be materialized by a pin;
- `dependencies` — optional list of components this version requires. Each
  entry has a required `id` (may be catalog-qualified, e.g.
  `csdm:csdm_mod`), an optional `constraint` — a version constraint
  *reference* using the syntax documented under "Semantic versions and
  constraints" (e.g. `>=1.2.0`, `^2.0.0`; empty matches any version) — and an
  optional `optional: true` flag. Declarations are **metadata only** — they
  are not resolved at load time and the downloader still installs exactly the
  components you select;
- `yanked` — marks the version as unavailable; it stays declared for
  compatibility/metadata purposes but must not be installed. `yanked_reason`
  is an optional human-readable note.

**Backward compatibility.** The default/embedded catalog keeps the legacy
latest-only form: a component **without** a `versions` block resolves its
latest release and carries no version metadata. Adding a `versions:` block is
opt-in — existing catalogs stay valid unchanged, and there is nothing to
migrate.

**Validation.** The catalog loader rejects malformed version metadata at load
time (wrapped in `ErrInvalidCatalog`): an explicitly empty `versions: []`
list, blank or duplicate version ids, and dependencies without an id or
duplicated within a version. Dependency references are not checked against the
component catalog — that is the job of the resolver below.

The embedded `ListComponents`/`Component` API exposes the same metadata
(`Versions`, `Dependencies`, `Yanked`) for embedders.

### Semantic versions and constraints

Version matching (tracked by the #23 roadmap) is built on a small standalone
domain package, `internal/domain/version`, that parses and compares semantic
versions and constraints deterministically. It has no component or catalog
knowledge and delegates to the well-tested
`Masterminds/semver/v3` implementation.

- **Version syntax** — SemVer 2.0.0 with coercing parsing: `1.2.3`,
  `1.2.3-beta.1+build.5`, partial forms (`1`, `1.2` → `1.0.0`, `1.2.0`) and an
  optional lowercase `v` prefix. Build metadata is ignored for comparison;
  prereleases sort below their release. Versions with more than three numeric
  segments (`1.2.3.4`) and malformed prerelease/build identifiers are
  rejected with `ErrInvalidVersion`.
- **Constraint syntax** — exact (`1.2.3`, `=1.2.3`), comparisons
  (`>`, `>=`, `<`, `<=`, `!=`), compatible release (`^1.2.3` →
  `>=1.2.3, <2.0.0`), patch-compatible (`~1.2.3` → `>=1.2.3, <1.3.0`),
  wildcards (`1.2.x`, `1.*`, `*`), inclusive hyphen ranges (`1.2.3 - 2.0.0`)
  and AND/OR (`>=1.2.0, <2.0.0`, `^1.0.0 || ^2.0.0`). An empty constraint is
  equivalent to `*` and matches every release version.
- **Prereleases** — a constraint only matches a prerelease version when it
  mentions one itself (`>=1.2.3-rc.1`) or when prerelease matching is enabled
  explicitly (`Constraint.AllowPrerelease`); otherwise prereleases are
  excluded.
- **Errors** — invalid versions and constraints are typed
  (`ErrInvalidVersion`, `ErrInvalidConstraint`) and wrap the offending input.

Catalog `versions:` ids stay free-form; the resolver described below matches
them against this constraint syntax when selecting versions.

### Component dependency graph model

The domain layer also owns a deterministic **dependency graph** model
(`internal/domain/entity`): a structural directed graph whose nodes are
component ids (possibly catalog-qualified) and whose edges are the dependency
requirements declared by the components' versions. It is pure data — ids and
constraint references are opaque strings preserved verbatim, so it never
selects versions or evaluates constraints (that is the resolver's job).

- **Build** — `entity.NewDependencyGraph(components)` assembles a
  component-level graph from a catalog: nodes follow the given order and every
  declared dependency of every declared version becomes an edge, deduplicated
  by (target, constraint, optional). Duplicate or empty component ids are
  rejected.
- **Direct dependencies** — `Dependencies(id)` returns the declared
  requirements in declaration order, carrying `ID`, `Constraint` and
  `Optional`.
- **Transitive traversal** — `TransitiveDependencies(id)` walks the graph in
  deterministic pre-order without duplicates (unknown targets are kept as
  leaves).
- **Ordering** — `TopologicalOrder()` returns an install-friendly order where
  every dependency precedes its dependent; it fails with `ErrDependencyCycle`
  when the graph contains a cycle.
- **Cycle detection** — `Cycles()` returns every elementary cycle exactly once
  as a path (e.g. `["a","b","a"]` for `a→b→a`; self-dependencies surface as
  `["a","a"]`), deterministically ordered by the smallest node.

The graph model has no network, filesystem or presentation knowledge and is
the traversal/cycle foundation the resolver (#111) builds on.

### Version and dependency resolver

The domain layer resolves component requirements into concrete versions and an
install-friendly order — `entity.Resolver` in `internal/domain/entity`. It is
pure domain logic (no network or filesystem side effects) consuming the
catalog, the `versions:` metadata, SemVer constraints and target
compatibility.

- **Request** — `entity.Resolve` takes a `ResolutionRequest`: an ordered list of
  `VersionRequirement`s (component id + optional exact `Version` pin) and an
  optional `Target` (game + platform). An empty request fails with
  `ErrNoComponents`; a duplicate id fails with `ErrDuplicateComponentID`.
- **Constraint merging** — requirements on the same component merge into a
  single constraint (`>=1.0.0, <2.0.0`), deduplicated; contributions accumulate
  monotonically across selections (mirroring the dependency graph's edge union),
  so constraints are never silently dropped.
- **Selection policy** — the highest-ranked non-yanked version satisfying the
  merged constraint wins: SemVer precedence first, then declaration order;
  unparseable version ids rank below parseable ones (latest declared wins
  among equals). Components without a `versions:` block resolve to an implicit
  latest version and are assumed to satisfy any constraint.
- **Pins** — an exact `Version` requirement is never overridden; undeclared,
  yanked and conflicting pins fail with `ErrVersionNotFound`,
  `ErrVersionYanked` and `ErrUnsatisfiable`.
- **Dependencies** — required dependencies must resolve (unknown, incompatible
  or unsatisfiable → `ErrUnknownComponent`, `ErrIncompatibleTarget`,
  `ErrUnsatisfiable`); optional dependencies are attempted and silently dropped
  when their subtree cannot resolve.
- **Cycles** — resolution itself converges on cyclic graphs; only computing the
  install-friendly `Order` fails, with `ErrDependencyCycle` wrapping a cycle
  path.
- **Result** — `entity.Resolution` carries the per-component `ResolvedComponent`
  (version id, resolved dependency list) and a deterministic `Order` where every
  dependency precedes its dependents.

The resolver is foundational: it is consumed by the plan builder (#112), the
public application service (#113) and the CLI version selection (#114).

### Profiles

A catalog may declare **profiles** — reusable, named component stacks users can
select instead of enumerating components by hand. A profile lists component
requirements (`- rehlds`, `- regamedll@5.26.2.712` or mappings with
`version:`/`constraint:`) and carries display metadata; it owns no sources or
install steps.

```yaml
profiles:
  - id: csdm
    name: CSDM stack
    description: ReHLDS + ReGameDLL + CSDM
    components:
      - rehlds
      - regamedll@5.26.2.712
      - id: csdm_mod
        constraint: "^2.0.0"
```

Profiles flow through catalog composition like components: primary-catalog
profiles keep bare ids, secondary-catalog profiles are qualified
(`catalogID:profileID`) and their local component references are rewritten to
qualified form. Duplicate effective profile ids fail composition with
`ErrDuplicateProfileID`.

### Environment manifests (preview)

A manifest is a project-owned declarative description of the desired
environment: target game/platform plus an optional profile reference and/or
explicit component requirements. It describes WHAT to install — never HOW:

```yaml
schema_version: 1
game: cstrike
platform: linux
profile: csdm            # optional; explicit entries below override per id
components:
  - amxmodx@1.8.2        # explicit wins over the same profile entry
```

Precedence rules: explicit requirements are added to the profile's; when the
same component id appears in both, the explicit entry wins wholesale;
duplicate ids inside one list are rejected. Validation happens at load time
(strict schema, `ErrInvalidManifest`); game/profile references resolve against
the effective catalog during derivation (`ErrUnknownGame`,
`ErrUnknownProfile`).

The merged desired state feeds the existing resolver — no second resolution
path exists. Embedders use `appservice.DesiredState` / `appservice.ResolveManifest`;
CI can validate documents without touching the network:

```sh
go-rehlds-downloader manifest validate server.yaml [--json]
```

Exit codes: `0` valid, `1` unreadable file, `2` invalid document.

#### Manifest-driven provisioning (preview)

Three non-interactive subcommands materialize a manifest or flag selection —
the same selection model for all three: `--manifest <path>` **or** the legacy
`--component ids` / `--all`, plus `--os` / `--game` (explicit flags override
the manifest's values):

```sh
# Resolve versions + dependencies, print install order; no network writes
go-rehlds-downloader resolve --manifest server.yaml

# Preview what an install would download (release lookups only, no files)
go-rehlds-downloader plan --component rehlds,reapi --os linux [--json]

# Download and install in resolution order (dependencies first)
go-rehlds-downloader install --manifest server.yaml [--output ./server]
```

Both `resolve` and `plan` accept `--json` for machine-readable output.
Exit-code taxonomy (automation-friendly): `0` success, `2` invalid input or
configuration (usage errors, unknown game id, invalid/unreadable manifest),
`3` resolution failure (`ErrUnknownComponent`, `ErrVersionNotFound`,
`ErrVersionYanked`, `ErrUnsatisfiable`, `ErrDependencyCycle`,
`ErrIncompatibleTarget`, `ErrUnknownProfile`), `1` anything else. `resolve`
performs no network calls at all; `plan` only does release lookups (cached per
`--cache-ttl`) and fails before writing anything.

### Modular and remote catalogs

The effective component catalog is **composed** from a primary catalog plus any
number of optional secondary catalogs. The primary catalog is the embedded
`components.yaml` (or the user-managed `components.yaml` beside the executable);
its components keep bare IDs (`rehlds`, `regamedll`, ...) for backward
compatibility. Every additional catalog is loaded with `--catalog` (repeatable):

```sh
./go-rehlds-downloader \
  --catalog ./catalogs/csdm.yaml \
  --catalog https://raw.githubusercontent.com/<owner>/re-deathmatch/main/components.yaml \
  --list
```

A `--catalog` source is a **local YAML file path** or an **HTTPS URL**
(`http://`, `ftp://` and other schemes are rejected). Secondary catalogs must
declare a `catalog: { id: ... }` header; that id namespaces every component of
the catalog as `catalogID:componentID` (e.g. the `csdm` catalog contributes
`csdm:csdm_mod`). Qualified IDs are what `--component`, `--list` and the
application API use. Component order follows catalog order, then declaration
order. Duplicate component IDs, missing or duplicate catalog ids and invalid
catalog schemas abort the run with a typed error; local IDs from different
secondary catalogs never collide because they are namespaced.

Components from all composed catalogs are listed, resolved, downloaded and
installed exactly like primary components — the downloader needs no per-mod
code.

#### Publishing a custom mod catalog

A mod repository can publish its own `components.yaml` without changing this
project. The file declares a catalog namespace plus the components the mod
provides:

```yaml
catalog:
  id: redeathmatch
  name: ReDeathmatch
  version: "1.0"
  description: ReDeathmatch mod components

components:
  - id: redeathmatch
    name: ReDeathmatch
    sources:
      - kind: http
        url: https://github.com/<owner>/re-deathmatch/releases/latest/download/redeathmatch.zip
    install_plan:
      - op: extract
        from: addons/redeathmatch/*
        to: "{{ .GameDir }}/addons/redeathmatch/"
```

Users then point the downloader at the raw file over HTTPS and select the
qualified component:

```sh
./go-rehlds-downloader \
  --catalog https://raw.githubusercontent.com/<owner>/re-deathmatch/main/components.yaml \
  --component redeathmatch:redeathmatch
```

#### Remote catalog behavior and trust model

Remote catalogs are **untrusted declarative data**: they can only describe what
to download and how to install it, and can never execute arbitrary code (no
shell commands, no scripts). The following safeguards apply:

- **HTTPS only** — plain-HTTP URLs and redirects that downgrade to HTTP are
  rejected.
- **Size limit** — responses larger than 1 MiB are rejected.
- **Schema validation** — the document is parsed and validated against the
  catalog schema before any component is used. An invalid remote catalog fails
  with `ErrInvalidCatalog`, deliberately distinct from a network failure
  (`ErrRemoteCatalogFetch`).
- **Caching/TTL** — fetched catalogs are cached in `.catalog-cache.json` (next
  to the binary, falling back to the OS user cache dir) and refetched after the
  cache TTL (`CACHE_TTL` / `--cache-ttl`, default `1h`); `--refresh` forces a
  refetch. On a network error an expired entry is served as a fallback, so
  repeat runs stay usable while offline.
- **No implicit installation** — components from a remote catalog are installed
  only when explicitly selected (or `--all`); nothing is fetched or installed
  otherwise.

For automation, prefer **pinned** references (a release URL or a commit SHA in
the raw file path) over a mutable branch URL so installations stay reproducible.


## CLI reference

| Flag | Description |
|------|-------------|
| `--all` | Download all components |
| `--component ids` | Comma-separated component ids; `id@version` pins an explicit version (e.g. `rehlds,reapi@3.8.1.0`) |
| `--catalog source` | Load an additional component catalog: a local YAML path or HTTPS URL (repeatable). Secondary catalogs qualify their component ids as `catalogID:componentID` |
| `--os os` | Target OS: `linux`, `win32` (`windows` accepted as an alias; empty = every OS) |
| `--game game` | Target game (e.g. `cstrike`, `valve`); restricts the run to compatible components |
| `--output path` | Override the download directory |
| `--list` | List available components |
| `--export-components` | Export the embedded `components.yaml` beside the binary and exit |
| `--log-level level` | Log level: `debug`, `info`, `warn`, `error` |
| `--cache-ttl duration` | Release cache freshness window (e.g. `1h`, `30m`) |
| `--refresh` | Force fresh GitHub resolution, ignoring the cache |
| `--rate-limit rate` | Throttle downloads to bytes/s (e.g. `500k`, `2m`) |
| `--preserve-archives`, `-p` | Keep downloaded archive files after install |
| `-?`, `--help` | Show help |
| `-v`, `--version` | Show version |

Commands:
- `version` — print the version and exit
- `resolve` — resolve a manifest or flag selection to versions in install order (`--manifest path` / `--component ids` / `--all`, plus `--os`, `--game`, `--json`; no network calls)
- `plan` — resolve releases and preview the artifacts an install would fetch (`same selection flags` + `--json`; no filesystem writes)
- `install` — download and install a manifest or flag selection in resolution order (same selection flags + `--output path`, `--preserve-archives`)
- `manifest validate <path>` — validate an environment manifest (`--json` for machine-readable output); exit codes: 0 valid, 1 unreadable, 2 invalid
- `completion bash\|zsh\|fish\|powershell` — generate a shell completion script

The provisioning subcommands use the shared exit-code taxonomy: `0` success,
`2` invalid input/configuration, `3` resolution failure, `1` other failures.

Flag parsing is handled by [Cobra](https://github.com/spf13/cobra): unknown
flags and stray positional arguments are rejected with a message plus a
`Run 'go-rehlds-downloader --help' for usage.` hint, and shell completion
scripts can be generated with `go-rehlds-downloader completion bash|zsh|fish|powershell`.

> **`-?` in zsh**: zsh treats `?` as a glob character, so a bare `-?` fails with
> `no matches found: -?`. Quote it (`go-rehlds-downloader '-?'`) or use
> `--help` (or the `help` command) instead. Bash and fish accept it unquoted.

### Shell completion

The `completion` command prints a completion script to stdout; it does not
install anything by itself. Installation differs per shell:

```sh
# bash
go-rehlds-downloader completion bash > /etc/bash_completion.d/go-rehlds-downloader

# zsh (needs the script on fpath; the example uses ~/.zfunc)
mkdir -p ~/.zfunc
go-rehlds-downloader completion zsh > ~/.zfunc/_go-rehlds-downloader
# then add "fpath=(~/.zfunc \$fpath)" to ~/.zshrc and reload: compinit

# fish
go-rehlds-downloader completion fish > ~/.config/fish/completions/go-rehlds-downloader.fish
```

> **fish (workaround until native packages exist):** fish resolves completion
> scripts only for commands that are on `PATH`. While the binary lives in
> `./bin/`, tab-completion does not work when it is invoked as
> `./bin/go-rehlds-downloader`. Until the project ships proper packages
> (winget / Homebrew), install a symlink into a `PATH` directory:
>
> ```sh
> ln -sf "$PWD/bin/go-rehlds-downloader" /opt/homebrew/bin/go-rehlds-downloader
> ```
>
> Then start a new fish session and use the bare name `go-rehlds-downloader -`
> followed by `Tab`. The symlink points at the built binary, so it keeps
> working across rebuilds; re-create it after `make clean` (which removes
> `bin/`). Once release packaging exists, the installers will place the binary
> in `PATH` and this workaround becomes unnecessary.

### Environment variables

| Variable | Description |
|----------|-------------|
| `GITHUB_TOKEN` | Optional GitHub token (raises API rate limits) |
| `LOG_LEVEL` | Log level: `debug`, `info` (default), `warn`, `error` |
| `CACHE_TTL` | Release cache freshness window (default: `1h`) |
| `RATE_LIMIT` | Download rate limit in bytes/s (default: unlimited) |

## GitHub API rate limit

Without a token, GitHub allows about 60 API requests per hour per IP. If you
see **GitHub API rate limit exceeded** (or a `403`), provide a token:

```sh
export GITHUB_TOKEN=ghp_...
./bin/go-rehlds-downloader --all
```

## Release caching

Resolved releases are cached in `.releases-cache.json` (next to the binary,
falling back to the OS user cache dir). While the cache is fresh (default `1h`),
repeat runs make **zero** GitHub API calls. Generic components can reuse
expired release metadata after an API/network failure. Official AMX Mod X
requires a complete locally verified archive set for fallback (see below).

```sh
./bin/go-rehlds-downloader --all --cache-ttl 30m   # shorter freshness
./bin/go-rehlds-downloader --all --refresh         # ignore the cache
```

### AMX Mod X when GitHub is unavailable

Official AlliedModders AMX Mod X archives are checked against upstream SHA-256
when available. After a successful download, the downloader keeps a verified
copy of the complete set for that platform and game selection in the OS user
cache (`rehlds-downloader/official-amxx-v1`), even when it removes the output
archives. A cached set expires after seven days. Equivalent selections reuse
one slot; an all-platform selection requires both platforms in the same tag.

If GitHub's API throttles or is temporarily unavailable, the plan can use the
last fully verified local set for that selection. The downloader rechecks
every member before installing and reports the tag and cache reuse. If a
release asset is temporarily unavailable, only a complete cache for the
already-planned **exact tag** can replace it. Missing assets, checksum failures,
permissions and `--refresh` do not silently fall back.

## Logging

Every run writes a detailed log named after the binary (e.g.
**`go-rehlds-downloader.log`**) next to the executable, falling back to the OS
user cache dir; the file is truncated on each run.

- `debug` — maximal detail (API requests, per-byte progress, TUI transitions)
- `info` — main events (startup, component selection, downloads, results)
- `warn` — warnings only (e.g. missing `GITHUB_TOKEN`)
- `error` — errors only

## Local diagnostics

The downloader does not send usage analytics. For troubleshooting, set `REHLDS_TRACE_FILE=slow-run.json` and open the resulting local trace in Perfetto. See [local diagnostics](TELEMETRY.md).

## Development

```sh
make build    # build the binary
make test     # run unit tests
go vet ./...  # static analysis
```

Run `go build ./... && go vet ./... && go test ./...` after any change.

Pull requests also pass a quality gate: the full suite runs with the race
detector and shuffled test order, and total statement coverage must stay at or
above 75%. Tests use local `httptest` servers and temporary directories for
provider/download/install flows; they must not call the real GitHub API.

### Smoke test

```sh
# Build, list components, download one small component (~400 KB)
make build
./bin/go-rehlds-downloader --list
./bin/go-rehlds-downloader --component reapi --output ./rehlds_output

# Check the result
ls -lh ./rehlds_output/
# Expected: reapi-bin-5.29.0.358.zip

# Full parallel download check
./bin/go-rehlds-downloader --all --output ./rehlds_output

# Clean up artifacts
make clean
```

The TUI needs an interactive terminal — test it directly in iTerm/Terminal/
Cursor terminal: select 1–2 components with `SPACE`, press `ENTER` (confirm),
`ENTER` again to start.

## Cross-compilation and releases

See the [first release checklist](RELEASE-READINESS.md) before tagging a release.

Static binaries with `CGO_ENABLED=0` (config: `.github/.goreleaser.yaml`).
One command builds all release binaries into `dist/`:

```sh
goreleaser release --clean
# dry run without publishing:
goreleaser build --snapshot
```

Result:

```
dist/
├── go-rehlds-downloader_linux_amd64
├── go-rehlds-downloader_windows_amd64.exe
├── go-rehlds-downloader_windows_386.exe
├── go-rehlds-downloader_darwin_amd64
└── go-rehlds-downloader_darwin_arm64
```

Or build a single platform manually (`{app}_{GOOS}_{GOARCH}`, `.exe` for
Windows):

```sh
# Linux amd64
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o dist/go-rehlds-downloader_linux_amd64 ./cmd/downloader/

# Windows amd64 / 386
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o dist/go-rehlds-downloader_windows_amd64.exe ./cmd/downloader/
GOOS=windows GOARCH=386 CGO_ENABLED=0 go build -o dist/go-rehlds-downloader_windows_386.exe ./cmd/downloader/

# macOS Intel / Apple Silicon
GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -o dist/go-rehlds-downloader_darwin_amd64 ./cmd/downloader/
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o dist/go-rehlds-downloader_darwin_arm64 ./cmd/downloader/
```

Pushing a git tag `v*` triggers CI (`.github/workflows/release.yml`) which runs
tests, builds with GoReleaser and attaches the artifacts to a GitHub Release.
The CI matrix (`.github/workflows/ci.yml`) also builds and uploads binaries for
Linux, Windows and macOS on every push and pull request.

## Make targets

| Command | Description |
|---------|-------------|
| `make build` | Build `./bin/go-rehlds-downloader` for the current OS |
| `make run` | Build and run the TUI |
| `make tui` | Same as `make run` |
| `make cli` | Build and download everything (`--all`) |
| `make test` | Run unit tests |
| `make clean` | Remove `bin/`, `dist/`, logs, `rehlds_output/` and the cache |

> Note: release builds are handled by GoReleaser (`.github/.goreleaser.yaml`),
> not by the Makefile.

## Architecture

```
cmd/downloader/          — entry point; switches between TUI (no args) and CLI
pkg/appservice/          — public embeddable application service (the app API)
internal/
  app/                   — dependency wiring (composition root)
  domain/
    entity/              — entities and ports (pure layer)
    version/             — semantic versions and constraints
  usecase/               — CQS: download command + release/catalog queries
  infrastructure/        — source resolver/providers, GitHub API client, filesystem, cache, config, logging
  presentation/
    cli/                 — cobra root command and console mode
    tui/                 — bubbletea interface
internal/infrastructure/config/components.yaml  — component catalog (source of truth)
```

Dependencies point inward: `domain` imports nothing from the repo (only the
stdlib and pure third-party libraries such as the SemVer implementation used by
`internal/domain/version`), `usecase` depends only on `domain`,
`infrastructure` implements the ports, and `presentation`/`app` wire
everything together. `pkg/appservice` is the only public package — the stable
boundary other Go programs import — and talks to the same use cases the CLI and
TUI drive.

### TUI: The Elm Architecture

The TUI is built with [bubbletea](https://github.com/charmbracelet/bubbletea),
which follows **The Elm Architecture** (Model–Update–View, an MVU pattern
conceptually similar to MVI):

- **Model** — the UI state; each screen is its own `tea.Model`;
- **Update** — every interaction arrives as a `tea.Msg`, and the model returns
  a new state plus a command;
- **View** — the state is rendered as a string, recomputed on every update.

The root model in `internal/presentation/tui/tui.go` acts as a **router**: it
owns the shared chrome (title, step bar) and routes typed transition messages
to the active screen. Screens never know about the router or each other — they
only emit messages like `ContinueMsg`, `SelectionConfirmedMsg`,
`DownloadRequestedMsg` or `BackMsg` (defined in `shared/msg.go`), which keeps
every screen testable in isolation.

## Embedding the downloader as an application service

The downloader exposes a stable, public application API in `pkg/appservice` so
other Go programs (Telegram/VK bots, GitHub Actions, alternative CLIs) can drive
planning and installation without Cobra, Bubble Tea or terminal formatting. The
CLI and TUI are thin adapters over the same use cases this package wraps.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/wopox1337/golang-rehlds-downloader/pkg/appservice"
)

func main() {
	ctx := context.Background()
	svc, err := appservice.New(appservice.Options{})
	if err != nil {
		log.Fatal(err)
	}

	plan, err := svc.Plan(ctx, appservice.PlanRequest{
		ComponentIDs: []string{"rehlds", "reapi"},
		TargetOS:     "linux",
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, c := range plan.Components {
		for _, a := range c.Artifacts {
			fmt.Printf("%s @ %s -> %s\n", c.Component.ID, a.Version, a.Name)
		}
	}

	result, err := svc.Install(ctx, appservice.InstallRequest{
		ComponentIDs: []string{"rehlds", "reapi"},
		TargetOS:     "linux",
	}, func(ev appservice.ProgressEvent) {
		fmt.Println(ev.SourceID, ev.Downloaded, ev.Total, ev.Status)
	})
	if err != nil {
		log.Fatal(err)
	}
	if result.Err != nil {
		log.Printf("partial failures: %v", result.Err)
	}

	res, err := svc.Resolve(ctx, appservice.ResolveRequest{
		Requirements: []appservice.ResolveRequirement{{ID: "rehlds", Version: "3.8.1.0"}},
		TargetOS:     "linux",
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, id := range res.Order {
		fmt.Printf("resolved %s @ %s\n", id, res.Components[id].Version)
	}
}
```

The full runnable example lives in [`examples/embed/`](examples/embed/); try it
with `go run ./examples/embed`.

### Service contract

- **`New(Options)`** wires the whole application graph (catalog, source
  providers, cache, filesystem storage, installer). `Options` mirrors the CLI
  knobs: `CacheTTL`, `ForceRefresh`, `RateLimitBytesPerSec`, `GitHubToken`
  (empty falls back to the `GITHUB_TOKEN` environment variable) and `Catalogs`
  (additional local/remote catalogs composed on top of the default, as with
  `--catalog`). One `Service` is safe for concurrent use by independent
  jobs/callers.
- **`ListComponents(ctx)`** returns the catalog as structured `Component`
  values (plain strings/slices — no internal imports required). Components from
  secondary catalogs carry their qualified ids and `CatalogID`. Declared
  version metadata is exposed via `Component.Versions`
  (`Version{ID, Tag, Name, Dependencies, Yanked, YankedReason, Description}`).
- **`ListGames(ctx)`** returns the catalog's target games (`Game{ID, Name,
  Dir}`) in declaration order — the ids accepted by `TargetGame` /
  `Target.GameID`.
- **`ListComponentsForTarget(ctx, Target)`** pairs every catalog component with
  its compatibility against a game/platform target
  (`ComponentAvailability{Component, Compatible, IncompatibilityReason}`), so
  frontends can render unavailable components as disabled instead of offering
  components that would fail at install time.
- **`ListCatalogs(ctx)`** returns the composed source catalogs in composition
  order (primary first) as `Catalog` provenance metadata (`ID`, `Name`,
  `Version`, `Description`, `Source`, `SourceKind`).
- **`GetRelease(ctx, GetReleaseRequest)`** resolves the latest release of a
  component source for version previews.
- **`Resolve(ctx, ResolveRequest)`** resolves explicit version requirements
  against the catalog into a deterministic `Resolution` — every component
  required directly or transitively with its selected catalog version, its
  resolved dependencies and the install-friendly order. Each
  `ResolveRequirement` is an id plus an optional exact `Version` pin, an
  optional `Constraint` (participates in constraint merging) and an optional
  provenance `Source` label; `TargetGame`/`TargetOS` filter by compatibility.
  It is pure catalog/domain work (no network or filesystem access), so it is
  safe for preview, dry-run and audit flows. The returned
  `Resolution.Explanations` map carries structured diagnostics per component
  (`Origin`, `MergedConstraint`, `Reason`, `RejectedCandidates`,
  `ConstraintSources`) so callers can explain version decisions without
  duplicating resolver logic. Failures are typed: `ErrUnknownComponent`,
  `ErrVersionNotFound`, `ErrVersionYanked`, `ErrUnsatisfiable`,
  `ErrDependencyCycle`, `ErrIncompatibleTarget`.
- **`Plan(ctx, PlanRequest)`** resolves releases and selects artifacts into an
  immutable `Plan` without touching the filesystem — the dry-run/preview step.
  `PlanRequest.TargetGame` and `.TargetOS` are optional constraints;
  incompatible components are rejected with `ErrIncompatibleTarget`. Besides
  `ComponentIDs` (legacy latest-only selection), a `PlanRequest` can carry
  `Requirements` (same shape as `ResolveRequest.Requirements`): the plan then
  follows the deterministic resolution order — dependencies first, each
  component carrying its selected version — and a resolution failure aborts
  the plan before any release lookup.
- **`Install(ctx, InstallRequest, ProgressReporter)`** runs download + install
  and returns a structured `InstallResult` (per-component/per-archive results
  with their own errors). `InstallRequest.OutputPath` overrides the staging
  directory, `PreserveArchives` keeps archives after installation,
  `TargetGame`/`TargetOS` constrain the run like `Plan`, and `Requirements`
  select the component set through the resolver exactly as in `PlanRequest`.
- **Cancellation:** every method takes `context.Context`; cancelling it stops
  in-flight downloads and aborts installation.
- **Progress:** the `ProgressReporter` callback receives `ProgressEvent{SourceID,
  Downloaded, Total, Status}` values. It runs synchronously on the job's
  goroutine; buffer/forward events if you need asynchronous delivery.
- **Typed errors:** failures can be classified with `errors.Is` against
  `appservice.ErrNoComponents`, `appservice.ErrComponentNotFound`,
  `appservice.ErrNoActiveSources`, `appservice.ErrNoBinaryAsset`,
  `appservice.ErrInvalidTargetOS`, `appservice.ErrUnknownGame`,
  `appservice.ErrIncompatibleTarget`, the resolver sentinels
  `appservice.ErrUnknownComponent`, `appservice.ErrVersionNotFound`,
  `appservice.ErrVersionYanked`, `appservice.ErrUnsatisfiable`,
  `appservice.ErrDependencyCycle`, and the catalog sentinels
  `appservice.ErrInvalidCatalog`, `appservice.ErrRemoteCatalogFetch`,
  `appservice.ErrUnsupportedCatalogScheme`, `appservice.ErrMissingCatalogID`,
  `appservice.ErrDuplicateCatalogID`, `appservice.ErrDuplicateComponentID`,
  `appservice.ErrNoCatalogs` and `appservice.ErrRemoteCatalogTooLarge`.

Telegram/VK integration intentionally lives outside this repository: bots are
separate applications consuming this package. See issue #18 for the target
architecture.

## License

MIT.
