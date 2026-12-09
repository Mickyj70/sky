# ADR 0006 — Provider routing and observation provenance

Date 2026-12-08

Keep the CLI and tracker on the existing provider Source interface. An adapter declares its supported query kinds, source name, and data terms. A router selects one compatible adapter per lookup. Transient failures can change the next selection. It never retries or fans out inside a single lookup, because the watch scheduler and daemon reserve a request before dispatch and must continue to bound physical provider traffic.

Provider health and attempt counts belong to the router instance. The router preserves each provider's retry deadline and exposes an aggregate retry hint when compatible adapters are cooling down. A lookup refused locally during a cooldown makes zero upstream requests. The caller may conservatively spend its already reserved unit. The daemon continues to enforce its persistent allowance and cooldown across restarts. The bundled single-provider path preserves the provider's typed errors and deadlines.

Reconciliation operates on results already obtained. It groups evidence by a valid ICAO hex, keeps unknown identities unresolved, and chooses a preferred record deterministically by effective snapshot time, timestamp availability, retrieval time, source, and a final payload tie-break. Conflicting registrations and positions from the same effective snapshot time remain visible alongside their provenance. The system preserves the original measured values.

Keep adsb.lol as the only bundled live adapter. Routing and reconciliation against multiple sources are exercised using synthetic fixtures. Adding a live adapter requires verified entitlement, cost, coverage, and permission for the intended storage and distribution. See the [provider guide](../PROVIDERS.md).
