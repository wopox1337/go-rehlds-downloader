# First release readiness

Baseline audited: `b05d6f3`. The repository is private and had no releases at
audit time. This checklist is not a request to change visibility or create a tag.

## Before distributing the first beta

- [ ] **Constrain installation to the selected root.** Treat catalog operation
  paths, archive entry names and any on-disk links as untrusted. Enforce the
  boundary for extract, copy, move, remove and patch, including existing links;
  exercise the same installer through an isolated fixture on Linux and Windows.
- [ ] **Verify artifacts before extraction.** Carry upstream digests through
  release resolution where available (or pin hashes in the catalog); verify
  fresh downloads and cache hits. Report a precise diagnostic when verification
  is unavailable or fails. Keep installation staged and preserve prior good
  output when a download, check or extraction fails.
- [ ] **Ship reproducible, tested archives.** Pin the release Go and GoReleaser
  versions; use a Go release that still receives security patches. Build archives
  without publishing on a release candidate, validate contents and checksums, and
  run the packaged `--version` and a fixture install natively on each advertised
  platform. Add macOS arm64 or remove it from the advertised platforms.
- [ ] **Make installation and redistribution unambiguous.** Add the full MIT
  license text with the correct copyright attribution (README already says
  MIT). Decide whether to migrate the module import path from the previous
  repository name before publishing it. Fix the quick-start smoke example:
  archives are removed by default, so check an installed file in `dist/` or
  explicitly pass `--preserve-archives`.
- [ ] **Validate real inputs once per release candidate.** Test an isolated
  Linux Counter-Strike install from current upstream assets, then check Windows
  output and a pinned/versioned run. Verify actual installed files, not only
  HTTP status or archive name. Check TUI in a real terminal and failure/cancel on
  a partial download. Keep automated CI fixtures independent of the public
  GitHub API and the external component CDNs.

The latest baseline CI was green with 78.3% statement coverage. Linux tests
and Windows/macOS cross-builds are useful, but a cross-build is not platform
runtime verification. The latest asset names matched the catalogue globs for
all seven GitHub-hosted components; that check does not validate archive
content or startup.

Related work: [release tracker #36](https://github.com/wopox1337/go-rehlds-downloader/issues/36),
[landing page draft #170](https://github.com/wopox1337/go-rehlds-downloader/issues/170), and
[local reliability diagnostics #95](https://github.com/wopox1337/go-rehlds-downloader/issues/95).
Smoke-test the optional analytics relay only if deploying it; it need not block a
release with telemetry disabled. Package-manager distribution can follow after
the first verified binary archives.

## Release candidate validation

The Release workflow packages without publishing and tests the exact archive
for Linux amd64, Windows amd64 and 386, and Intel/Apple Silicon macOS. Run on
a pull request or dispatch it on a branch for a snapshot: only a pushed
`v*` tag can publish, and only after every packaged smoke test passes. The
smoke test checks the version, a direct-catalog install and reinstall,
checksum failure, and an unavailable download. It never uses an external
download service or starts a game server.

Keep the upstream live smoke test separate. An archive without an upstream
or catalog-provided checksum is reported as unverified, and a multi-file
install is not a transaction. Use a fresh output directory for release
checks and do not describe fixture tests as coverage of every upstream
archive or a live server.
