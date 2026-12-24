package provider

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go-gold-trading/internal/model"
)

// FetchAll downloads every configured series. Successful results are returned
// even when some series fail, so partial data can still be persisted.
func FetchAll(ctx context.Context, log *slog.Logger) ([]model.FetchResult, error) {
	specs := SeriesSpecs()
	results := make([]model.FetchResult, 0, len(specs))
	var errs []error

	for i, spec := range specs {
		if i > 0 {
			select {
			case <-ctx.Done():
				return results, ctx.Err()
			case <-time.After(300 * time.Millisecond):
			}
		}

		var (
			points []model.Point
			err    error
		)
		switch spec.Provider {
		case "yahoo":
			points, err = fetchYahoo(ctx, log, spec)
		case "fred":
			points, err = fetchFRED(ctx, log, spec)
		default:
			err = fmt.Errorf("unknown provider %q", spec.Provider)
		}
		if err != nil {
			log.Error("source fetch failed", "series", spec.Code, "provider", spec.Provider, "error", err)
			errs = append(errs, fmt.Errorf("%s: %w", spec.Code, err))
			continue
		}
		log.Info("source fetched", "series", spec.Code, "provider", spec.Provider, "points", len(points))
		results = append(results, model.FetchResult{Spec: spec, Points: points})
	}

	return results, errors.Join(errs...)
}
