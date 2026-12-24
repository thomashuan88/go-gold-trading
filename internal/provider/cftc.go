package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"go-gold-trading/internal/model"
)

const (
	cftcDatasetURL = "https://publicreporting.cftc.gov/resource/72hh-3qpy.json"
	cotFetchLimit  = 400
)

// fetchCFTCFields fetches the disaggregated futures-only COT report for GOLD.
// The report date is a Tuesday; the effective/published date used here is
// report date + 3 days (Friday), which keeps backtests free of look-ahead bias.
func fetchCFTCFields(ctx context.Context, log *slog.Logger, spec model.SeriesSpec) (map[string][]model.Point, error) {
	body, err := fetchBytes(ctx, log, spec.Code, func(attempt int) (*http.Request, error) {
		q := url.Values{}
		q.Set("$limit", strconv.Itoa(cotFetchLimit))
		q.Set("$order", "report_date_as_yyyy_mm_dd DESC")
		q.Set("market_and_exchange_names", spec.ProviderID)
		u := cftcDatasetURL + "?" + q.Encode()
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", []string{"go-gold-trading/1.0", "curl/8.5.0", "Go-http-client/1.1"}[attempt%3])
		req.Header.Set("Accept", "application/json")
		return req, nil
	}, func(b []byte) error {
		_, err := parseCFTC(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	return parseCFTC(body)
}

func parseCFTC(body []byte) (map[string][]model.Point, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var rows []map[string]any
	if err := dec.Decode(&rows); err != nil {
		return nil, fmt.Errorf("parsing CFTC JSON: %w: %s", err, snippet(body))
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("CFTC returned no rows")
	}

	cutoff := time.Now().UTC().Truncate(24 * time.Hour)
	netByDate := make(map[time.Time]float64)
	oiByDate := make(map[time.Time]float64)

	for _, row := range rows {
		rawDate := asString(row["report_date_as_yyyy_mm_dd"])
		if len(rawDate) < 10 {
			continue
		}
		reportDate, err := time.Parse("2006-01-02", rawDate[:10])
		if err != nil {
			continue
		}
		effective := reportDate.AddDate(0, 0, 3).UTC()
		if !effective.Before(cutoff) {
			continue
		}
		long, okLong := asFloat(row["m_money_positions_long_all"])
		short, okShort := asFloat(row["m_money_positions_short_all"])
		if okLong && okShort {
			netByDate[effective] = long - short
		}
		if oi, ok := asFloat(row["open_interest_all"]); ok {
			oiByDate[effective] = oi
		}
	}

	net := sortedPoints(netByDate)
	oi := sortedPoints(oiByDate)
	if len(net) == 0 {
		return nil, fmt.Errorf("CFTC returned no usable managed-money observations")
	}
	out := map[string][]model.Point{"net": net}
	if len(oi) > 0 {
		out["oi"] = oi
	}
	return out, nil
}

func sortedPoints(m map[time.Time]float64) []model.Point {
	points := make([]model.Point, 0, len(m))
	for d, v := range m {
		points = append(points, model.Point{Date: d, Value: v})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Date.Before(points[j].Date) })
	return points
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(x, 64)
		return f, err == nil
	case float64:
		return x, true
	default:
		return 0, false
	}
}
