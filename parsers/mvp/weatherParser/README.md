# weatherparser

Pulls St. Louis weather from the National Weather Service API (api.weather.gov),
normalizes it, and stores it in MongoDB.

**MVP scope:** NWS API only, St. Louis only.

| Data | NWS endpoint | Mongo collection | Default cadence |
|---|---|---|---|
| Station metadata | `/stations/{id}` | `stations` | on startup |
| Surface observations (METAR) | `/stations/{id}/observations` | `observations` | 10 min |
| 12-hour + hourly forecast | `/gridpoints/LSX/{x},{y}/forecast[/hourly]` | `forecasts` | 1 h |
| Active alerts | `/alerts/active?point=…` | `alerts` | 5 min |

Default stations: **KSTL** (Lambert), **KSUS** (Spirit of St. Louis, Chesterfield),
**KCPS** (St. Louis Downtown, Cahokia). The forecast grid is resolved at startup from
the configured point (downtown St. Louis → LSX office).

## Run

```bash
go mod tidy                                    # fetch deps, write go.sum
docker compose up -d mongo                     # or point MONGO_URI at your own
export NWS_USER_AGENT="weatherparser (you@example.com)"   # required by NWS
go run ./cmd/weatherparser -once               # one pass, then exit
go run ./cmd/weatherparser                     # run continuously
```

Or everything in Docker: `NWS_USER_AGENT="…" docker compose up -d --build`.

## Configuration (env)

| Var | Default |
|---|---|
| `NWS_USER_AGENT` | **required**: app name + contact |
| `MONGO_URI` / `MONGO_DB` | `mongodb://localhost:27017` / `weather` |
| `WP_LAT` / `WP_LON` | `38.6270` / `-90.1994` |
| `WP_STATIONS` | `KSTL,KSUS,KCPS` |
| `WP_OBS_INTERVAL` / `WP_FORECAST_INTERVAL` / `WP_ALERT_INTERVAL` | `10m` / `1h` / `5m` |
| `WP_OBS_BACKFILL` | `168h` (NWS only keeps ~7 days of observations) |
| `WP_HTTP_TIMEOUT` | `30s` |
| `NWS_BASE_URL` | `https://api.weather.gov` |

`-debug` logs every field the parser dropped and why.

## Stored document shape

Everything is converted to canonical **metric** units at parse time (°C, km/h, Pa, m, mm,
degrees, %). Do Fahrenheit/mph conversion in the API/UI layer. Field names carry
the unit (`temperatureC`, `windSpeedKph`, `pressurePa`) so nobody has to guess.

- **observations**: `_id = "KSTL|2026-11-28T09:51:00Z"`. Null sensor values are omitted.
  Values NWS QC rejected (`X`) are dropped, and fields it flagged questionable (`Q`) are listed in
  `qcQuestioned`. The raw METAR is kept in `rawMetar`.
- **forecasts**: `_id = "LSX/90,74|hourly|<startTime UTC>"`. Each run overwrites the
  same period, so past periods keep the *last* forecast issued for them. That's handy
  later for forecast-vs-observed verification. `windSpeed` text like `"10 to 15 mph"` is
  parsed into `windSpeedMinKph` / `windSpeedMaxKph`.
- **alerts**: `_id` = CAP id. The store keeps `firstSeenAt` / `lastSeenAt`, and flips
  `active:false` + `inactiveSince` when an alert drops out of the active feed.
- **stations**: `_id` = ICAO id, GeoJSON `location` with a 2dsphere index.

All writes are idempotent upserts, so overlapping fetch windows and restarts are safe.
Each observation sync re-reads the last hour, because NWS sometimes corrects recent obs.

## Example queries

```js
// last 24h at Lambert
db.observations.find({ stationId: "KSTL", observedAt: { $gte: new Date(Date.now() - 864e5) } })
               .sort({ observedAt: -1 })

// next 12 hourly forecast periods
db.forecasts.find({ kind: "hourly", startTime: { $gte: new Date() } }).sort({ startTime: 1 }).limit(12)

// active alerts
db.alerts.find({ active: true }).sort({ sent: -1 })

// nearest station to a point
db.stations.find({ location: { $near: { $geometry: { type: "Point", coordinates: [-90.5871, 38.5925] } } } })
```

## Layout

```
cmd/weatherparser     entrypoint (flags, signals, wiring)
internal/config       env config
internal/nws          HTTP client (User-Agent, retries w/ backoff on 429/5xx) + raw API types
internal/parse        raw GeoJSON → normalized model docs
internal/units        WMO unit code conversion
internal/model        Mongo document types
internal/store        MongoDB indexes + bulk upserts
internal/ingest       sync jobs + scheduler
testdata/             NWS response fixtures
```

## Tests

```bash
go test ./...                                              # unit + end-to-end vs fake NWS server
WP_TEST_MONGO_URI=mongodb://localhost:27017 go test ./internal/store/   # Mongo integration
```

## Next steps

- Add a Gin read API (`/observations/latest`, `/forecast/hourly`, `/alerts`) for a React front end.
- Optional: the `/gridpoints/LSX/x,y` raw grid data (dozens of extra variables: sky cover, QPF, snowfall).
