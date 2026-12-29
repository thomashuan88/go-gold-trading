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

const yahooRange = "5y"
const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"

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
					High  []*float64 `json:"high"`
					Low   []*float64 `json:"low"`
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

// fetchYahooFields fetches one symbol and returns the available quote fields.
func fetchYahooFields(ctx context.Context, log *slog.Logger, spec model.SeriesSpec) (map[string][]model.Point, error) {
	body, err := fetchBytes(ctx, log, spec.Code, func(attempt int) (*http.Request, error) {
		host := yahooHosts[attempt%len(yahooHosts)]
		u := fmt.Sprintf("https://%s/v8/finance/chart/%s?range=%s&interval=1d", host, url.PathEscape(spec.ProviderID), yahooRange)
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		return req, nil
	}, func(b []byte) error {
		_, err := parseYahooFields(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	return parseYahooFields(body)
}

func parseYahooFields(body []byte) (map[string][]model.Point, error) {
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
	q := r.Indicators.Quote[0]
	cutoff := time.Now().UTC().Truncate(24 * time.Hour)

	// Yahoo can expose an in-progress daily bar with high/low populated but
	// close null. Build dates from valid closes first, then keep auxiliary
	// OHLC fields only for those completed dates.
	collect := func(vals []*float64) map[time.Time]float64 {
		byDate := make(map[time.Time]float64)
		n := len(r.Timestamp)
		if len(vals) < n {
			n = len(vals)
		}
		for i := 0; i < n; i++ {
			if vals[i] == nil || r.Timestamp[i] <= 0 {
				continue
			}
			v := *vals[i]
			if v <= 0 {
				continue
			}
			d := time.Unix(r.Timestamp[i], 0).UTC().Truncate(24 * time.Hour)
			// Exclude the current UTC day: futures trade almost 24h and Yahoo
			// exposes an in-progress daily bar for today.
			if !d.Before(cutoff) {
				continue
			}
			byDate[d] = v
		}
		return byDate
	}
	toPoints := func(byDate map[time.Time]float64) []model.Point {
		points := make([]model.Point, 0, len(byDate))
		for d, v := range byDate {
			points = append(points, model.Point{Date: d, Value: v})
		}
		sort.Slice(points, func(i, j int) bool { return points[i].Date.Before(points[j].Date) })
		return points
	}

	closes := collect(q.Close)
	if len(closes) == 0 {
		return nil, fmt.Errorf("Yahoo returned no usable closes for %s", r.Meta.Symbol)
	}

	out := make(map[string][]model.Point, 3)
	out["close"] = toPoints(closes)
	for name, vals := range map[string][]*float64{"high": q.High, "low": q.Low} {
		if len(vals) == 0 {
			continue
		}
		byDate := collect(vals)
		for d := range byDate {
			if _, ok := closes[d]; !ok {
				delete(byDate, d)
			}
		}
		if len(byDate) > 0 {
			out[name] = toPoints(byDate)
		}
	}
	return out, nil
}
