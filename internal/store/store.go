package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-gold-trading/internal/model"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) EnsureSchema(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS market_series (
			series_code TEXT NOT NULL,
			trade_date DATE NOT NULL,
			value DOUBLE PRECISION NOT NULL,
			source TEXT NOT NULL,
			ingested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			PRIMARY KEY (series_code, trade_date)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_market_series_trade_date ON market_series (trade_date)`,
		`CREATE TABLE IF NOT EXISTS series_metadata (
			series_code TEXT PRIMARY KEY,
			display_name TEXT NOT NULL,
			unit TEXT NOT NULL,
			layer TEXT NOT NULL,
			provider TEXT NOT NULL,
			provider_id TEXT NOT NULL,
			description TEXT NOT NULL,
			source_url TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS daily_analysis (
			analysis_date DATE PRIMARY KEY,
			gold_close DOUBLE PRECISION NOT NULL,
			gold_1d_pct DOUBLE PRECISION NOT NULL,
			gold_5d_pct DOUBLE PRECISION NOT NULL,
			gold_20d_pct DOUBLE PRECISION NOT NULL,
			gold_sma20 DOUBLE PRECISION NOT NULL,
			gold_sma50 DOUBLE PRECISION NOT NULL,
			gold_sma200 DOUBLE PRECISION NOT NULL,
			gold_rsi14 DOUBLE PRECISION NOT NULL,
			dxy_close DOUBLE PRECISION NOT NULL,
			dxy_20d_pct DOUBLE PRECISION NOT NULL,
			oil_close DOUBLE PRECISION NOT NULL,
			oil_20d_pct DOUBLE PRECISION NOT NULL,
			oil_off_20d_high_pct DOUBLE PRECISION NOT NULL,
			us10y DOUBLE PRECISION NOT NULL,
			us10y_20d_change_bps DOUBLE PRECISION NOT NULL,
			us2y DOUBLE PRECISION NOT NULL,
			us2y_20d_change_bps DOUBLE PRECISION NOT NULL,
			real_yield_10y DOUBLE PRECISION NOT NULL,
			real_yield_20d_change_bps DOUBLE PRECISION NOT NULL,
			breakeven_10y DOUBLE PRECISION NOT NULL,
			breakeven_20d_change_bps DOUBLE PRECISION NOT NULL,
			fed_funds DOUBLE PRECISION NOT NULL,
			fed_funds_60d_change DOUBLE PRECISION NOT NULL,
			curve_10y_2y DOUBLE PRECISION NOT NULL,
			curve_20d_change_bps DOUBLE PRECISION NOT NULL,
			gld_close DOUBLE PRECISION NOT NULL,
			gld_20d_pct DOUBLE PRECISION NOT NULL,
			switch_score INTEGER NOT NULL,
			driver_score INTEGER NOT NULL,
			floor_score INTEGER NOT NULL,
			composite_score INTEGER NOT NULL,
			stance TEXT NOT NULL,
			action TEXT NOT NULL,
			signals JSONB NOT NULL,
			summary TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`,
		`CREATE TABLE IF NOT EXISTS job_runs (
			id BIGSERIAL PRIMARY KEY,
			started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			finished_at TIMESTAMPTZ,
			status TEXT NOT NULL,
			message TEXT NOT NULL DEFAULT '',
			series_points INTEGER NOT NULL DEFAULT 0,
			analysis_rows INTEGER NOT NULL DEFAULT 0,
			latest_analysis_date DATE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_job_runs_started_at ON job_runs (started_at DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := s.pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("applying schema: %w", err)
		}
	}
	return nil
}

func (s *Store) SeedMetadata(ctx context.Context, specs []model.SeriesSpec) error {
	for _, spec := range specs {
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO series_metadata (series_code, display_name, unit, layer, provider, provider_id, description, source_url)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (series_code) DO UPDATE SET
				display_name = EXCLUDED.display_name,
				unit = EXCLUDED.unit,
				layer = EXCLUDED.layer,
				provider = EXCLUDED.provider,
				provider_id = EXCLUDED.provider_id,
				description = EXCLUDED.description,
				source_url = EXCLUDED.source_url`,
			spec.Code, spec.DisplayName, spec.Unit, spec.Layer, spec.Provider, spec.ProviderID, spec.Description, spec.URL); err != nil {
			return fmt.Errorf("seeding metadata for %s: %w", spec.Code, err)
		}
	}
	return nil
}

func chunk[T any](items []T, size int) [][]T {
	var out [][]T
	for start := 0; start < len(items); start += size {
		end := start + size
		if end > len(items) {
			end = len(items)
		}
		out = append(out, items[start:end])
	}
	return out
}

// UpsertSeries writes all fetched points for one series and returns the number
// of rows processed.
func (s *Store) UpsertSeries(ctx context.Context, res model.FetchResult) (int, error) {
	if len(res.Points) == 0 {
		return 0, nil
	}
	const insertSQL = `
		INSERT INTO market_series (series_code, trade_date, value, source)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (series_code, trade_date) DO UPDATE SET
			value = EXCLUDED.value,
			source = EXCLUDED.source,
			ingested_at = now()`
	for _, points := range chunk(res.Points, 500) {
		batch := &pgx.Batch{}
		for _, p := range points {
			batch.Queue(insertSQL, res.Spec.Code, p.Date, p.Value, res.Spec.Provider)
		}
		br := s.pool.SendBatch(ctx, batch)
		for range points {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return 0, fmt.Errorf("upserting %s: %w", res.Spec.Code, err)
			}
		}
		if err := br.Close(); err != nil {
			return 0, fmt.Errorf("closing batch for %s: %w", res.Spec.Code, err)
		}
	}
	return len(res.Points), nil
}

func (s *Store) LoadSeries(ctx context.Context, since time.Time) (map[string]*model.SeriesData, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT series_code, trade_date, value
		FROM market_series
		WHERE trade_date >= $1
		ORDER BY series_code, trade_date`, since)
	if err != nil {
		return nil, fmt.Errorf("loading series: %w", err)
	}
	defer rows.Close()

	out := make(map[string]*model.SeriesData)
	for rows.Next() {
		var (
			code string
			d    time.Time
			v    float64
		)
		if err := rows.Scan(&code, &d, &v); err != nil {
			return nil, fmt.Errorf("scanning series row: %w", err)
		}
		sd := out[code]
		if sd == nil {
			sd = &model.SeriesData{}
			out[code] = sd
		}
		sd.Dates = append(sd.Dates, d.UTC().Truncate(24*time.Hour))
		sd.Values = append(sd.Values, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating series rows: %w", err)
	}
	return out, nil
}

const analysisUpsertSQL = `
	INSERT INTO daily_analysis (
		analysis_date, gold_close, gold_1d_pct, gold_5d_pct, gold_20d_pct,
		gold_sma20, gold_sma50, gold_sma200, gold_rsi14,
		dxy_close, dxy_20d_pct,
		oil_close, oil_20d_pct, oil_off_20d_high_pct,
		us10y, us10y_20d_change_bps, us2y, us2y_20d_change_bps,
		real_yield_10y, real_yield_20d_change_bps,
		breakeven_10y, breakeven_20d_change_bps,
		fed_funds, fed_funds_60d_change,
		curve_10y_2y, curve_20d_change_bps,
		gld_close, gld_20d_pct,
		switch_score, driver_score, floor_score, composite_score,
		stance, action, signals, summary
	) VALUES (
		$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,
		$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36
	)
	ON CONFLICT (analysis_date) DO UPDATE SET
		gold_close = EXCLUDED.gold_close,
		gold_1d_pct = EXCLUDED.gold_1d_pct,
		gold_5d_pct = EXCLUDED.gold_5d_pct,
		gold_20d_pct = EXCLUDED.gold_20d_pct,
		gold_sma20 = EXCLUDED.gold_sma20,
		gold_sma50 = EXCLUDED.gold_sma50,
		gold_sma200 = EXCLUDED.gold_sma200,
		gold_rsi14 = EXCLUDED.gold_rsi14,
		dxy_close = EXCLUDED.dxy_close,
		dxy_20d_pct = EXCLUDED.dxy_20d_pct,
		oil_close = EXCLUDED.oil_close,
		oil_20d_pct = EXCLUDED.oil_20d_pct,
		oil_off_20d_high_pct = EXCLUDED.oil_off_20d_high_pct,
		us10y = EXCLUDED.us10y,
		us10y_20d_change_bps = EXCLUDED.us10y_20d_change_bps,
		us2y = EXCLUDED.us2y,
		us2y_20d_change_bps = EXCLUDED.us2y_20d_change_bps,
		real_yield_10y = EXCLUDED.real_yield_10y,
		real_yield_20d_change_bps = EXCLUDED.real_yield_20d_change_bps,
		breakeven_10y = EXCLUDED.breakeven_10y,
		breakeven_20d_change_bps = EXCLUDED.breakeven_20d_change_bps,
		fed_funds = EXCLUDED.fed_funds,
		fed_funds_60d_change = EXCLUDED.fed_funds_60d_change,
		curve_10y_2y = EXCLUDED.curve_10y_2y,
		curve_20d_change_bps = EXCLUDED.curve_20d_change_bps,
		gld_close = EXCLUDED.gld_close,
		gld_20d_pct = EXCLUDED.gld_20d_pct,
		switch_score = EXCLUDED.switch_score,
		driver_score = EXCLUDED.driver_score,
		floor_score = EXCLUDED.floor_score,
		composite_score = EXCLUDED.composite_score,
		stance = EXCLUDED.stance,
		action = EXCLUDED.action,
		signals = EXCLUDED.signals,
		summary = EXCLUDED.summary,
		updated_at = now()`

func (s *Store) UpsertAnalyses(ctx context.Context, analyses []model.Analysis) (int, error) {
	if len(analyses) == 0 {
		return 0, nil
	}
	for _, batchItems := range chunk(analyses, 250) {
		batch := &pgx.Batch{}
		for _, a := range batchItems {
			signals, err := json.Marshal(a.Signals)
			if err != nil {
				return 0, fmt.Errorf("marshalling signals for %s: %w", a.AnalysisDate.Format("2006-01-02"), err)
			}
			batch.Queue(analysisUpsertSQL,
				a.AnalysisDate, a.GoldClose, a.Gold1dPct, a.Gold5dPct, a.Gold20dPct,
				a.GoldSma20, a.GoldSma50, a.GoldSma200, a.GoldRsi14,
				a.DxyClose, a.Dxy20dPct,
				a.OilClose, a.Oil20dPct, a.OilOff20dHighPct,
				a.Us10y, a.Us10y20dChangeBps, a.Us2y, a.Us2y20dChangeBps,
				a.RealYield10y, a.RealYield20dChgBps,
				a.Breakeven10y, a.Breakeven20dChgBps,
				a.FedFunds, a.FedFunds60dChange,
				a.Curve10y2y, a.Curve20dChangeBps,
				a.GldClose, a.Gld20dPct,
				a.SwitchScore, a.DriverScore, a.FloorScore, a.CompositeScore,
				a.Stance, a.Action, string(signals), a.Summary,
			)
		}
		br := s.pool.SendBatch(ctx, batch)
		for range batchItems {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return 0, fmt.Errorf("upserting analysis: %w", err)
			}
		}
		if err := br.Close(); err != nil {
			return 0, fmt.Errorf("closing analysis batch: %w", err)
		}
	}
	return len(analyses), nil
}

func (s *Store) StartRun(ctx context.Context) (int64, error) {
	var id int64
	if err := s.pool.QueryRow(ctx,
		`INSERT INTO job_runs (status) VALUES ('running') RETURNING id`).Scan(&id); err != nil {
		return 0, fmt.Errorf("recording job start: %w", err)
	}
	return id, nil
}

type RunResult struct {
	Status             string
	Message            string
	SeriesPoints       int
	AnalysisRows       int
	LatestAnalysisDate *time.Time
}

func (s *Store) FinishRun(ctx context.Context, id int64, r RunResult) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE job_runs
		SET finished_at = now(), status = $2, message = $3,
		    series_points = $4, analysis_rows = $5, latest_analysis_date = $6
		WHERE id = $1`, id, r.Status, r.Message, r.SeriesPoints, r.AnalysisRows, r.LatestAnalysisDate)
	if err != nil {
		return fmt.Errorf("recording job finish: %w", err)
	}
	return nil
}
