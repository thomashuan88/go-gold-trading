package collector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go-gold-trading/internal/analyze"
	"go-gold-trading/internal/provider"
	"go-gold-trading/internal/store"
)

type Collector struct {
	store *store.Store
	log   *slog.Logger
}

func New(st *store.Store, log *slog.Logger) *Collector {
	return &Collector{store: st, log: log}
}

// Run fetches all market series, persists them, rebuilds the derived daily
// analysis and records the job outcome in job_runs. It is safe to re-run
// because every write is an upsert.
func (c *Collector) Run(ctx context.Context) error {
	runID, err := c.store.StartRun(ctx)
	if err != nil {
		c.log.Error("could not record job start", "error", err)
		return err
	}

	run := store.RunResult{Status: "failed"}
	finalized := false
	finalize := func() {
		if finalized {
			return
		}
		finalized = true
		fctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := c.store.FinishRun(fctx, runID, run); err != nil {
			c.log.Error("could not record job finish", "error", err)
		}
	}
	defer finalize()

	results, fetchErr := provider.FetchAll(ctx, c.log)

	totalPoints := 0
	var writeErr error
	for _, res := range results {
		n, err := c.store.UpsertSeries(ctx, res)
		if err != nil {
			writeErr = errors.Join(writeErr, err)
			continue
		}
		totalPoints += n
	}
	run.SeriesPoints = totalPoints

	if fetchErr != nil || writeErr != nil {
		err := errors.Join(fetchErr, writeErr)
		run.Message = fmt.Sprintf("fetch/write failed; stored %d points from %d/%d series: %v", totalPoints, len(results), len(provider.SeriesSpecs()), err)
		return err
	}

	series, err := c.store.LoadSeries(ctx, time.Now().UTC().AddDate(-3, 0, -30))
	if err != nil {
		run.Message = err.Error()
		return err
	}
	analyses, err := analyze.Build(series)
	if err != nil {
		run.Message = err.Error()
		return err
	}
	n, err := c.store.UpsertAnalyses(ctx, analyses)
	if err != nil {
		run.Message = err.Error()
		return err
	}

	latest := analyses[len(analyses)-1].AnalysisDate
	run.Status = "success"
	run.AnalysisRows = n
	run.LatestAnalysisDate = &latest
	run.Message = fmt.Sprintf("stored %d points from %d series and %d analysis rows; latest analysis date %s",
		totalPoints, len(results), n, latest.Format("2006-01-02"))

	last := analyses[len(analyses)-1]
	c.log.Info("job succeeded",
		"latest_date", latest.Format("2006-01-02"),
		"composite_score", last.CompositeScore,
		"stance", last.Stance,
		"action", last.Action,
		"summary", last.Summary,
	)
	return nil
}
