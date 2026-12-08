# ADR 0005 — Local background tracking

Date 2026-12-08
Status proposed

## Context

The dashboard and `watch run` share a foreground scheduler. Request accounting and cooldowns live in the process, and targets are loaded at startup. Background tracking needs to survive process restarts and expose status without making an additional provider request.

## Decision

Keep the daemon in the Sky Go binary. Run the tracker in the foreground under an operating system supervisor and expose `sky daemon start`, `status`, and `stop` through platform adapters. Start with one supervised platform and validate the lifecycle before expanding support. The dashboard can read local daemon status and observations without acquiring a second poller.

Store daemon configuration and runtime state in a separate SQLite database in the Sky data directory. Keep the watchlist and history schemas at version 1. Give each data directory one active daemon through a process-lifetime lock released by the OS when the process exits. Acquire the lock before starting any scheduling or provider work.

- Persist the configured interval, next eligible poll, remaining allowance, and any provider retry deadline. On restart, honor the later of the next poll and the retry deadline. Skip missed cycles rather than replaying them in a burst.
- Reserve one request transactionally before calling the provider. Count failed requests and ambiguous crash outcomes against the allowance. A restart cannot refund a reservation or refill the budget. When exhausted, stay idle until the operator explicitly configures a new allowance.
- Use one request allowance across daemon targets and cycles. Existing standalone commands retain their documented per-run semantics. The daemon cannot account for other processes, data directories, or clients sharing the same provider quota.
- Read saved targets once per cycle so edits take effect at the next cycle. Publish the latest observation and budget state locally. Keep long-term history opt-in and reuse the existing history writer. The dashboard displays the age of the latest observation and whether the daemon is reachable.
- Read provider credentials from the supervised process environment. Keep credentials out of the daemon database, status, and logs.

## Implementation order

1. Add the daemon state store and transactional reservation. Test concurrent reservations, crash recovery, preserved cooldowns, and exhaustion with a fake clock and temporary SQLite database.
2. Run the existing tracker against persisted state and an exclusive daemon lock. Test restart during a lookup, target edits, clean shutdown, and budget exhaustion against a fixture provider.
3. Add supervision and CLI lifecycle on the first supported platform. Test duplicate starts, stop and restart, status after a crash, and operation after terminal closure.
4. Let the dashboard attach to the tracker and test that attaching makes zero provider calls. Add other platform supervisors after native lifecycle and packaging checks.

## Consequences

A crash between reservation and request completion can spend an allowance without producing an observation. This keeps the request limit conservative. The daemon is a local process and can run with the existing provider and budget. Event rules and notifications remain v1.3 work.
