package model

import "time"

// Point is a single daily observation of a market series.
type Point struct {
	Date  time.Time
	Value float64
}

// SeriesSpec describes a market series tracked by the collector.
type SeriesSpec struct {
	Code        string
	DisplayName string
	Unit        string
	Layer       string // switch | driver | floor | price
	Provider    string // yahoo | fred
	ProviderID  string // Yahoo symbol or FRED series id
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

// Analysis is the derived daily assessment written to daily_analysis.
type Analysis struct {
	AnalysisDate time.Time
	GoldClose    float64
	Gold1dPct    float64
	Gold5dPct    float64
	Gold20dPct   float64
	GoldSma20    float64
	GoldSma50    float64
	GoldSma200   float64
	GoldRsi14    float64

	DxyClose  float64
	Dxy20dPct float64

	OilClose         float64
	Oil20dPct        float64
	OilOff20dHighPct float64

	Us10y              float64
	Us10y20dChangeBps  float64
	Us2y               float64
	Us2y20dChangeBps   float64
	RealYield10y       float64
	RealYield20dChgBps float64
	Breakeven10y       float64
	Breakeven20dChgBps float64
	FedFunds           float64
	FedFunds60dChange  float64
	Curve10y2y         float64
	Curve20dChangeBps  float64

	GldClose  float64
	Gld20dPct float64

	SwitchScore    int
	DriverScore    int
	FloorScore     int
	CompositeScore int
	Stance         string
	Action         string
	Signals        map[string]any
	Summary        string
}
