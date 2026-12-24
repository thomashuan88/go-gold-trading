package provider

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-gold-trading/internal/model"
)

// FRED's graph endpoint works with a plain client user agent; browser-like
// agents sometimes get an HTML challenge page, so vary the UA between retries.
var fredUserAgents = []string{"Go-http-client/1.1", "curl/8.5.0", "go-gold-trading/1.0"}

func fetchFRED(ctx context.Context, log *slog.Logger, spec model.SeriesSpec) ([]model.Point, error) {
	cosd := time.Now().UTC().AddDate(-3, 0, 0).Format("2006-01-02")
	body, err := fetchBytes(ctx, log, spec.Code, func(attempt int) (*http.Request, error) {
		q := url.Values{}
		q.Set("id", spec.ProviderID)
		q.Set("cosd", cosd)
		u := "https://fred.stlouisfed.org/graph/fredgraph.csv?" + q.Encode()
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", fredUserAgents[attempt%len(fredUserAgents)])
		req.Header.Set("Accept", "text/csv,application/csv,*/*")
		return req, nil
	}, func(b []byte) error {
		_, err := parseFRED(b, spec.ProviderID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return parseFRED(body, spec.ProviderID)
}

func parseFRED(body []byte, seriesID string) ([]model.Point, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, fmt.Errorf("FRED %s returned an empty response", seriesID)
	}
	if strings.Contains(trimmed[:min(len(trimmed), 200)], "<html") ||
		strings.Contains(trimmed[:min(len(trimmed), 200)], "<!DOCTYPE") {
		return nil, fmt.Errorf("FRED %s returned an HTML page instead of CSV", seriesID)
	}

	r := csv.NewReader(strings.NewReader(trimmed))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("FRED %s: reading header: %w", seriesID, err)
	}
	if len(header) < 2 {
		return nil, fmt.Errorf("FRED %s: unexpected CSV header %q", seriesID, strings.Join(header, ","))
	}

	// Ignore any observation dated today (UTC): the daily job runs the next
	// morning, and this keeps all series aligned on completed sessions.
	cutoff := time.Now().UTC().Truncate(24 * time.Hour)
	byDate := make(map[time.Time]float64)
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("FRED %s: reading CSV row: %w", seriesID, err)
		}
		if len(rec) < 2 {
			continue
		}
		rawDate := strings.TrimSpace(rec[0])
		rawVal := strings.TrimSpace(rec[1])
		if rawVal == "" || rawVal == "." {
			continue
		}
		d, err := time.Parse("2006-01-02", rawDate)
		if err != nil {
			continue
		}
		v, err := strconv.ParseFloat(rawVal, 64)
		if err != nil {
			continue
		}
		if !d.UTC().Before(cutoff) {
			continue
		}
		byDate[d.UTC()] = v
	}
	points := make([]model.Point, 0, len(byDate))
	for d, v := range byDate {
		points = append(points, model.Point{Date: d, Value: v})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Date.Before(points[j].Date) })
	if len(points) == 0 {
		return nil, fmt.Errorf("FRED %s returned no usable observations", seriesID)
	}
	return points, nil
}
