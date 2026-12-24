package store

import (
	"context"
	"encoding/json"
	"errors"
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
			field_name TEXT NOT NULL,
			priority TEXT NOT NULL,
			description TEXT NOT NULL,
			source_url TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS manual_flags (
			analysis_date DATE NOT NULL,
			flag TEXT NOT NULL,
			value BOOLEAN NOT NULL DEFAULT true,
			note TEXT NOT NULL DEFAULT '',
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			PRIMARY KEY (analysis_date, flag)
		)`,
		`CREATE TABLE IF NOT EXISTS daily_analysis (
			analysis_date DATE PRIMARY KEY,
			data_status TEXT NOT NULL,
			primary_regime TEXT NOT NULL,
			action TEXT NOT NULL,
			s1_eligible BOOLEAN NOT NULL,
			s1_score INTEGER NOT NULL,
			s2_branch TEXT NOT NULL,
			s3_phase TEXT NOT NULL,
			regime_flags JSONB NOT NULL,
			signals JSONB NOT NULL,
			strategies JSONB NOT NULL,
			vetoes JSONB NOT NULL,
			metrics JSONB NOT NULL,
			manual_flags JSONB NOT NULL,
			plan JSONB,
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
			INSERT INTO series_metadata (series_code, display_name, unit, layer, provider, provider_id, field_name, priority, description, source_url)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (series_code) DO UPDATE SET
				display_name = EXCLUDED.display_name,
				unit = EXCLUDED.unit,
				layer = EXCLUDED.layer,
				provider = EXCLUDED.provider,
				provider_id = EXCLUDED.provider_id,
				field_name = EXCLUDED.field_name,
				priority = EXCLUDED.priority,
				description = EXCLUDED.description,
				source_url = EXCLUDED.source_url`,
			spec.Code, spec.DisplayName, spec.Unit, spec.Layer, spec.Provider, spec.ProviderID, spec.Field, spec.Priority, spec.Description, spec.URL); err != nil {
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

func (s *Store) LoadManualFlags(ctx context.Context, since time.Time) (map[time.Time]map[string]model.ManualFlag, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT analysis_date, flag, value, note
		FROM manual_flags
		WHERE analysis_date >= $1
		ORDER BY analysis_date`, since)
	if err != nil {
		return nil, fmt.Errorf("loading manual flags: %w", err)
	}
	defer rows.Close()

	out := make(map[time.Time]map[string]model.ManualFlag)
	for rows.Next() {
		var (
			d    time.Time
			flag string
			val  bool
			note string
		)
		if err := rows.Scan(&d, &flag, &val, &note); err != nil {
			return nil, fmt.Errorf("scanning manual flag: %w", err)
		}
		key := d.UTC().Truncate(24 * time.Hour)
		if out[key] == nil {
			out[key] = make(map[string]model.ManualFlag)
		}
		out[key][flag] = model.ManualFlag{Value: val, Note: note}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating manual flags: %w", err)
	}
	return out, nil
}

const analysisSelectSQL = `
	SELECT analysis_date, data_status, primary_regime, action,
	       s1_eligible, s1_score, s2_branch, s3_phase,
	       regime_flags::text, signals::text, strategies::text, vetoes::text,
	       metrics::text, manual_flags::text, COALESCE(plan::text, 'null'), summary
	FROM daily_analysis`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAnalysisRecord(row rowScanner) (*model.AnalysisRecord, error) {
	var (
		a                          model.AnalysisRecord
		regimeFlags, signals       string
		strategies, vetoes         string
		metrics, manualFlags, plan string
	)
	if err := row.Scan(
		&a.AnalysisDate, &a.DataStatus, &a.PrimaryRegime, &a.Action,
		&a.S1Eligible, &a.S1Score, &a.S2Branch, &a.S3Phase,
		&regimeFlags, &signals, &strategies, &vetoes,
		&metrics, &manualFlags, &plan, &a.Summary,
	); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(regimeFlags), &a.RegimeFlags); err != nil {
		return nil, fmt.Errorf("parsing regime_flags: %w", err)
	}
	if err := json.Unmarshal([]byte(signals), &a.Signals); err != nil {
		return nil, fmt.Errorf("parsing signals: %w", err)
	}
	if err := json.Unmarshal([]byte(strategies), &a.Strategies); err != nil {
		return nil, fmt.Errorf("parsing strategies: %w", err)
	}
	if err := json.Unmarshal([]byte(vetoes), &a.Vetoes); err != nil {
		return nil, fmt.Errorf("parsing vetoes: %w", err)
	}
	if err := json.Unmarshal([]byte(metrics), &a.Metrics); err != nil {
		return nil, fmt.Errorf("parsing metrics: %w", err)
	}
	if err := json.Unmarshal([]byte(manualFlags), &a.ManualFlags); err != nil {
		return nil, fmt.Errorf("parsing manual_flags: %w", err)
	}
	if err := json.Unmarshal([]byte(plan), &a.Plan); err != nil {
		return nil, fmt.Errorf("parsing plan: %w", err)
	}
	return &a, nil
}

// LatestAnalysis returns the newest daily analysis, or (nil, nil) when empty.
func (s *Store) LatestAnalysis(ctx context.Context) (*model.AnalysisRecord, error) {
	row := s.pool.QueryRow(ctx, analysisSelectSQL+` ORDER BY analysis_date DESC LIMIT 1`)
	a, err := scanAnalysisRecord(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("loading latest analysis: %w", err)
	}
	return a, nil
}

// AnalysesSince returns analyses in ascending date order for charting.
func (s *Store) AnalysesSince(ctx context.Context, since time.Time) ([]model.AnalysisRecord, error) {
	rows, err := s.pool.Query(ctx, analysisSelectSQL+` WHERE analysis_date >= $1 ORDER BY analysis_date ASC`, since)
	if err != nil {
		return nil, fmt.Errorf("loading analysis history: %w", err)
	}
	defer rows.Close()

	var out []model.AnalysisRecord
	for rows.Next() {
		a, err := scanAnalysisRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning analysis row: %w", err)
		}
		out = append(out, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating analysis rows: %w", err)
	}
	return out, nil
}

func (s *Store) Stats(ctx context.Context) (*model.DBStats, error) {
	var st model.DBStats
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM market_series),
			(SELECT count(*) FROM daily_analysis),
			(SELECT count(DISTINCT series_code) FROM market_series),
			COALESCE(to_char((SELECT max(trade_date) FROM market_series), 'YYYY-MM-DD'), ''),
			COALESCE(to_char((SELECT max(analysis_date) FROM daily_analysis), 'YYYY-MM-DD'), ''),
			COALESCE(to_char((SELECT max(ingested_at) FROM market_series) AT TIME ZONE 'Asia/Kuala_Lumpur', 'YYYY-MM-DD HH24:MI:SS'), '')
	`).Scan(&st.Points, &st.Analyses, &st.Series, &st.LatestMarketDate, &st.LatestAnalysisDate, &st.LastIngest)
	if err != nil {
		return nil, fmt.Errorf("loading database stats: %w", err)
	}
	return &st, nil
}

const analysisUpsertSQL = `
	INSERT INTO daily_analysis (
		analysis_date, data_status, primary_regime, action,
		s1_eligible, s1_score, s2_branch, s3_phase,
		regime_flags, signals, strategies, vetoes, metrics, manual_flags, plan, summary
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
	ON CONFLICT (analysis_date) DO UPDATE SET
		data_status = EXCLUDED.data_status,
		primary_regime = EXCLUDED.primary_regime,
		action = EXCLUDED.action,
		s1_eligible = EXCLUDED.s1_eligible,
		s1_score = EXCLUDED.s1_score,
		s2_branch = EXCLUDED.s2_branch,
		s3_phase = EXCLUDED.s3_phase,
		regime_flags = EXCLUDED.regime_flags,
		signals = EXCLUDED.signals,
		strategies = EXCLUDED.strategies,
		vetoes = EXCLUDED.vetoes,
		metrics = EXCLUDED.metrics,
		manual_flags = EXCLUDED.manual_flags,
		plan = EXCLUDED.plan,
		summary = EXCLUDED.summary,
		updated_at = now()`

func toJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (s *Store) UpsertAnalyses(ctx context.Context, analyses []model.Analysis) (int, error) {
	if len(analyses) == 0 {
		return 0, nil
	}
	for _, batchItems := range chunk(analyses, 100) {
		batch := &pgx.Batch{}
		for _, a := range batchItems {
			regimeFlags, err := toJSON(a.RegimeFlags)
			if err != nil {
				return 0, fmt.Errorf("marshalling regime flags: %w", err)
			}
			signals, err := toJSON(a.Signals)
			if err != nil {
				return 0, fmt.Errorf("marshalling signals: %w", err)
			}
			strategies, err := toJSON(a.Strategies)
			if err != nil {
				return 0, fmt.Errorf("marshalling strategies: %w", err)
			}
			vetoes, err := toJSON(a.Vetoes)
			if err != nil {
				return 0, fmt.Errorf("marshalling vetoes: %w", err)
			}
			metrics, err := toJSON(a.Metrics)
			if err != nil {
				return 0, fmt.Errorf("marshalling metrics: %w", err)
			}
			manualFlags, err := toJSON(a.ManualFlags)
			if err != nil {
				return 0, fmt.Errorf("marshalling manual flags: %w", err)
			}
			var plan any
			if a.Plan != nil {
				p, err := toJSON(a.Plan)
				if err != nil {
					return 0, fmt.Errorf("marshalling plan: %w", err)
				}
				plan = p
			}
			batch.Queue(analysisUpsertSQL,
				a.AnalysisDate, a.DataStatus, a.PrimaryRegime, a.Action,
				a.S1Eligible, a.S1Score, a.S2Branch, a.S3Phase,
				regimeFlags, signals, strategies, vetoes, metrics, manualFlags, plan, a.Summary,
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
