# State browser and dated searches

Run `sky explore` to browse all 36 Nigerian states and Abuja (FCT). Click a row, or use the arrow keys and Enter. Each live state selection performs one bounded provider lookup and filters aircraft positions to the selected boundary. Select an aircraft to view its most recent local readings from the past seven days. Live aircraft details show up to 25 readings. Dated details show the saved track for the day, with the source on each row.

Use `sky explore --date 2026-12-08` to switch to a saved local day. Aircraft details in that mode use the same day. For a noninteractive query, use `sky nearby Abuja 2026-12-08` or `sky nearby Abuja --date 2026-12-08 --json`. Both commands use the state boundary for dated searches. Date bounds are midnight to midnight in Africa/Lagos time. The existing undated `sky nearby Abuja` command uses its default 100 km airport-area search.

Dated results keep the latest in-boundary observation per aircraft identifier and callsign from the local archive. An aircraft can appear under multiple callsigns. Circling or passing overhead can appear in results. Airport arrival and departure times require separate data.

On a first install, use the archive import below for past observations or [watch recording](HISTORY.md) to collect new ones.

Boundaries use simplified GRID3 geometry distributed by geoBoundaries. Credits and the pinned source are in [third-party notices](../THIRD_PARTY_NOTICES.md).

## Import historical tracks

Download all the tar parts for a UTC date from the [adsb.lol archive](https://www.adsb.lol/docs/open-data/historical). Concatenate the parts in suffix order and pass the stream to Sky:

```sh
cat v2026.12.09-planes-readsb-prod-0.tar.a? |
  sky import-archive --date 2026-12-09 --state Abuja,Lagos
sky explore --date 2026-12-09
```

Repeat the import with the preceding UTC archive to cover the first hour of a Nigeria-local date. The archive publishes daily. Each part may be gigabytes. Use `--data-dir` on both commands to keep imported data in a separate history database.

Sky saves positions from the requested date for aircraft observed inside any selected state, including their points outside the state during that date. Select an aircraft to scroll its saved coordinates, timestamps, altitude and source. Downloaded data is licensed under ODbL 1.0. Coverage depends on receiver observations. An interrupted import retains completed traces and can be rerun without duplicating points. The usual live history retention applies when recording into the same database.
