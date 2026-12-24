package analyze

import (
	"fmt"
	"math"
	"sort"
	"time"

	"go-gold-trading/internal/model"
)

const (
	requiredHistory = 200 // SMA200 plus enough observations for all shorter windows
	maxStaleDays    = 10  // tolerate FRED publication lag / holidays
)

var requiredSeries = []string{
	"GOLD", "DXY", "OIL", "US10Y", "GLD",
	"US2Y", "REAL_YIELD_10Y", "BREAKEVEN_10Y", "FED_FUNDS",
}

// Build computes one analysis row per gold trading day that has enough history.
// The rules implement the three-layer framework and the three strategies from
// skills.md.
func Build(series map[string]*model.SeriesData) ([]model.Analysis, error) {
	for _, code := range requiredSeries {
		s := series[code]
		if s == nil || len(s.Values) == 0 {
			return nil, fmt.Errorf("missing required series %s", code)
		}
	}

	gold := series["GOLD"]
	rsi := rsiWilder(gold.Values, 14)

	out := make([]model.Analysis, 0, len(gold.Dates))
	for gi, t := range gold.Dates {
		if gi < requiredHistory-1 || math.IsNaN(rsi[gi]) {
			continue
		}

		idx := make(map[string]int, len(requiredSeries)-1)
		ok := true
		for _, code := range requiredSeries[1:] {
			i, found := asOf(series[code], t)
			if !found || i < 60 { // 60 observations covers the longest window used (60d Fed funds)
				ok = false
				break
			}
			idx[code] = i
		}
		if !ok {
			continue
		}

		g := gold.Values
		goldClose := g[gi]
		gold1d := round(pctChange(g, gi, 1), 4)
		gold5d := round(pctChange(g, gi, 5), 4)
		gold20d := round(pctChange(g, gi, 20), 4)
		sma20 := round(avg(g, gi, 20), 4)
		sma50 := round(avg(g, gi, 50), 4)
		sma200 := round(avg(g, gi, 200), 4)
		rsi14 := round(rsi[gi], 2)

		dxy := series["DXY"].Values
		di := idx["DXY"]
		dxyClose := round(dxy[di], 4)
		dxy20d := round(pctChange(dxy, di, 20), 4)

		oil := series["OIL"].Values
		oi := idx["OIL"]
		oilClose := round(oil[oi], 4)
		oil20d := round(pctChange(oil, oi, 20), 4)
		oilHigh := highest(oil, oi, 20)
		oilOffHigh := round((oil[oi]/oilHigh-1)*100, 4)

		us10y := series["US10Y"].Values
		ui := idx["US10Y"]
		us10yVal := round(us10y[ui], 4)
		us10y20 := round(changeBps(us10y, ui, 20), 2)

		us2y := series["US2Y"].Values
		si := idx["US2Y"]
		us2yVal := round(us2y[si], 4)
		us2y20 := round(changeBps(us2y, si, 20), 2)

		real := series["REAL_YIELD_10Y"].Values
		ri := idx["REAL_YIELD_10Y"]
		realVal := round(real[ri], 4)
		real20 := round(changeBps(real, ri, 20), 2)

		be := series["BREAKEVEN_10Y"].Values
		bi := idx["BREAKEVEN_10Y"]
		beVal := round(be[bi], 4)
		be20 := round(changeBps(be, bi, 20), 2)

		fed := series["FED_FUNDS"].Values
		fi := idx["FED_FUNDS"]
		fedVal := round(fed[fi], 4)
		fed60 := round(fed[fi]-fed[fi-60], 4)

		curve := round(us10yVal-us2yVal, 4)
		curve20 := round(us10y20-us2y20, 2)

		gld := series["GLD"].Values
		gli := idx["GLD"]
		gldClose := round(gld[gli], 4)
		gld20d := round(pctChange(gld, gli, 20), 4)

		// --- signals -------------------------------------------------------
		fedPivot := us2y20 <= -10.0 || fed60 <= -0.25
		oilEasing := oilOffHigh <= -5.0
		usdWeakening := dxy20d <= -0.5
		strategy1Signals := countTrue(fedPivot, oilEasing, usdWeakening)
		earlyReady := strategy1Signals >= 2

		crowdingRisk := rsi14 >= 75 || gold20d >= 12
		oversold := rsi14 <= 30

		// Strategy 3: long-end yields rising while the curve steepens sharply.
		debtStress := us10y20 >= 15 && curve20 >= 20
		// Strategy 2: an oil-driven inflation shock that pushes rate expectations up.
		warOilInflationRisk := oil20d >= 10 && us2y20 > 0

		// --- three-layer scores -------------------------------------------
		realScore := scoreTrend(real20, 5, 20) // falling real yield = bullish
		fedScore := scoreTrend(us2y20, 5, 15)  // falling 2y yield = dovish
		if fed60 <= -0.25 {
			fedScore++
		} else if fed60 >= 0.25 {
			fedScore--
		}
		fedScore = clamp(fedScore, -2, 2)
		dxyScore := scoreTrend(dxy20d, 0.5, 1.5) // falling USD = bullish
		debtScore := 0
		if debtStress {
			debtScore = 1
		}
		switchScore := realScore + fedScore + dxyScore + debtScore

		etfScore := 0
		if gld20d >= 3 {
			etfScore = 1
		} else if gld20d <= -3 {
			etfScore = -1
		}
		trendScore := 0
		if goldClose > sma20 && sma20 > sma50 {
			trendScore = 1
		} else if goldClose < sma20 && sma20 < sma50 {
			trendScore = -1
		}
		crowdScore := 0
		if crowdingRisk {
			crowdScore = -1 // leveraged long positioning can unwind violently
		}
		driverScore := etfScore + trendScore + crowdScore

		// The floor layer (central banks / Asian physical demand) has no free
		// machine-readable feed pulled here; the 200-day trend is used as a
		// long-term support proxy.
		floorScore := -1
		if goldClose > sma200 {
			floorScore = 1
		}

		composite := switchScore + driverScore + floorScore
		stance := stanceFor(composite)

		action := "wait"
		switch {
		case warOilInflationRisk:
			action = "avoid_chasing_war_inflation_shock"
		case earlyReady && switchScore >= 2:
			action = "accumulate_early_bottom_setup"
		case composite >= 5 && crowdingRisk:
			action = "hold_trim_crowded_long"
		case composite >= 2:
			action = "accumulate_on_pullbacks"
		case composite <= -2 && crowdingRisk:
			action = "reduce_long_risk"
		case composite <= -2:
			action = "avoid_long_short_bias"
		case crowdingRisk:
			action = "hold_trim_crowded_long"
		case earlyReady:
			action = "watch_early_bottom"
		}

		notes := []string{
			"Floor layer uses gold vs SMA200 as a proxy; central-bank and Asian physical demand are not wired to a free automated feed.",
			"Driver layer uses GLD price momentum as an ETF-flow proxy, not actual tonne holdings.",
			"Fed stance is inferred from 20-day changes in the 2-year Treasury yield and the effective fed funds rate.",
		}

		signals := map[string]any{
			"signal_flags": map[string]any{
				"fed_pivot":              fedPivot,
				"oil_easing":             oilEasing,
				"usd_weakening":          usdWeakening,
				"crowding_risk":          crowdingRisk,
				"oversold":               oversold,
				"debt_stress_signal":     debtStress,
				"war_oil_inflation_risk": warOilInflationRisk,
			},
			"strategy1": map[string]any{
				"signals_met": strategy1Signals,
				"entry_ready": earlyReady,
			},
			"score_components": map[string]any{
				"switch": map[string]any{
					"real_yield_20d": realScore,
					"fed_policy":     fedScore,
					"usd_trend":      dxyScore,
					"debt_stress":    debtScore,
					"total":          switchScore,
				},
				"driver": map[string]any{
					"etf_flow_proxy": etfScore,
					"trend":          trendScore,
					"crowding_risk":  crowdScore,
					"total":          driverScore,
				},
				"floor": map[string]any{
					"long_term_trend_proxy": floorScore,
					"total":                 floorScore,
				},
				"composite": composite,
			},
			"proxy_notes": notes,
		}

		summary := fmt.Sprintf(
			"Gold %.2f (%+.2f%% 1d, %+.2f%% 20d), RSI14 %.1f; DXY 20d %+.2f%%, oil 20d %+.2f%% (%.2f%% off 20d high); "+
				"real yield 10y %+.1fbp (20d), 2Y %+.1fbp, 10Y-2Y %.2fpp. "+
				"Switch %+d, Driver %+d, Floor %+d -> composite %+d (%s). "+
				"Strategy-1 signals %d/3; flags: crowding=%t, debt-stress=%t, war/oil-inflation=%t. Action: %s.",
			goldClose, gold1d, gold20d, rsi14,
			dxy20d, oil20d, oilOffHigh,
			real20, us2y20, curve,
			switchScore, driverScore, floorScore, composite, stance,
			strategy1Signals, crowdingRisk, debtStress, warOilInflationRisk, action)

		out = append(out, model.Analysis{
			AnalysisDate:       t,
			GoldClose:          round(goldClose, 4),
			Gold1dPct:          gold1d,
			Gold5dPct:          gold5d,
			Gold20dPct:         gold20d,
			GoldSma20:          sma20,
			GoldSma50:          sma50,
			GoldSma200:         sma200,
			GoldRsi14:          rsi14,
			DxyClose:           dxyClose,
			Dxy20dPct:          dxy20d,
			OilClose:           oilClose,
			Oil20dPct:          oil20d,
			OilOff20dHighPct:   oilOffHigh,
			Us10y:              us10yVal,
			Us10y20dChangeBps:  us10y20,
			Us2y:               us2yVal,
			Us2y20dChangeBps:   us2y20,
			RealYield10y:       realVal,
			RealYield20dChgBps: real20,
			Breakeven10y:       beVal,
			Breakeven20dChgBps: be20,
			FedFunds:           fedVal,
			FedFunds60dChange:  fed60,
			Curve10y2y:         curve,
			Curve20dChangeBps:  curve20,
			GldClose:           gldClose,
			Gld20dPct:          gld20d,
			SwitchScore:        switchScore,
			DriverScore:        driverScore,
			FloorScore:         floorScore,
			CompositeScore:     composite,
			Stance:             stance,
			Action:             action,
			Signals:            signals,
			Summary:            summary,
		})
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("not enough history to build any analysis (need %d gold observations)", requiredHistory)
	}
	return out, nil
}

// scoreTrend maps a change to -2..+2. Negative changes are bullish for gold
// (falling real yields, falling 2Y yields, falling USD) so they score positive.
// For changes in percent (DXY) the thresholds are smaller.
func scoreTrend(change, posMild, posStrong float64) int {
	switch {
	case change <= -posStrong:
		return 2
	case change <= -posMild:
		return 1
	case change >= posStrong:
		return -2
	case change >= posMild:
		return -1
	default:
		return 0
	}
}

func stanceFor(composite int) string {
	switch {
	case composite >= 5:
		return "strong_bullish"
	case composite >= 2:
		return "bullish"
	case composite <= -5:
		return "strong_bearish"
	case composite <= -2:
		return "bearish"
	default:
		return "neutral"
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func countTrue(vs ...bool) int {
	n := 0
	for _, v := range vs {
		if v {
			n++
		}
	}
	return n
}

func asOf(s *model.SeriesData, t time.Time) (int, bool) {
	i := sort.Search(len(s.Dates), func(i int) bool { return s.Dates[i].After(t) }) - 1
	if i < 0 {
		return -1, false
	}
	if t.Sub(s.Dates[i]) > maxStaleDays*24*time.Hour {
		return -1, false
	}
	return i, true
}

func pctChange(v []float64, idx, n int) float64 {
	if idx-n < 0 || v[idx-n] == 0 {
		return 0
	}
	return (v[idx]/v[idx-n] - 1) * 100
}

func changeBps(v []float64, idx, n int) float64 {
	if idx-n < 0 {
		return 0
	}
	return (v[idx] - v[idx-n]) * 100
}

func avg(v []float64, idx, n int) float64 {
	if idx-n+1 < 0 {
		return 0
	}
	var sum float64
	for i := idx - n + 1; i <= idx; i++ {
		sum += v[i]
	}
	return sum / float64(n)
}

func highest(v []float64, idx, n int) float64 {
	start := idx - n + 1
	if start < 0 {
		start = 0
	}
	m := v[start]
	for i := start + 1; i <= idx; i++ {
		if v[i] > m {
			m = v[i]
		}
	}
	return m
}

// rsiWilder computes Wilder's RSI. Values are NaN until enough data exists.
func rsiWilder(v []float64, period int) []float64 {
	out := make([]float64, len(v))
	for i := range out {
		out[i] = math.NaN()
	}
	if len(v) <= period {
		return out
	}
	var gainSum, lossSum float64
	for i := 1; i <= period; i++ {
		d := v[i] - v[i-1]
		if d >= 0 {
			gainSum += d
		} else {
			lossSum -= d
		}
	}
	avgGain := gainSum / float64(period)
	avgLoss := lossSum / float64(period)
	out[period] = rsiFrom(avgGain, avgLoss)
	for i := period + 1; i < len(v); i++ {
		d := v[i] - v[i-1]
		gain, loss := 0.0, 0.0
		if d >= 0 {
			gain = d
		} else {
			loss = -d
		}
		avgGain = (avgGain*float64(period-1) + gain) / float64(period)
		avgLoss = (avgLoss*float64(period-1) + loss) / float64(period)
		out[i] = rsiFrom(avgGain, avgLoss)
	}
	return out
}

func rsiFrom(avgGain, avgLoss float64) float64 {
	if avgLoss == 0 {
		if avgGain == 0 {
			return 50
		}
		return 100
	}
	rs := avgGain / avgLoss
	return 100 - 100/(1+rs)
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
