# Gold Trading Daily Collector v2 (Go + PostgreSQL + Docker)

This service implements the v2 framework in [`skills-v2.md`](skills-v2.md).
It replaces the previous v1 collector and database:

- downloads the v2 P0/P1 market series;
- computes v2 regime flags and strategies S1/S2/S3;
- writes raw points and derived daily analysis to PostgreSQL;
- runs unattended every day in Docker;
- serves a Chinese web dashboard with charts on **port 8011**.

## Schedule

Every day at **08:30 Asia/Kuala_Lumpur** (`30 8 * * *`), which is 00:30 UTC,
after the US close. The container also runs one cycle at startup
(`RUN_ON_START=true`). All writes are upserts; the analysis is rebuilt from the
loaded history on every run.

The current-date UTC bar is excluded (Yahoo exposes an in-progress futures
session), and daily FRED observations dated today are excluded. Each run
therefore uses the last completed sessions.

## Data sources

### P0 (required)

| Series | Source | Use |
| --- | --- | --- |
| `GOLD` (`GC=F` close) | Yahoo Finance | Price, returns, RSI, SMA, ratios |
| `DGS2` | FRED | Fed policy expectations / 20d change |
| `DGS10` | FRED | Long end / 10Y-2Y curve |
| `DFII10` | FRED | 10Y real yield (opportunity cost) |
| `T10YIE` | FRED | 10Y breakeven inflation |
| `DFF` | FRED | Effective fed funds; 60-day change |
| `DTWEXBGS` | FRED | Broad US dollar (DXY is not used in v2 signals) |
| `WTI` (`DCOILWTICO`) | FRED | Oil shock / `OIL_EASING` |
| `VIXCLS` | FRED | Risk-off / stress |
| `BAMLH0A0HYM2` | FRED | High-yield OAS / credit stress |
| `THREEFYTP10` | FRED | ACM 10Y term premium |

### P1 / optional context

| Series | Source | Use |
| --- | --- | --- |
| `GOLD_HIGH`, `GOLD_LOW` | Yahoo Finance (`GC=F` OHLC) | Auxiliary for ATR14; falls back to close-to-close range |
| `GLD` | Yahoo Finance | ETF-flow **price proxy** (not WGC holdings) |
| `SILVER` (`SI=F`) | Yahoo Finance | Gold/silver ratio |
| `SPX` (`^GSPC`) | Yahoo Finance | Gold/S&P 500 ratio |
| `M2SL` | FRED | Monthly gold/M2 valuation context |
| `COT_NET`, `COT_OI` | CFTC disaggregated futures-only COT | Managed-money net long and open interest |

COT report dates are converted to effective dates using report date + 3 days
(normally Friday) so backtests do not use the report before publication.

Not wired in (manual/P1 overlays): WGC global ETF tonnes/flows, WGC/IMF
central-bank statistics, Shanghai Gold Exchange premium, TIC/fiscal data,
AISC/mine supply, event calendar/GPR. `GLD` is a proxy for ETF flow, and
`STRUCTURAL_BID`/`OFFICIAL_SALE`/sanctions flags are manual overrides.

## v2 analysis

The implementation follows `skills-v2.md`:

- **Regime flags**: `POLICY_EASING`, `POLICY_TIGHTENING`, `REAL_YIELD_DOWN`,
  `USD_WEAK`, `OIL_EASING_QUALITY`, `RISK_OFF_STRESS`, `RISK_OFF_FLIGHT`,
  `ENERGY_EVENT_SHOCK`, `INFLATION_SHOCK`, `FISCAL_STRESS`, `STRESS_EASING`,
  `CROWDING_EXTREME`, `GOLD_TREND_1/2`, `POLICY_RESPONSE`, `NO_POLICY_RESPONSE`,
  plus the manual flags described below.
- **Strategy S1-A**: `FED_PIVOT` + `REAL_YIELD_DOWN` + `GOLD_TREND_1`, at least
  2 of FED/OIL/USD, 2-day confirmation, veto checks. `S1-B` is disabled as in
  the v2 document.
- **Strategy S2**: branches A (energy/inflation shock), B (risk-off flight;
  only under `RISK_OFF_STRESS` and without branch A), C (sanctions /
  de-dollarization overlay), D (official sale), E (none).
- **Strategy S3**: phase 1 (stress without policy response, no new longs) and
  phase 2 (policy response + stress easing + real-yield/price confirmation).
- **Action decision tree**: data/risk checks, energy shock, official sale,
  risk-off/fiscal stress, event blackout, crowding, tightening, easing.
- **Position plan**: when an action is a long entry, `plan` contains the ATR
  stop, risk percentages and time stop from the v2 initial parameters.

### Action codes

| Code | Meaning |
| --- | --- |
| `WAIT` | No valid setup / neutral / stale data |
| `NO_NEW` | No new entries (crowding/event blackout) |
| `REDUCE` | Risk reduction (drawdown limit) |
| `S1_LONG` | Strategy 1 entry signal |
| `S2_A_REDUCE` | Energy inflation shock; no new longs, reduce |
| `S2_B_LONG` | Strategy 2 branch B entry signal |
| `S2_D_REDUCE` | Official gold sale; no new longs, reduce |
| `S3_PHASE1_REDUCE` | Fiscal/risk-off stress phase 1; reduce |
| `S3_PHASE2_LONG` | Strategy 3 phase 2 entry signal |
| `S3_PHASE2_WAIT` | Phase 2 state but entry gates not confirmed |

`S2_C` is an overlay branch and does not produce a tactical entry by itself;
it is recorded in `strategies.s2.branches`. The primary `s2_branch` uses
risk-first ordering A > D > B > C > E.

### Data status

`data_status` is `ok` or `stale`. A P0 daily series whose last observation is
more than 3 business days before the analysis date makes the whole analysis
`stale`; action becomes `WAIT`. P1 failures do not block analysis. The job is
recorded as `degraded` when any fetch error occurred or the latest analysis
is stale.

History: the service downloads five years of daily series (COT: up to 400
weekly records). Analysis begins when every P0 series has 61 observations;
`BAMLH0A0HYM2` currently starts in late 2023, so the generated history starts
in March 2024.

## Manual flags

Some v2 flags are inherently manual (portfolio drawdown, events, official
sales, central-bank data, QE announcements). They live in `manual_flags` and
are read for each analysis date. Manual flags are **additive** (a true row
sets/forces the flag to true); a false row has no effect. Insert them with
SQL, for example:

```sql
INSERT INTO manual_flags (analysis_date, flag, value, note)
VALUES ('2026-12-23', 'DRAWDOWN_LIMIT', true, 'monthly drawdown limit reached')
ON CONFLICT (analysis_date, flag) DO UPDATE
SET value = EXCLUDED.value, note = EXCLUDED.note, updated_at = now();
```

Supported manual flags:

- `DRAWDOWN_LIMIT` — risk limits hit (service is an analysis engine, not a
  portfolio tracker);
- `EVENT_BLACKOUT` — event window (e.g. war/sanctions or scheduled macro event);
- `POLICY_RESPONSE` — manual QE / YCC / balance-sheet expansion; computed
  `POLICY_EASING` also sets it;
- `OFFICIAL_SALE` — IMF/WGC data confirms official gold sales;
- `STRUCTURAL_BID` — central-bank structural buying confirmed;
- `SANCTIONS_EVENT` — sanctions / reserve-freeze event; combined with
  `STRUCTURAL_BID` it sets `SANCTIONS_DE_DOLLARIZATION`;
- `SANCTIONS_DE_DOLLARIZATION` — direct override;
- `ENERGY_EVENT_SHOCK` — force the event flag (manual event detection);
- `RISK_OFF_FLIGHT` — force the flight-to-quality flag;
- `FIRST_HIKE_CONTEXT` — research branch marker; S1-B is disabled.

After inserting/removing flags, run one cycle (`-once` or wait for the daily
run); all analysis dates are rebuilt, so historical dates pick up their flags.

## Database

The service uses the existing PostgreSQL on host port **5432**, database
**`gold_trading`** (recreated for v2). Tables are created on startup:

- `market_series (series_code, trade_date, value, source, ingested_at)` — raw
  observations, primary key `(series_code, trade_date)`.
- `series_metadata` — v2 series definitions, priorities (P0/P1) and sources.
- `daily_analysis` — one row per analysis date: `data_status`,
  `primary_regime`, `action`, S1 fields, S2 branch, S3 phase, `regime_flags`,
  `signals`, `strategies`, `vetoes`, `metrics`, `manual_flags`, `plan`,
  `summary`.
- `manual_flags` — operator-provided flags by date.
- `job_runs` — one row per collection run; status `success`, `degraded` or
  `failed`, point/analysis counts, latest date and fetch warnings.

## Run with Docker

```bash
# 1. The gold_trading database was recreated already. To recreate it manually:
docker exec -i postgres psql -U postgres -c "CREATE DATABASE gold_trading;"

# 2. .env already has the provided credentials; edit DB_PASSWORD/WEB_PORT if needed.
#    On a fresh checkout, copy .env.example to .env first.

# 3. Build and start (scheduler + immediate first run)
docker compose up -d --build

# 4. Open the dashboard
open http://localhost:8011/          # or http://<host>:8011/

# 5. Watch logs
docker compose logs -f --tail=100 goldbot dashboard
```

Manual single run:

```bash
docker compose run --rm goldbot -once
```

Operations:

```bash
docker compose ps
docker compose restart goldbot
docker compose restart dashboard
docker compose down
docker compose up -d --build
```

Change `SCHEDULE`, `TIMEZONE`, `WEB_PORT` or credentials in `.env` and run
`docker compose up -d` to recreate the containers.

## Web dashboard

The dashboard is a read-only Go web app served by the `dashboard` container
(same image as the collector) at `http://localhost:8011/`.

- All labels and chart legends are in Traditional Chinese.
- The page shows the latest analysis date, primary regime, action, data status,
  eight KPI cards, and four server-rendered SVG charts:
  gold price + SMA20/SMA50, real yield + 2Y/10Y yields, S1/S3 scores, and
  USD/WTI 20-day momentum.
- Strategy cards show S1/S2/S3 status, confirmation, and active conditions;
  active flags, vetoes, the current trade plan, a recent-analysis table and
  database statistics are included.
- Chart windows: `/?days=90`, `/?days=180`, `/?days=365` or `/?days=730`
  (the `days` parameter is calendar days; the table shows the latest 20
  trading days). Default is 180.
- No external CDN, fonts, or JavaScript is required; CSS and templates are
  embedded in the binary.
- Health check: `/healthz`. The dashboard reads `daily_analysis` from the
  `gold_trading` database; it does not run the collector or write data.

Manual restart/logs:

```bash
docker compose logs -f --tail=100 dashboard
docker compose restart dashboard
```

## Run locally (optional)

```bash
export DB_HOST=127.0.0.1 DB_PASSWORD=huan1122
go run ./cmd/goldbot -once      # one cycle
go run ./cmd/goldbot            # scheduler loop
go run ./cmd/dashboard          # dashboard on :8011
```

## Verify

```bash
docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT analysis_date, data_status, primary_regime, action,
       s1_eligible, s1_score, s2_branch, s3_phase
FROM daily_analysis ORDER BY analysis_date DESC LIMIT 10;"

docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT analysis_date, vetoes, metrics->>'gold_close' AS gold,
       metrics->>'gold_rsi14' AS rsi
FROM daily_analysis ORDER BY analysis_date DESC LIMIT 5;"

docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT id, started_at, finished_at, status, series_points,
       analysis_rows, latest_analysis_date, message
FROM job_runs ORDER BY id DESC LIMIT 5;"

docker exec -i postgres psql -U postgres -d gold_trading -P pager=off -c "
SELECT series_code, count(*), min(trade_date), max(trade_date)
FROM market_series GROUP BY 1 ORDER BY 1;"
```

## Configuration

| Env var | Default (compose) | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | — | Full DSN; overrides `DB_*` |
| `DB_HOST` | `host.docker.internal` | PostgreSQL host |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `postgres` | PostgreSQL user |
| `DB_PASSWORD` | required | PostgreSQL password |
| `DB_NAME` | `gold_trading` | Database name |
| `DB_SSLMODE` | `disable` | libpq sslmode |
| `SCHEDULE` | `30 8 * * *` | Cron expression in `TIMEZONE` |
| `TIMEZONE` | `Asia/Kuala_Lumpur` | IANA zone for the scheduler |
| `RUN_ON_START` | `true` | Run a cycle when the container starts |
| `WEB_PORT` | `8011` | Dashboard listen/container port |

## Limitations / notes

- v2 thresholds and parameters are initial values and have **not** been
  backtested or calibrated here. This service reproduces the rules, not bad
  news or investment advice.
- It computes signals and plans; it does not execute orders or track a live
  portfolio. `DRAWDOWN_LIMIT` and event detection are manual by design.
- `GLD` price is used as an ETF-flow proxy; WGC holdings/flows and central
  bank/SGE/TIC data are not wired in. Those v2 P1 overlays are manual or
  unavailable.
- Gold uses COMEX `GC=F`; high/low are stored as `GOLD_HIGH`/`GOLD_LOW` for
  ATR. If they are unavailable, ATR falls back to close-to-close range and
  `atr_proxy` is true.
- `BAMLH0A0HYM2` history from FRED is shorter than the other P0 series, which
  limits how far the analysis can be generated.
- `COT` uses the CFTC disaggregated futures-only report; the effective date is
  report date + 3 days. Confirm this convention in your own backtests.
- The service currently uses `skills-v2.md`; `skills.md` and
  `skills-improvement-report.md` are preserved as source history.
- The dashboard is an analysis viewer only: it does not execute trades or
  recompute signals on request. It displays the latest rows written by the
  daily collector.
