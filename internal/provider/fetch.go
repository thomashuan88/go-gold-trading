package provider

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go-gold-trading/internal/model"
)

type FetchError struct {
	Series   string
	Priority string
	Err      error
}

func (e FetchError) Error() string {
	return fmt.Sprintf("%s (%s): %v", e.Series, e.Priority, e.Err)
}

type groupCache struct {
	fields map[string][]model.Point
	err    error
}

func pause(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(300 * time.Millisecond):
		return nil
	}
}

// FetchAll downloads every configured series. P0 and P1 errors are returned
// separately from successful results so the collector can persist partial data
// and decide whether analysis is still possible.
func FetchAll(ctx context.Context, log *slog.Logger) ([]model.FetchResult, []FetchError) {
	specs := SeriesSpecs()
	results := make([]model.FetchResult, 0, len(specs))
	var errs []FetchError
	cache := make(map[string]groupCache)

	for i, spec := range specs {
		if i > 0 {
			if err := pause(ctx); err != nil {
				errs = append(errs, FetchError{Series: spec.Code, Priority: spec.Priority, Err: err})
				return results, errs
			}
		}

		key := spec.Provider + "|" + spec.ProviderID
		entry, cached := cache[key]

		switch spec.Provider {
		case "yahoo":
			if !cached {
				fields, err := fetchYahooFields(ctx, log, spec)
				entry = groupCache{fields: fields, err: err}
				cache[key] = entry
				if pauseErr := pause(ctx); pauseErr != nil {
					errs = append(errs, FetchError{Series: spec.Code, Priority: spec.Priority, Err: pauseErr})
					return results, errs
				}
			}
		case "cftc":
			if !cached {
				fields, err := fetchCFTCFields(ctx, log, spec)
				entry = groupCache{fields: fields, err: err}
				cache[key] = entry
				if pauseErr := pause(ctx); pauseErr != nil {
					errs = append(errs, FetchError{Series: spec.Code, Priority: spec.Priority, Err: pauseErr})
					return results, errs
				}
			}
		case "fred":
			points, err := fetchFRED(ctx, log, spec)
			if err != nil {
				log.Error("source fetch failed", "series", spec.Code, "priority", spec.Priority, "provider", spec.Provider, "error", err)
				errs = append(errs, FetchError{Series: spec.Code, Priority: spec.Priority, Err: err})
			} else {
				log.Info("source fetched", "series", spec.Code, "priority", spec.Priority, "provider", spec.Provider, "points", len(points))
				results = append(results, model.FetchResult{Spec: spec, Points: points})
			}
			continue
		default:
			err := fmt.Errorf("unknown provider %q", spec.Provider)
			errs = append(errs, FetchError{Series: spec.Code, Priority: spec.Priority, Err: err})
			continue
		}

		if entry.err != nil {
			log.Error("source fetch failed", "series", spec.Code, "priority", spec.Priority, "provider", spec.Provider, "error", entry.err)
			errs = append(errs, FetchError{Series: spec.Code, Priority: spec.Priority, Err: entry.err})
			continue
		}
		points, ok := entry.fields[spec.Field]
		if !ok || len(points) == 0 {
			err := fmt.Errorf("provider returned no field %q", spec.Field)
			log.Error("source fetch failed", "series", spec.Code, "priority", spec.Priority, "provider", spec.Provider, "error", err)
			errs = append(errs, FetchError{Series: spec.Code, Priority: spec.Priority, Err: err})
			continue
		}
		log.Info("source fetched", "series", spec.Code, "priority", spec.Priority, "provider", spec.Provider, "points", len(points))
		results = append(results, model.FetchResult{Spec: spec, Points: points})
	}

	return results, errs
}

// HasP0Errors reports whether any required series failed to fetch.
func HasP0Errors(errs []FetchError) bool {
	for _, e := range errs {
		if e.Priority == "P0" {
			return true
		}
	}
	return false
}

func JoinFetchErrors(errs []FetchError) error {
	var parts []error
	for _, e := range errs {
		parts = append(parts, e)
	}
	return errors.Join(parts...)
}
