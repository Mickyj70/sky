# Background tracking

The daemon tracks saved aircraft in one Sky data directory. It reloads the watchlist at the start of each cycle. One process owns daemon polling for that directory. A standalone `watch run` or live dashboard uses its own request budget, so use `dashboard --attach` when following the daemon.

## Start and inspect

```sh
sky watch add --registration G-VBEL
sky daemon configure --interval 5m --max-requests 100
sky daemon start --record
sky daemon status --json
sky dashboard --attach
sky daemon stop
```

Supervised start and stop use the macOS user launch agent. Start from a stable path to the Sky binary. The agent keeps running after the terminal closes and restarts after process failure while the user session is active. Start it again after logging out or rebooting. On Linux and Windows, use `sky daemon run` in the foreground or under your own supervisor. Stop a foreground run with Ctrl+C or the supervisor's stop action.

Set the same `--data-dir` for the watchlist, daemon and dashboard if using a custom directory. Configure any required provider credentials in the runner's environment. The macOS agent receives its supervisor environment, which may differ from the terminal environment.

## Budgets and data

Each lookup reserves one request before dispatch. A crash may spend a reservation even when the lookup did not finish. Restarting preserves the allowance, next poll, and cooldown. At zero remaining requests, the daemon stays idle. To refill it, stop the tracker, run `sky daemon configure` with a new allowance, and start it again. A new allowance preserves pending poll and cooldown deadlines.

The daemon database stores the schedule and one latest observation per tracked target. The attached dashboard reads from local storage without issuing provider requests. Watchlist and history stay in their own databases. The `--record` flag opts into observation history with the existing 30-day default retention. Use the [recovery guide](RECOVERY.md) for backup and restore.

## Release acceptance

- Run the Go 1.24 suite, race tests, and native packaging checks.
- Verify budget exhaustion, cooldown recovery, and cancellation with fake clocks and a fixture provider.
- On macOS, start with a temporary empty watchlist, verify status and duplicate-start rejection, and stop. Repeat the cycle and confirm the remaining allowance.
- With the same isolated setup, terminate the test tracker and confirm launchd starts a new process with the same allowance. Stop the test agent afterward.
- Verify attached dashboards leave the request budget unchanged and historical recording remains opt-in.
