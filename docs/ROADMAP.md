# Sky roadmap

Status: Stable 1.0 is published. The next phase adds local tracking and analysis. Updated 2026-12-08.

## Product goal

A dependable terminal tool for finding aircraft, following saved aircraft and airline activity, and understanding dated flights. It should work locally, produce useful human and script output, and make data freshness and provider cost visible.

The first usable product is a CLI. A hosted service becomes a separate decision only when continuous alerts, shared credentials, or multiple users need it. Putting the source on GitHub does not require hosting a backend.

## Where we are

The Go CLI supports live aircraft and regional airline lookups, saved SQLite watchlists, bounded polling, and opt-in local history with offline queries and JSON/CSV export. Main also supports searches by named location and local-day history filters (PR #41), and includes the Go 1.24-compatible SQLite update (PR #42).

| Work | Status | Evidence / next action |
| --- | --- | --- |
| M0 project foundation | Core complete | Windows PowerShell contributor guide remains open (#11 / PR #15) |
| M1 saved tracking | Complete | Source candidate `v0.2.0-rc.1` |
| M2 local history | Complete | Source candidate `v0.3.0-rc.1` |
| M3 provider evaluation and offline flight model | Complete | #27 and PR #30; commercial integration deferred under the $0 provider budget |
| M4 binary distribution | Prerelease shipped | Native packages and checksums for Linux amd64, macOS arm64, and Windows amd64 |
| M5 stable 1.0 | Published | [`v1.0.0`](https://github.com/Mickyj70/sky/releases/tag/v1.0.0) |

Prototype checkpoint: `checkpoint/prototype-2026-11-15` (`b0ff308`). Later checkpoints are annotated Git tags; see RECOVERY for code and data rollback.

## After 1.0

| Target | Deliverable | Acceptance |
| --- | --- | --- |
| v1.1 | Terminal dashboard | Show observation freshness, failures and remaining requests in offline captures and bounded live polling. |
| v1.2 | [Background tracking](decisions/0005-background-tracking.md) | Persist scheduling and request accounting across restarts. Let the dashboard attach to the tracker. |
| v1.3 | Geofencing and alerts | Detect observed region and altitude transitions, account for stale data, and deduplicate notifications across restarts. |
| v1.4 | Historical replay and local analytics | Replay recorded tracks with explicit gaps and summarize observed traffic. |
| v1.5 | [Provider groundwork](PROVIDERS.md) | Test provenance, failover and conflict handling with fixtures. Add live integrations only after reviewing coverage, cost and usage rights. |

Homebrew and Scoop can progress alongside v1.1. After geofencing, prototype a standalone Rust ADS-B decoder and use recorded frames to benchmark bounded ingestion. Hosted APIs, distributed storage and a web dashboard depend on measured workload, demand for remote access and redistribution rights. The provider budget remains $0/month.

### v1.2 — Background tracking

1. **Durable state.** Store the polling interval, next cycle, remaining allowance, and provider cooldown separately from the watchlist and history. Reserve each request before dispatch. Verify concurrent reservations and recovery after interruption.
2. **Tracker lifecycle.** Give each data directory one tracker. Reuse the watch scheduler and reload saved targets each cycle. Verify cancellation during a lookup, a persisted retry deadline, and an exhausted budget that idles.
3. **Supervision and CLI.** Add explicit configuration, foreground execution, local status, and macOS supervised start and stop. Exercise duplicate starts, terminal closure, failure restart, and graceful shutdown on native macOS.
4. **Dashboard attachment.** Publish the latest observations locally and show the daemon running state, freshness, and remaining budget in the dashboard. Test with a fixture provider and assert that attaching adds zero lookups.
5. **Release acceptance.** Verify history opt-in, recovery, and platform packaging. Document the first supported supervisor and how other platforms run the foreground command. Publish versioned archives and update the install guide.

### v1.3 — Geofencing and alerts

1. Define saved regions and rules. Ship circles and altitude thresholds first. Add validated polygon boundaries if usage warrants them. Document coordinate units, inclusive boundaries, and freshness requirements.
2. Evaluate transitions against recorded observation fixtures. Define first-observation behavior and how stale, missing, and conflicting positions affect region entry and exit.
3. Persist rule state and a delivery queue. Use stable event identifiers to deduplicate retries and restarts. Test recovery around event generation and delivery.
4. Ship a local notification channel first. Add configurable external channels after retry, failure reporting, and secret handling are verified. Describe events as observed transitions.
5. Add end-to-end fixtures for the daemon, rules, and delivery queue. Verify recovery and publish the feature with examples.

### v1.4 — Historical replay and local analytics

1. Define ordered playback from local recorded observations. Preserve timestamps and provenance, handle ties deterministically, and mark gaps and stale positions.
2. Build replay controls for a target and time window with pause, seek, and adjustable speed. Add route and altitude views after the playback model passes fixtures.
3. Add offline summaries for observed traffic density, altitude distribution, and operator activity. Document time zones, units, coverage, and how counts are derived.
4. Validate playback and summaries against synthetic trips, duplicate snapshots, and empty or incomplete histories. Benchmark representative large local histories and keep archive recovery compatible.
5. Package the replay and analytics commands with examples and verify that they operate offline.

### v1.5 — Provider groundwork

1. Define per-provider capabilities, health, and provenance. Keep existing lookup and watch contracts compatible.
2. Add synthetic adapters and deterministic identity resolution. Cover missing identifiers, conflicting position or timestamps, and source attribution.
3. Implement failover and shared accounting for attempted requests. Test cooldowns, recovery, and conflicts under fixtures before enabling more live sources.
4. Evaluate candidate live sources for cost, coverage, retention, attribution, and redistribution rights. The documented provider budget is $0/month. Ship fixture-validated improvements within that budget and enable additional providers only after terms and budget are confirmed.
5. Verify compatibility and publish the provider groundwork. Use measured usage and load tests to decide whether hosted ingestion or APIs are warranted.

## Delivery sequence

The version numbers below identify milestone targets. Published candidates are listed above. Complete one milestone before expanding the next. Use small issue-sized PRs within each milestone; do not put a whole milestone in one PR. Effort describes relative scope, not promised dates.

| Milestone | Target | User outcome | Effort | Depends on |
| --- | --- | --- | --- | --- |
| M0: Project foundation | 0.1.1 | Reproducible development, visible progress, recoverable changes | Small | Prototype |
| M1: Saved tracking | 0.2.0 | Save aircraft and follow observations without uncontrolled polling | Medium | M0 |
| M2: Local history | 0.3.0 | Inspect and export observations collected on this machine | Medium | M1 |
| M3: Airline and flight context | 0.4.0 | Resolve dated commercial flights and richer operator context | Large; provider-dependent | M2, provider decision |
| M4: Distribution and terminal experience | 0.5.0 | Install supported binaries and use tracking comfortably | Medium | M1–M3 |
| M5: Stable release | 1.0.0 | Rely on documented commands, data contracts, and upgrades | Medium | M4 |

### M0 — Project foundation

Deliver:

- Git repository with prototype checkpoint, plan, decision log, changelog, and recovery instructions.
- Public GitHub remote, MIT licensing, contributor guidance, issue backlog, and milestones; use a project board when permissions allow.
- CI for formatting, tests, race detection, vet, and compilation; automatic checks on PRs.
- Small PR workflow with explicit acceptance criteria and validation evidence.
- Defined output/error contract, provider boundary, and fixture coverage for current commands.

Exit criteria:

- A fresh checkout builds and passes checks with the documented Go versions.
- CI is green on GitHub, the initial issues are linked to milestones, and main requires checks where the account supports it.
- The prototype can be checked out and built in a separate worktree using the recovery guide.
- Current behavior is documented, including regional airline filtering and missing data.

Current status: the core foundation is complete. #4, #5 and #10 are closed; branch protection and private reporting were verified active. Windows contributor documentation (#11 / PR #15) remains under review. A Projects board is optional; labels and milestones already track progress.

### M1 — Saved tracking

Current status: storage/recovery (#6), scheduler (#7) and observation output (#8) have merged. Release validation (#9 / PR #20) is complete with source candidate `v0.2.0-rc.1`. See RELEASE_VALIDATION.md for the repeatable acceptance checks and WATCH_RUN.md for the implemented contract.

Implemented saved-target and live commands:

```sh
sky watch add --registration G-VBEL
sky watch add --hex 4073ce
sky watch list
sky watch remove --registration G-VBEL
sky watch run --interval 5m --max-requests 100
```

Deliver:

- An application config/data directory with platform-appropriate paths and an override for tests and automation.
- SQLite storage for watchlist targets, uniqueness rules, schema versioning, and backup support.
- One polling scheduler that deduplicates targets and enforces a user-selected request budget.
- Explicit accounting for how many upstream calls each cycle needs; stop when the per-run budget is exhausted.
- Handling of Retry-After in both seconds and HTTP-date form, bounded backoff, interrupt cancellation, and transient failures.
- Change events based on observations; missing coverage must not generate a definitive landed event.
- A documented freshness policy for new, stale, and missing observations.

Exit criteria:

- Watchlists survive restarts; duplicate targets cannot create duplicate scheduled requests.
- A fake clock and local provider prove polling stays within its per-run budget, respects 429 cooldowns, and stops cleanly. Shared account/IP daily limits are a separate provider constraint.
- Interrupted writes preserve the last valid watchlist; backup and recovery are exercised.
- `watch run` clearly states that tracking stops when the process exits.

### M2 — Local history

Complete: #21 / PR #23 added opt-in snapshot recording in a separate history database, replay dedupe, retention and independent backup/restore. Complete: #22 / PR #25 added offline queries, explicit pruning and exports. Complete: #24 / PR #26 validated M2 release/cross-version recovery and published source candidate `v0.3.0-rc.1`; candidate feedback remains. See HISTORY.md and ADR 0003. No schema migration is introduced; future migrations require verified automatic pre-migration backups and transactional failure/recovery tests.

Proposed commands:

```sh
sky history --registration G-VBEL --since 24h
sky history --registration G-VBEL --since 24h --json
sky history export --registration G-VBEL --format csv
```

Deliver:

- Timestamped observations with provider identity, provider snapshot time, retrieval time, and aircraft identifiers.
- Dedupe rules for repeated snapshots, indexed time queries, configurable retention, and disk usage visibility.
- Date range filtering and CSV/JSON export with documented units and timezone behavior.
- Explicit distinction between locally collected history and provider historical data.
- Versioned, transactional migrations; automatic pre-migration backups and a documented restore path.

Exit criteria:

- Replaying the same fixture does not create unintended duplicate observations.
- History can be queried offline and exports match stored observations.
- Retention and migration failure/recovery are tested against a real temporary SQLite database.
- A prior compatible release can use restored pre-migration data without schema errors.

### M3 — Airline and flight context

Issue #27 completed the provider comparison and PR #30 merged the provider-neutral dated-flight model with synthetic fixtures. Commercial integration remains deferred under the $0/month budget and requires a confirmed plan, usage rights, and authorized coverage samples. See [provider evaluation](PROVIDER_EVALUATION.md).

Proposed commands (provider capabilities must be confirmed first):

```sh
sky flight UA123 --date 2026-11-15
sky airline UAL --airport LHR
```

Deliver:

- A written provider decision covering available fields, sample coverage, request pricing, quotas, permitted storage, attribution, and redistribution.
- A provider-neutral aircraft/flight model; isolate provider-specific fields inside adapters.
- IATA/ICAO airline code resolution, dated flight identity, explicit operating/marketing carrier handling, and timezone-aware dates.
- Provider-supported scheduled/estimated/actual times and status; missing values stay unknown.
- If an authoritative fleet dataset is available, expose fleet membership separately from observed callsign activity.

Exit criteria:

- A confirmed provider and budget support the intended functionality; unknown pricing or rights block this integration, not M0–M2.
- Fixtures cover flight-number reuse across dates, codeshares, aircraft changes, missing registration, and conflicting timestamps.
- Existing open-data commands continue to work without the commercial provider key.
- Documentation distinguishes observed position, scheduled flight status, and fleet membership.

### M4 — Distribution and terminal experience

PR #32 merged native verification for Linux amd64, macOS arm64 and Windows amd64. Issue #33 added versioned CI archives, checksums and installation guidance. PR #35 published the first binary prerelease. The Linux install and rollback walkthrough is recorded in [binary installation](BINARY_INSTALL.md). Native packaging and recovery CI also passed on Apple Silicon macOS and Windows amd64.

Deliver:

- Release binaries and SHA-256 checksums for Linux/macOS/Windows on supported architectures.
- A selected SQLite implementation and verified cross-platform build story before promising binaries.
- Build-time version metadata, shell completion documentation, installation and upgrade instructions.
- Optional interactive watch screen that uses the same scheduler and budget as noninteractive commands.
- Accessible plain-text output, predictable noninteractive behavior, and no secrets in logs or release assets.

Exit criteria:

- Each advertised platform is built automatically; available runners smoke-test binaries and persistence.
- Release version matches `sky --version`; checksums and asset names are correct.
- The prior release remains available, and downgrade/restore instructions are exercised.
- A user can install and complete an aircraft lookup using only the README.

### M5 — Stable 1.0

See the proposed [compatibility policy](COMPATIBILITY.md) and [release checklist](RELEASE_CHECKLIST.md).

Deliver:

- A supported JSON schema and documented exit codes, command compatibility, and deprecation policy.
- Tested install, upgrade, backup, restore, and downgrade paths from supported prior versions.
- Operational guidance for quotas, retention, provider outages, credentials, and coverage limitations.
- A reviewed release checklist and no unresolved release-blocking issues.

Exit criteria:

- M0–M4 acceptance criteria are satisfied; any intentionally deferred capability is clearly marked.
- Critical flows pass offline tests; optional live provider checks have recorded dates and results.
- Recovery from a failed code release and a failed database migration has been demonstrated.
- No known data-loss, credential-leakage, or budget-overrun defect remains open.

## Deferred infrastructure

A web dashboard, hosted multi-user service, mobile app, raw ADS-B decoding, full global fleet ingestion, and external notification integrations were outside the stable 1.0 scope. Reconsider only after the CLI tracking workflow works well and there is a concrete use case.

## Planning rules

1. Acceptance criteria determine completion; writing code alone does not close a milestone.
2. `docs/STATUS.md` records the current focus and next task. Issues track individual changes once GitHub is set up.
3. Record architectural decisions under `docs/decisions/` before changes with broad compatibility or data implications.
4. Every completed issue includes evidence and a rollback note. Data migrations need backups before release.
5. Tags identify tested checkpoints. GitHub is the off-machine copy of code; local databases need a separate backup process.
6. Set calendar estimates after the M1 storage/scheduler design and the M3 provider evaluation, rather than inventing dates now.
