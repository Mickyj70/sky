# State browser and dated searches

Run `sky explore` to browse all 36 Nigerian states and Abuja (FCT). Click a row, or use the arrow keys and Enter. Each live state selection performs one bounded provider lookup and filters aircraft positions to the selected boundary. Select an aircraft to view its most recent local readings from the past seven days. The browser displays up to 25 readings and keeps the source with each reading.

Use `sky explore --date 2026-12-08` to switch to a saved local day. Aircraft details in that mode use the same day. For a noninteractive query, use `sky nearby Abuja 2026-12-08` or `sky nearby Abuja --date 2026-12-08 --json`. Both commands use the state boundary for dated searches. Date bounds are midnight to midnight in Africa/Lagos time. The existing undated `sky nearby Abuja` command uses its default 100 km airport-area search.

Dated results keep the latest in-boundary observation per aircraft identifier and callsign from the local archive. An aircraft can appear under multiple callsigns. Circling or passing overhead can appear in results. Airport arrival and departure times require separate data.

On a first install, the local archive has no prior captures. To search an earlier date, consult the [adsb.lol historical archive](https://www.adsb.lol/docs/open-data/historical). Sky currently reads its own stored observations for dated searches. Use [watch recording](HISTORY.md) to collect observations going forward.

Boundaries use simplified GRID3 geometry distributed by geoBoundaries. Credits and the pinned source are in [third-party notices](../THIRD_PARTY_NOTICES.md).
