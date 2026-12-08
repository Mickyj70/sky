# Observation providers

Run `sky providers --json` to inspect the bundled capabilities and data terms offline. The production CLI currently bundles adsb.lol for registration, ICAO hex, callsign, and nearby lookups. Airline-area queries filter the resulting observations by callsign prefix.

The Go provider router sends at most one upstream request per lookup. Future compatible adapters can take over on a later bounded attempt after a transient failure. Provider health is in memory. The daemon's request allowance and persisted cooldown remain the process-restart boundary. See the [routing decision](decisions/0006-provider-routing.md) for the rationale.

## Candidate review

Desk review on 2026-12-08. The provider budget remains $0/month. Coverage comparisons still require approved sample access.

| Candidate | Published capability and terms | Decision |
| --- | --- | --- |
| adsb.lol | Live observations under ODbL 1.0. The documentation lists free access and published request limits. [Open data API](https://www.adsb.lol/docs/open-data/api) | Retain the current adapter. |
| OpenSky Network | The current terms require written permission for operational REST API use. No approved operational license or coverage sample is on record. [Terms of use](https://opensky-network.org/about/terms-of-use) | Keep live integration deferred. |
| Airplanes.live | The documented live API covers registrations, hex identifiers, callsigns, and positions within a radius. The listed Explorer tier is $25/month and excludes commercial use. Data retention and redistribution rights for Sky's use remain unverified. [API documentation](https://airplanes.live/api-docs/) · [API plans](https://airplanes.live/api-plans/) | Keep live integration deferred under the budget. |

Dated commercial flight status has separate coverage, retention, and licensing questions. See the [flight-status evaluation](PROVIDER_EVALUATION.md).
