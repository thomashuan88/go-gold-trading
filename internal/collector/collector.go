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

// Run fetches all v2 series, persists raw points, rebuilds every daily v2
// analysis and records the job outcome. All writes are upserts.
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

	results, fetchErrs := provider.FetchAll(ctx, c.log)
	fetchErr := provider.JoinFetchErrors(fetchErrs)

	totalPoints := 0
	var writeErrs []error
	for _, res := range results {
		n, err := c.store.UpsertSeries(ctx, res)
		if err != nil {
			writeErrs = append(writeErrs, err)
			continue
		}
		totalPoints += n
	}
	run.SeriesPoints = totalPoints
	if len(writeErrs) > 0 {
		run.Message = fmt.Sprintf("series write errors: %v", errors.Join(writeErrs...))
		return errors.Join(writeErrs...)
	}

	since := time.Now().UTC().AddDate(-8, 0, 0)
	series, err := c.store.LoadSeries(ctx, since)
	if err != nil {
		run.Message = err.Error()
		return err
	}
	manual, err := c.store.LoadManualFlags(ctx, since)
	if err != nil {
		run.Message = err.Error()
		return err
	}
	analyses, err := analyze.Build(series, manual)
	if err != nil {
		run.Message = fmt.Sprintf("v2 analysis failed: %v (fetch warnings: %v)", err, fetchErr)
		return err
	}
	n, err := c.store.UpsertAnalyses(ctx, analyses)
	if err != nil {
		run.Message = err.Error()
		return err
	}

	latest := analyses[len(analyses)-1]
	run.AnalysisRows = n
	run.LatestAnalysisDate = &latest.AnalysisDate
	run.Status = "success"
	if len(fetchErrs) > 0 || latest.DataStatus == "stale" {
		run.Status = "degraded"
	}
	run.Message = fmt.Sprintf("stored %d points from %d series and %d v2 analysis rows; latest %s status=%s action=%s primary=%s",
		totalPoints, len(results), n, latest.AnalysisDate.Format("2006-01-02"), latest.DataStatus, latest.Action, latest.PrimaryRegime)
	if fetchErr != nil {
		run.Message += fmt.Sprintf("; fetch warnings: %v", fetchErr)
	}

	c.log.Info("job completed",
		"status", run.Status,
		"latest_date", latest.AnalysisDate.Format("2006-01-02"),
		"data_status", latest.DataStatus,
		"primary_regime", latest.PrimaryRegime,
		"action", latest.Action,
		"summary", latest.Summary,
		"fetch_warnings", len(fetchErrs),
	)
	return nil
}
