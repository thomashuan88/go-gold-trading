package model

import "time"

// Point is a single observation of a market series.
type Point struct {
	Date  time.Time
	Value float64
}

// SeriesSpec describes one raw series collected by the service.
type SeriesSpec struct {
	Code        string
	DisplayName string
	Unit        string
	Layer       string // switch | driver | floor | price | valuation
	Provider    string // yahoo | fred | cftc
	ProviderID  string // Yahoo symbol, FRED series id, or CFTC market name
	Field       string // close | high | low | net | oi
	Priority    string // P0 | P1
	Description string
	URL         string
}

// FetchResult is the outcome of fetching one series.
type FetchResult struct {
	Spec   SeriesSpec
	Points []Point
}

// SeriesData is a chronologically sorted series loaded from the database.
type SeriesData struct {
	Dates  []time.Time
	Values []float64
}

// ManualFlag is an operator-provided flag for a specific analysis date.
type ManualFlag struct {
	Value bool
	Note  string
}

// Analysis is the derived v2 assessment written to daily_analysis.
type Analysis struct {
	AnalysisDate  time.Time
	DataStatus    string
	PrimaryRegime string
	Action        string
	S1Eligible    bool
	S1Score       int
	S2Branch      string
	S3Phase       string
	RegimeFlags   []string
	Signals       map[string]any
	Strategies    map[string]any
	Vetoes        []string
	Metrics       map[string]any
	ManualFlags   map[string]any
	Plan          map[string]any
	Summary       string
}

// AnalysisRecord is a read model for the web dashboard.
type AnalysisRecord struct {
	AnalysisDate  time.Time
	DataStatus    string
	PrimaryRegime string
	Action        string
	S1Eligible    bool
	S1Score       int
	S2Branch      string
	S3Phase       string
	RegimeFlags   []string
	Signals       map[string]any
	Strategies    map[string]any
	Vetoes        []string
	Metrics       map[string]any
	ManualFlags   map[string]any
	Plan          map[string]any
	Summary       string
}

// DBStats is a small overview of the database for the dashboard footer.
type DBStats struct {
	Points             int64
	Analyses           int64
	Series             int64
	LatestMarketDate   string
	LatestAnalysisDate string
	LastIngest         string
}
