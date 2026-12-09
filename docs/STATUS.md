# Current project status

Updated: 2026-12-08. Current focus: **v1.1 publication and v1.2 background-tracking acceptance**. The [published stable 1.0 release](https://github.com/Mickyj70/sky/releases/tag/v1.0.0) includes native binaries for Linux amd64, Apple Silicon macOS, and Windows amd64.

## What is complete

| Work | Evidence |
| --- | --- |
| Public MIT-licensed Go repository, contribution workflow, CI and rollback checkpoints | Core foundation issue #4 closed; branch protection and private reporting verified active 2026-11-20 |
| Live plane/callsign/nearby/regional airline lookups, JSON tables, typed errors and cancellation | #5 / PR #14; help examples #10 / PR #13 |
| Saved SQLite watchlists, platform paths, idempotent mutations, snapshot backup and safe restore | #6 / PR #16 |
| Redirect rejection and read validation without unnecessary writer-lock contention | PR #17 |
| Live watch command, observation states, text/NDJSON events and clean shutdown | #8 / PR #19, merged 2026-11-20 |
| M1 clean-source and schema-1 recovery validation, source candidate | #9 / PR #20, merged 2026-11-20; `v0.2.0-rc.1` |
| Opt-in snapshot recording, durable dedupe/retention and independent history recovery | #21 / PR #23, merged 2026-11-20 |
| Offline queries, paginated JSON/CSV export and preview/apply pruning | #22 / PR #25, merged 2026-11-21 |
| M2 native cross-version recovery validation and source candidate | #24 / PR #26, merged 2026-11-21; `v0.3.0-rc.1` |
| Bounded polling engine with injectable clock/provider, deduplication, cooldowns and backoff | #7 / PR #18, merged 2026-11-19 |

## Current main

PR #30 merged the offline dated-flight model. Commercial adoption remains deferred under the $0 budget. Native Go 1.24 tests and CGO-free binary recovery smoke checks landed in PR #32.

Since the 1.0 release candidate, PR #41 added named-location searches and local-day history filters. PR #42 updated SQLite while preserving Go 1.24 support. CI passed on main at `a13e241`.

See [history guide](HISTORY.md), [history decision](decisions/0003-observation-history.md), [watch contract](WATCH_RUN.md), and [architecture](ARCHITECTURE.md).

## What remains, in order

1. Publish v1.1 with the merged live dashboard and offline capture viewer from PR #46. See [release tracking](https://github.com/Mickyj70/sky/issues/47).
2. Review the [v1.2 background-tracking stack](ROADMAP.md#v12--background-tracking). It adds durable request accounting, supervised macOS start and stop, and dashboard attachment. Local macOS checks passed start, stop, duplicate-start rejection, and launchd crash restart with the same request allowance. Go 1.24, race checks, and CGO-free builds for Linux, macOS, and Windows passed. Merge the stack and verify native CI packaging before tagging v1.2.

Parallel work: Windows PowerShell contributor instructions are still open in issue #11 / PR #15. This does not block the watch implementation.

## Operational limits

- The watch request budget is per foreground run, not a shared account/IP daily quota. Restarts, other processes and unrelated commands can spend additional requests.
- Targets are loaded once per run. Editing the saved list requires restarting to reload it.
- Position states describe data freshness at each poll. They do not establish scheduled flight status.
- History recording is locally collected and opt-in; offline queries/exports have merged. Multi-page exports require an unchanged dataset for stable offsets. Tracking runs in the foreground. External alerting is deferred.
- Current direct dependencies are Cobra v1.10.2 and modernc.org/sqlite v1.46.1; Go 1.24+ remains required. No new Go dependency is needed for history query/export.

## Verification and checkpoints

The implementation PR records current local/hosted check evidence. Prior milestones have race tests, vet, CGO-disabled build and local HTTP/SQLite fixtures. Cross-build evidence does not claim native runtime support on every target.

Annotated `checkpoint/*` tags preserve tested source states. They do not contain local watchlists or credentials. SQLite backups and restore compatibility remain separate from Git rollback; see RECOVERY.md. Do not overwrite shared checkpoints or rewrite shared main history.

## Progress maintenance

GitHub issues/PRs are the acceptance source of truth; update this document with each substantial change. A merged scheduler does not by itself complete the CLI/output work. Target version numbers in the roadmap are plans until an actual release is validated and published.
