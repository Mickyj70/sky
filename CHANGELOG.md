# Changelog

Version numbers identify source release candidates/releases; prototype checkpoints are listed in Git history. The first source candidate is `v0.2.0-rc.1`; no stable release or prebuilt release binaries are published by this change.

## Unreleased

## 1.5.0

- Add the offline provider catalog and fixture-tested provider routing and reconciliation (#72).

## 1.4.0

- Add offline replay and traffic analytics, and fix concurrent daemon startup and Windows redirected input (#66).

## 1.3.0

- Add circular geofences, altitude thresholds, and a persistent local alert inbox (#59).

## 1.2.0

- Add durable background tracking, supervised macOS start and stop, and read-only dashboard attachment (#52, #55).

## 1.1.0

- Add a terminal dashboard for bounded live tracking and offline watch captures (#46).

## 1.0.0-rc.1

- Preview the 1.x compatibility policy and validate native binary packaging and recovery against the prior binary prerelease.

## 0.5.0-rc.1

- Native binary prerelease for Linux amd64, Apple Silicon macOS and Windows amd64. Archives include SHA-256 sidecars and build provenance.

### Included since 0.3.0-rc.1

- Added an internal dated-flight model and synthetic coverage for service dates, codeshares, ambiguity and timing conflicts (#28).
- M3 provider desk evaluation and ADR 0004 record the owner's $0/month evaluation-only decision, adoption gates and next offline model issue #28. No provider is selected and no runtime/data/dependency changes are introduced.

## 0.3.0-rc.1 — 2026-11-21 (source candidate preparation)

### Added

- Offline history queries with normalized target/time filters, deterministic bounded pages, payload validation and provider attribution.
- Page-based JSON/CSV export with known aircraft fields/units, missing-value preservation and spreadsheet-safe source text.
- Offline history pruning that previews by default and deletes only with `--apply`, with transactional counts and rollback tests. Existing history/watchlist schema 1 is unchanged.

- Opt-in `watch run --record` with durable local snapshot deduplication and configurable transactional retention (default 30 days).
- Independent schema-1 `history.db`, offline status, verified backup and non-overwriting restore; saved-watchlist schema and M1 compatibility are unchanged.
- History recording, retention failure, replay and recovery fixture tests and ADR 0003. No implicit schema migration is introduced.

### Changed

- Candidate CLI/provider identity is `0.3.0-rc.1`. The published `v0.2.0-rc.1` source candidate is unchanged.
- M2 recording/query/export is merged. Issue #24 adds clean-source native cross-version history recovery, export/prune walkthroughs and hashed fixture/validator evidence. Tag publication follows green validation; no stable-release or platform-binary claim.

## 0.2.0-rc.1 — 2026-11-20 (source candidate)

### Added

- Go/Cobra commands for registration/ICAO hex and callsign lookup, nearby traffic and regional airline-prefix activity.
- Table/JSON lookup output, UTC snapshot/retrieval times, typed provider errors, timeouts and cancellation.
- Persistent schema-1 SQLite watchlists with normalized unique targets, platform data paths, idempotent mutations and JSON output.
- Consistent SQLite snapshot backups and validated restore into a new directory without overwriting data.
- Quota-aware foreground scheduler with finite per-run allowances, deduplication, cooldowns, bounded backoff and injectable time/provider interfaces.
- `watch run` plain text/NDJSON events, observed/stale/missing/unknown states, meaningful-change suppression and accurate stop accounting.
- Open-source contributor/security policies, architecture/roadmap/recovery documentation, checkpoints, CI and dependency update configuration.
- Clean-source release validation with real-binary persistence/recovery, fixture polling/error/cancellation coverage and schema-1 baseline compatibility checks.

### Changed

- Canonical `internal/version` identity sets both CLI version and HTTP user agent to `0.2.0-rc.1`.
- Lookup and watch-stream JSON/exit contracts are documented separately.

### Fixed

- Provider redirects are rejected without mutating caller-owned client settings.
- Existing watchlists are validated through deferred reads; only fresh initialization reserves the writer lock.
- Missing/zero readings stay distinct; invalid or oversized provider responses fail explicitly.

### Compatibility and limits

- Requires Go 1.24+; normal builds are CGO-free. Race tests need the usual supported C toolchain.
- No schema migration from the earlier schema-1 watchlist checkpoint.
- Request allowances are per foreground run, not shared provider daily quotas.
- Source candidate only; prebuilt binaries, stored observation history and stable 1.0 guarantees remain future work.
