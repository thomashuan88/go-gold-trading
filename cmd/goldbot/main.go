package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // embed zoneinfo so Asia/Kuala_Lumpur works in minimal images

	"github.com/robfig/cron/v3"

	"go-gold-trading/internal/collector"
	"go-gold-trading/internal/config"
	"go-gold-trading/internal/provider"
	"go-gold-trading/internal/store"
)

func main() {
	once := flag.Bool("once", false, "run one collection cycle and exit")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(*once, logger); err != nil {
		logger.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(once bool, logger *slog.Logger) error {
	cfg, err := config.Load(once)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DSN)
	if err != nil {
		return err
	}
	defer st.Close()

	if err := st.EnsureSchema(ctx); err != nil {
		return err
	}
	if err := st.SeedMetadata(ctx, provider.SeriesSpecs()); err != nil {
		return err
	}

	col := collector.New(st, logger)

	runJob := func(parent context.Context) error {
		jobCtx, cancel := context.WithTimeout(parent, 10*time.Minute)
		defer cancel()
		started := time.Now()
		logger.Info("collection job started")
		if err := col.Run(jobCtx); err != nil {
			logger.Error("collection job failed", "error", err, "duration", time.Since(started).String())
			return err
		}
		logger.Info("collection job finished", "duration", time.Since(started).String())
		return nil
	}

	if once {
		return runJob(ctx)
	}

	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return fmt.Errorf("loading timezone %q: %w", cfg.Timezone, err)
	}

	c := cron.New(cron.WithLocation(loc), cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger)))
	id, err := c.AddFunc(cfg.Schedule, func() {
		if err := runJob(ctx); err != nil {
			logger.Error("scheduled collection job failed", "error", err)
		}
	})
	if err != nil {
		return fmt.Errorf("invalid SCHEDULE %q: %w", cfg.Schedule, err)
	}

	if cfg.RunOnStart {
		if err := runJob(ctx); err != nil {
			logger.Error("startup collection failed; scheduler will retry at the next scheduled run", "error", err)
		}
	}

	c.Start()
	logger.Info("scheduler started",
		"schedule", cfg.Schedule,
		"timezone", cfg.Timezone,
		"next_run", c.Entry(id).Next.Format(time.RFC3339),
	)

	<-ctx.Done()
	logger.Info("shutting down")
	c.Stop()
	return nil
}
