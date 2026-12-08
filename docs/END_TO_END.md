# End-to-end release acceptance

Run this workflow for the v1.4 release candidate. Record the candidate commit, Go version, platform, fixture revision, and each scenario's result. Keep the evidence with the release validation report.

```sh
go test ./cmd/sky -run '^TestTrackingToReplayEndToEnd$' -count=1 -v
go test ./internal/history -run '^$' -bench '^BenchmarkSummary10000Records$' -benchtime=3x
python3 scripts/validate_release.py --history-baseline-ref v0.5.0-rc.1 --report release-validation.json
```

The subprocess test checks backup and restore with the candidate. The separate release validator builds the prior source baseline and rehearses cross-version rollback.

## Fixture journey

Build a test entry point using the production Cobra commands and HTTP provider client with a loopback fixture endpoint. Use a fresh temporary data directory and synthetic aircraft. Keep fixture configuration out of production binaries. Exercise the feature through CLI processes, terminal input, and persisted outputs.

1. **Save and track.** Save a registration and hex target. Configure a finite daemon allowance and start recording. Feed known positions and altitudes with deterministic timestamps. Confirm dashboard attachment displays those observations and causes zero additional fixture requests.
2. **Interrupt and resume.** Return a rate limit with a retry deadline, stop or kill the tracker, and restart against the same directory. Verify it honors the deadline, retains the spent allowance, skips missed cycles, and idles at exhaustion.
3. **Generate and recover alerts.** Cross a circular region boundary and an altitude threshold, then return stale and ambiguous readings. Confirm only observed transitions enter the inbox. Reopen the daemon, replay a reading, and check that inbox IDs and event counts stay stable.
4. **Replay and analyze offline.** Disconnect the fixture provider. Replay the recorded target through pause, seek, and adjustable speed. Check timestamp order, provenance, missing positions, gaps, and known altitude values. Compare traffic, altitude, and operator summaries against fixture totals.
5. **Upgrade and roll back.** Back up watchlist and history independently, restore to a fresh directory with the prior supported binary, and compare records and snapshots. Keep daemon and alert databases separate and check that reopening the candidate preserves its allowance and inbox.

## Published binaries

Before publication, run the native smoke workflow on Linux amd64, Apple Silicon macOS, and Windows amd64. Verify each extracted binary supports its advertised CLI, SQLite recovery works, and archive metadata matches the tagged revision. Exercise supervised start, stop, and crash recovery in a macOS user session. After publication, verify all download checksums and confirm each binary reports the tagged version.

Optional live provider checks use an explicit finite budget and are recorded separately. The required fixture journey works offline.
