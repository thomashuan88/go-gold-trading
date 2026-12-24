# Gold Trading Daily Collector (Go + PostgreSQL + Docker)

A small Go service that implements the framework in [`skills.md`](skills.md):

1. **Collect** the gold-relevant market data (gold, USD index, oil, Treasury
   yields, real yields, breakevens, fed funds, gold ETF proxy) every day.
2. **Analyse** it with the three-layer framework (Switch / Drivers / Floor)
   and the three strategies from the skill file.
3. **Store** raw observations and derived daily analysis in PostgreSQL.
4. **Run** unattended inside a Docker container on a daily cron schedule.

## Daily schedule

Every day at **08:30 `Asia/Kuala_Lumpur`** (`30 8 * * *`), which is 00:30 UTC —
after the US market close and the daily FRED release. The container also runs
one collection immediately on start (`RUN_ON_START=true`); both the startup run
and the scheduled run are idempotent upserts.

The collector intentionally ignores observations dated "today" in UTC, because
Yahoo exposes the current futures session as an in-progress daily bar. Each run
therefore analyses the last completed session.

## Data sources

No API keys are needed.

| Series code | What | Provider | Layer in `skills.md` |
| --- | --- | --- | --- |
| `GOLD` | COMEX gold futures `GC=F` | Yahoo Finance chart API | price |
| `DXY` | US Dollar Index `DX-Y.NYB` | Yahoo Finance | Switch |
| `OIL` | WTI crude `CL=F` | Yahoo Finance | Switch (strategy 1/2) |
| `US10Y` | 10Y Treasury yield `^TNX` | Yahoo Finance | Switch (strategy 3) |
| `GLD` | SPDR Gold Shares ETF | Yahoo Finance | Drivers (ETF proxy) |
| `US2Y` | 2Y Treasury yield `DGS2` | FRED | Switch (Fed expectations) |
| `REAL_YIELD_10Y` | 10Y TIPS real yield `DFII10` | FRED | Switch (core gold driver) |
| `BREAKEVEN_10Y` | 10Y breakeven `T10YIE` | FRED | Switch (inflation) |
| `FED_FUNDS` | Effective fed funds `DFF` | FRED | Switch (policy) |

Each request is retried up to 4 times with backoff. Yahoo is tried on
`query2` and `query1`; FRED requests rotate user agents. Series metadata is
stored in `series_metadata`.

## How the analysis works

For every completed gold trading day with enough history (SMA200 warm-up) the
service computes:

- Gold: 1d/5d/20d returns, SMA20/50/200, RSI(14)
- DXY 20d change, oil 20d change and distance from its 20d high
- 10Y/2Y yields and 20d changes (bps), 10Y real yield and breakeven changes,
  fed funds 60d change, 10Y-2Y curve and its 20d change
- GLD 20d change

Signals:

- **Strategy 1 (early bottom)**: fed pivot (`2Y` down ≥10bp over 20d or fed
  funds cut ≥25bp over 60d), oil easing (≥5% off its 20d high), USD weakening
  (DXY down ≥0.5% over 20d). Entry-ready when at least 2 of 3 fire.
- **Strategy 2 (war / oil inflation shock)**: oil up ≥10% over 20d while the
  2Y yield is rising — flags "avoid chasing".
- **Strategy 3 (US debt stress)**: 10Y yield up ≥15bp over 20d and the 10Y-2Y
  curve steepening by ≥20bp — adds a bullish Switch point.
- **Crowding risk**: RSI14 ≥ 75 or gold up ≥12% over 20d — leveraged-long
  unwind risk, subtracts a Driver point.

Scores (stored with their component breakdown in `signals` JSONB):

- **Switch** = real-yield trend (±2) + Fed/2Y trend (±2) + USD trend (±2) +
  debt-stress bonus (+1)
- **Driver** = GLD momentum (±1) + gold trend stack (±1) + crowding penalty (-1)
- **Floor** = gold above SMA200 (+1) or below (-1) — a long-term support proxy

`composite = switch + driver + floor`, mapped to `strong_bullish` / `bullish` /
`neutral` / `bearish` / `strong_bearish`, plus an `action` suggestion and an
English `summary`.

### Data limitations (honest notes)

- The **Floor** layer (central-bank and Asian physical demand, WGC/IMF data) is
  not available from a free automated feed here, so gold vs SMA200 is used as a
  proxy.
- The **Driver** layer uses GLD price momentum as an ETF-flow proxy, not actual
  ETF tonne holdings or CFTC futures positioning.
- Fed stance is inferred from market yields and the effective fed funds rate,
  not from FOMC statements.
- This is a rule-based analytical aid, not investment advice.

## Database

The service uses the existing PostgreSQL server at port **5432** and the
database **`gold_trading`** (the database has been created already).

Tables created automatically on startup:

- `market_series (series_code, trade_date, value, source, ingested_at)` — raw
  daily points, PK `(series_code, trade_date)`.
- `daily_analysis` — one row per analysis date with all metrics, scores,
  stance, action, `signals` JSONB and `summary`.
- `series_metadata` — source/layer description for each series.
- `job_runs` — one row per collection run (status, points written, latest
  analysis date, error message).

## Setup and run (Docker)

The service runs in its own container and connects to the PostgreSQL server
already published on the host at `host.docker.internal:5432`.

```bash
# 1. (Already done) create the database if it does not exist
docker exec -i postgres psql -U postgres -c "CREATE DATABASE gold_trading;"

# 2. Configure credentials (the current .env already has the provided values)
cp .env.example .env   # edit DB_PASSWORD if needed

# 3. Build and start the container (scheduler + immediate first run)
docker compose up -d --build

# 4. Follow the logs (startup run, next scheduled run, errors)
docker compose logs -f --tail=100 goldbot
```

Run a single collection manually (without waiting for the schedule):

```bash
docker compose run --rm goldbot -once
```

Other operations:

```bash
docker compose ps
docker compose restart goldbot
docker compose down
docker compose up -d --build
```

Change the schedule or credentials in `.env` and run
`docker compose up -d` to recreate the container. `SCHEDULE` is a standard
5-field cron expression interpreted in `TIMEZONE`.

### Run locally without Docker (optional)

```bash
export DB_HOST=127.0.0.1 DB_PASSWORD=huan1122
go run ./cmd/goldbot -once      # single cycle
go run ./cmd/goldbot            # scheduler loop
```

## Verify the data

```bash
docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT analysis_date, round(gold_close::numeric,2) AS gold,
       gold_20d_pct, gold_rsi14 AS rsi,
       switch_score AS sw, driver_score AS dr, floor_score AS fl,
       composite_score AS comp, stance, action
FROM daily_analysis ORDER BY analysis_date DESC LIMIT 10;"

docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT id, started_at, finished_at, status, series_points, analysis_rows,
       latest_analysis_date, message
FROM job_runs ORDER BY id DESC LIMIT 5;"

docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT series_code, count(*), min(trade_date), max(trade_date)
FROM market_series GROUP BY 1 ORDER BY 1;"
```

## Configuration

| Env var | Default | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | — | Full DSN; overrides the `DB_*` variables |
| `DB_HOST` | `127.0.0.1` (compose: `host.docker.internal`) | PostgreSQL host |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `postgres` | PostgreSQL user |
| `DB_PASSWORD` | required | PostgreSQL password |
| `DB_NAME` | `gold_trading` | Database name |
| `DB_SSLMODE` | `disable` | libpq sslmode |
| `SCHEDULE` | `30 8 * * *` | Cron expression (in `TIMEZONE`) |
| `TIMEZONE` | `Asia/Kuala_Lumpur` | IANA zone for the cron schedule |
| `RUN_ON_START` | `true` | Run a collection cycle at container start |
