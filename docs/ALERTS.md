# Geofencing and altitude alerts

Alerts evaluate observations from the local background tracker. Add the aircraft to the same saved watchlist used by the daemon. Each rule applies to one registration or ICAO hex. Creating and reading alerts makes no provider requests.

```sh
sky watch add --registration G-VBEL
sky alert create "Airport area" --registration G-VBEL --lat 51.47 --lon -0.45 --radius-km 25
sky alert create "Cruise threshold" --registration G-VBEL --altitude-ft 30000
sky alert list
sky alert events --json
```

Start the tracker using the [daemon guide](DAEMON.md). The daemon can pick up rules while running. Use the same `--data-dir` on the watchlist, daemon, and alert commands when using a custom directory.

## What generates an event

- **Circle** uses latitude and longitude in decimal degrees and great-circle distance in kilometres. A point at the radius counts as inside. The events are `region_entered` and `region_exited`.
- **Altitude** uses numeric barometric altitude in feet. A reading at the threshold counts as above. The events are `altitude_at_or_above` and `altitude_below`. The provider's `ground` value supplies no numeric altitude.
- The first fresh reading establishes a baseline. A later fresh reading on the other side of the boundary generates an observed transition. Readings older than 60 seconds, missing data, ambiguous matches, and provider failures clear the baseline. A gap longer than `--max-gap` also clears it. The default is ten minutes.
- Duplicate or older readings cannot generate another event. Crossings describe what Sky observed between samples. Data gaps can hide crossings, and altitude changes do not establish takeoffs or landings.

## Read the local inbox

`sky alert events` returns events in ascending ID order. To poll the inbox, store the last processed ID and pass it back with `--after`. The default page is 100 events. Removing a rule with `sky alert remove ID` leaves its past events available.

Rules, transition baselines, and inbox events live in `alerts.db`, separately from the watchlist and observation history. The baseline update and event insertion commit together. A restart preserves the committed inbox, and reprocessing the same reading does not create an extra notification. The local inbox is the delivery channel for this release. Stop the daemon and other alert commands before copying the alerts database for backup.
