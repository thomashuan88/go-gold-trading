package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"time"

	"go-gold-trading/internal/model"
)

type yahooResponse struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Currency string `json:"currency"`
				Symbol   string `json:"symbol"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Close []*float64 `json:"close"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

var yahooHosts = []string{"query2.finance.yahoo.com", "query1.finance.yahoo.com"}

func fetchYahoo(ctx context.Context, log *slog.Logger, spec model.SeriesSpec) ([]model.Point, error) {
	body, err := fetchBytes(ctx, log, spec.Code, func(attempt int) (*http.Request, error) {
		host := yahooHosts[attempt%len(yahooHosts)]
		u := fmt.Sprintf("https://%s/v8/finance/chart/%s?range=3y&interval=1d", host, url.PathEscape(spec.ProviderID))
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		return req, nil
	}, func(b []byte) error {
		_, err := parseYahoo(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	return parseYahoo(body)
}

func parseYahoo(body []byte) ([]model.Point, error) {
	var resp yahooResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parsing Yahoo JSON: %w: %s", err, snippet(body))
	}
	if resp.Chart.Error != nil {
		return nil, fmt.Errorf("Yahoo error %s: %s", resp.Chart.Error.Code, resp.Chart.Error.Description)
	}
	if len(resp.Chart.Result) == 0 {
		return nil, fmt.Errorf("Yahoo returned no results: %s", snippet(body))
	}
	r := resp.Chart.Result[0]
	if len(r.Indicators.Quote) == 0 {
		return nil, fmt.Errorf("Yahoo returned no quote data for %s", r.Meta.Symbol)
	}
	closes := r.Indicators.Quote[0].Close
	n := len(r.Timestamp)
	if len(closes) < n {
		n = len(closes)
	}
	// Futures trade nearly 24h, so Yahoo exposes the current UTC day as an
	// in-progress bar. Only keep completed days.
	cutoff := time.Now().UTC().Truncate(24 * time.Hour)
	byDate := make(map[time.Time]float64, n)
	for i := 0; i < n; i++ {
		if closes[i] == nil || r.Timestamp[i] <= 0 {
			continue
		}
		v := *closes[i]
		if v <= 0 {
			continue
		}
		d := time.Unix(r.Timestamp[i], 0).UTC().Truncate(24 * time.Hour)
		if !d.Before(cutoff) {
			continue
		}
		byDate[d] = v
	}
	points := make([]model.Point, 0, len(byDate))
	for d, v := range byDate {
		points = append(points, model.Point{Date: d, Value: v})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Date.Before(points[j].Date) })
	if len(points) == 0 {
		return nil, fmt.Errorf("Yahoo returned no usable closes for %s", r.Meta.Symbol)
	}
	return points, nil
}
