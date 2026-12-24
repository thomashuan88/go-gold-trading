package analyze

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"go-gold-trading/internal/model"
)

const (
	requiredObs    = 60 // need 61 observations (index 60) for the 60-period DFF change
	cotLookback    = 156
	cotStaleDays   = 14
	monthlyStale   = 62 * 24 * time.Hour
	dailyStaleDays = 3
)

var requiredCodes = []string{
	"GOLD", "DGS2", "DGS10", "DFII10", "T10YIE", "DFF",
	"DTWEXBGS", "WTI", "VIXCLS", "BAMLH0A0HYM2", "THREEFYTP10",
}

type baseFlags struct {
	s1  bool
	s2b bool
	s3  bool
}

// Build computes v2 analyses for every gold trading day that has enough
// history. The rules mirror skills-v2.md.
func Build(series map[string]*model.SeriesData, manual map[time.Time]map[string]model.ManualFlag) ([]model.Analysis, error) {
	for _, code := range requiredCodes {
		s := series[code]
		if s == nil || len(s.Values) == 0 {
			return nil, fmt.Errorf("missing required P0 series %s", code)
		}
	}

	gold := series["GOLD"]
	rsi := rsiWilder(gold.Values, 14)
	atr, atrProxy := atrSeries(gold, series["GOLD_HIGH"], series["GOLD_LOW"], 14)

	out := make([]model.Analysis, 0, len(gold.Dates))
	var prev baseFlags
	stressNoResponseDays := 0

	for gi, t := range gold.Dates {
		idx := make(map[string]int, len(requiredCodes))
		historyOK := true
		for _, code := range requiredCodes {
			i, ok := asOf(series[code], t)
			if !ok || i < requiredObs {
				historyOK = false
				break
			}
			idx[code] = i
		}
		if !historyOK {
			prev = baseFlags{}
			stressNoResponseDays = 0
			continue
		}
		dffPastIdx, ok := asOf(series["DFF"], t.AddDate(0, 0, -60))
		if !ok {
			prev = baseFlags{}
			stressNoResponseDays = 0
			continue
		}

		dataStale := false
		for _, code := range requiredCodes {
			if !freshDaily(series[code].Dates[idx[code]], t) {
				dataStale = true
				break
			}
		}

		g := gold.Values
		goldClose := g[gi]
		gold20d := pctChange(g, gi, 20)
		sma20 := avg(g, gi, 20)
		sma50 := avg(g, gi, 50)
		rsiNow := rsi[gi]
		atrNow := atr[gi]

		dgs2 := series["DGS2"]
		iDGS2 := idx["DGS2"]
		dgs2Now := dgs2.Values[iDGS2]
		d2y20 := changeBps(dgs2.Values, iDGS2, 20)
		d2y5 := changeBps(dgs2.Values, iDGS2, 5)

		dgs10 := series["DGS10"]
		iDGS10 := idx["DGS10"]
		dgs10Now := dgs10.Values[iDGS10]
		d10y20 := changeBps(dgs10.Values, iDGS10, 20)

		dfii := series["DFII10"]
		iDFII := idx["DFII10"]
		dfiiNow := dfii.Values[iDFII]
		real20 := changeBps(dfii.Values, iDFII, 20)
		real5 := changeBps(dfii.Values, iDFII, 5)

		be := series["T10YIE"]
		iBE := idx["T10YIE"]
		beNow := be.Values[iBE]
		be20 := changeBps(be.Values, iBE, 20)
		be5 := changeBps(be.Values, iBE, 5)

		dff := series["DFF"]
		idff := idx["DFF"]
		dffNow := dff.Values[idff]
		dff60 := dffNow - dff.Values[dffPastIdx]

		usd := series["DTWEXBGS"]
		iUSD := idx["DTWEXBGS"]
		usdNow := usd.Values[iUSD]
		usd20 := pctChange(usd.Values, iUSD, 20)

		wti := series["WTI"]
		iWTI := idx["WTI"]
		wtiNow := wti.Values[iWTI]
		wti20 := pctChange(wti.Values, iWTI, 20)
		wti5 := pctChange(wti.Values, iWTI, 5)
		wtiHigh20 := highest(wti.Values, iWTI, 20)
		wtiOffHigh := (wtiNow/wtiHigh20 - 1) * 100

		vix := series["VIXCLS"]
		iVIX := idx["VIXCLS"]
		vixNow := vix.Values[iVIX]
		vix5 := pctChange(vix.Values, iVIX, 5)

		hy := series["BAMLH0A0HYM2"]
		iHY := idx["BAMLH0A0HYM2"]
		hyNow := hy.Values[iHY]
		hy20 := changeBps(hy.Values, iHY, 20)
		hy5 := changeBps(hy.Values, iHY, 5)

		tp := series["THREEFYTP10"]
		iTP := idx["THREEFYTP10"]
		tpNow := tp.Values[iTP]
		tp20 := changeBps(tp.Values, iTP, 20)

		curve := dgs10Now - dgs2Now
		curve20 := d10y20 - d2y20

		// Optional data.
		cotPct := cotPercentile(series["COT_NET"], t)
		var cotOI float64
		cotOIAvailable := false
		if s, ok := optionalWeekly(series["COT_OI"], t); ok {
			cotOI = s
			cotOIAvailable = true
		}
		etfAvailable := false
		etfPositive := false
		etfNegative := false
		gld20d := 0.0
		{
			s := series["GLD"]
			if i, ok := optionalDaily(s, t); ok && i >= 20 {
				gld20d = pctChange(s.Values, i, 20)
				etfAvailable = true
				etfPositive = gld20d > 0
				etfNegative = gld20d < 0
			}
		}
		m2, hasM2 := optionalMonthly(series["M2SL"], t)
		silver, hasSilver := optionalDailyValue(series["SILVER"], t)
		spx, hasSPX := optionalDailyValue(series["SPX"], t)

		// Manual flags for this analysis date.
		manualOut := map[string]any{}
		manualTrue := map[string]bool{}
		for flag, mf := range manual[t] {
			manualOut[flag] = map[string]any{"value": mf.Value, "note": mf.Note}
			if mf.Value {
				manualTrue[flag] = true
			}
		}

		// ---- v2 flags ----------------------------------------------------
		policyEasing := d2y20 <= -10 || dff60 <= -0.25
		policyTightening := d2y20 >= 10 && real20 >= 5
		realYieldDown := real20 <= -10
		realYieldUp := real20 >= 10
		usdWeak := usd20 <= -0.5
		usdStrong := usd20 >= 0.5
		oilEasing := wtiOffHigh <= -5
		riskOffStress := hyNow >= 5.0 || hy20 >= 50 || vixNow >= 30
		riskOffFlight := (vix5 >= 20 || hy5 >= 30) && d2y5 <= -5 && real5 <= -5
		energyEventShock := wti5 >= 8 && be5 >= 8 && d2y5 >= 5
		inflationShock := wti20 >= 10 && be20 >= 10
		fiscalStress := tp20 >= 15 || (d10y20 >= 15 && curve20 >= 20)
		stressEasing := hy20 <= -30 || vix5 <= -20 || tp20 <= -10
		crowding := rsiNow >= 75 || gold20d >= 12 || (cotPct != nil && *cotPct >= 90)
		goldTrend1 := goldClose > sma20
		goldTrend2 := goldClose > sma50
		oilEasingQuality := oilEasing && !riskOffStress

		// Merge manual overlays (additive: manual true => final true).
		riskOffFlight = riskOffFlight || manualTrue["RISK_OFF_FLIGHT"]
		energyEventShock = energyEventShock || manualTrue["ENERGY_EVENT_SHOCK"]
		policyResponse := policyEasing || manualTrue["POLICY_RESPONSE"]
		officialSale := manualTrue["OFFICIAL_SALE"]
		structuralBid := manualTrue["STRUCTURAL_BID"]
		sanctionsEvent := manualTrue["SANCTIONS_EVENT"]
		sanctionsDeDollarization := manualTrue["SANCTIONS_DE_DOLLARIZATION"] || (sanctionsEvent && structuralBid)
		firstHikeContext := manualTrue["FIRST_HIKE_CONTEXT"]
		eventBlackout := manualTrue["EVENT_BLACKOUT"]
		drawdownLimit := manualTrue["DRAWDOWN_LIMIT"]

		stress := fiscalStress || riskOffStress
		if stress && !policyResponse {
			stressNoResponseDays++
		} else {
			stressNoResponseDays = 0
		}
		noPolicyResponse := stress && !policyResponse && stressNoResponseDays >= 60

		primaryRegime := "NEUTRAL"
		switch {
		case riskOffStress:
			primaryRegime = "RISK_OFF_STRESS"
		case fiscalStress:
			primaryRegime = "FISCAL_STRESS"
		case energyEventShock:
			primaryRegime = "ENERGY_EVENT_SHOCK"
		case inflationShock:
			primaryRegime = "INFLATION_SHOCK"
		case policyTightening:
			primaryRegime = "POLICY_TIGHTENING"
		case policyEasing:
			primaryRegime = "EASING"
		}

		regimeFlags := make([]string, 0, 7)
		for _, f := range []struct {
			name string
			on   bool
		}{
			{"RISK_OFF_STRESS", riskOffStress},
			{"FISCAL_STRESS", fiscalStress},
			{"ENERGY_EVENT_SHOCK", energyEventShock},
			{"INFLATION_SHOCK", inflationShock},
			{"POLICY_TIGHTENING", policyTightening},
			{"POLICY_EASING", policyEasing},
			{"RISK_OFF_FLIGHT", riskOffFlight},
		} {
			if f.on {
				regimeFlags = append(regimeFlags, f.name)
			}
		}

		vetoes := make([]string, 0, 8)
		for _, v := range []struct {
			name string
			on   bool
		}{
			{"DATA_STALE", dataStale},
			{"RISK_OFF_STRESS", riskOffStress},
			{"ENERGY_EVENT_SHOCK", energyEventShock},
			{"OFFICIAL_SALE", officialSale},
			{"CROWDING_EXTREME", crowding},
			{"EVENT_BLACKOUT", eventBlackout},
			{"DRAWDOWN_LIMIT", drawdownLimit},
			{"NO_POLICY_RESPONSE", noPolicyResponse},
		} {
			if v.on {
				vetoes = append(vetoes, v.name)
			}
		}

		macroCount := b2i(policyEasing) + b2i(oilEasingQuality) + b2i(usdWeak)
		s1Score := 2*b2i(policyEasing) + b2i(oilEasingQuality) + b2i(usdWeak) + b2i(realYieldDown) + b2i(goldTrend1)
		s3Score := 2*b2i(stress) + 2*b2i(policyResponse) + b2i(realYieldDown) + b2i(goldTrend1) + b2i(etfPositive)

		dataOK := !dataStale
		s1Base := primaryRegime == "EASING" && policyEasing && realYieldDown && goldTrend1 &&
			macroCount >= 2 && !inflationShock && !policyTightening && dataOK
		s2BBase := riskOffStress && riskOffFlight && goldTrend1 &&
			!energyEventShock && !officialSale && dataOK
		s3Base := stress && policyResponse && stressEasing && realYieldDown && goldTrend1 &&
			!energyEventShock && !officialSale && dataOK

		s1Confirmed := s1Base && prev.s1
		s2BConfirmed := s2BBase && prev.s2b
		s3Confirmed := s3Base && prev.s3

		s1Eligible := s1Confirmed && !dataStale && !drawdownLimit && !eventBlackout && !crowding &&
			!riskOffStress && !energyEventShock && !officialSale
		s2BEligible := s2BConfirmed && !dataStale && !drawdownLimit && !eventBlackout && !crowding
		s3Eligible := s3Confirmed && !dataStale && !drawdownLimit && !eventBlackout && !crowding

		s3Phase := "NONE"
		if stress {
			if policyResponse && stressEasing {
				s3Phase = "PHASE2"
			} else {
				s3Phase = "PHASE1"
			}
		}

		action := decideAction(decisionInput{
			dataStale:        dataStale,
			drawdownLimit:    drawdownLimit,
			energyEventShock: energyEventShock,
			officialSale:     officialSale,
			riskOffStress:    riskOffStress,
			fiscalStress:     fiscalStress,
			eventBlackout:    eventBlackout,
			crowding:         crowding,
			inflationShock:   inflationShock,
			policyTightening: policyTightening,
			policyEasing:     policyEasing,
			s1Eligible:       s1Eligible,
			s2BEligible:      s2BEligible,
			s3Eligible:       s3Eligible,
			s3Phase:          s3Phase,
		})

		s2Branch := "E"
		switch {
		case energyEventShock:
			s2Branch = "A"
		case officialSale:
			s2Branch = "D"
		case riskOffFlight:
			s2Branch = "B"
		case sanctionsDeDollarization:
			s2Branch = "C"
		}
		s2Branches := make([]string, 0, 5)
		if energyEventShock {
			s2Branches = append(s2Branches, "A")
		}
		if riskOffFlight {
			s2Branches = append(s2Branches, "B")
		}
		if sanctionsDeDollarization {
			s2Branches = append(s2Branches, "C")
		}
		if officialSale {
			s2Branches = append(s2Branches, "D")
		}
		if len(s2Branches) == 0 {
			s2Branches = append(s2Branches, "E")
		}

		plan := buildPlan(action, goldClose, atrNow, atrProxy)
		v2Signals := map[string]any{
			"DATA_STALE":                 dataStale,
			"POLICY_EASING":              policyEasing,
			"FED_PIVOT":                  policyEasing,
			"POLICY_TIGHTENING":          policyTightening,
			"REAL_YIELD_DOWN":            realYieldDown,
			"REAL_YIELD_UP":              realYieldUp,
			"USD_WEAK":                   usdWeak,
			"USD_STRONG":                 usdStrong,
			"OIL_EASING":                 oilEasing,
			"OIL_EASING_QUALITY":         oilEasingQuality,
			"RISK_OFF_STRESS":            riskOffStress,
			"RISK_OFF_FLIGHT":            riskOffFlight,
			"ENERGY_EVENT_SHOCK":         energyEventShock,
			"INFLATION_SHOCK":            inflationShock,
			"FISCAL_STRESS":              fiscalStress,
			"STRESS_EASING":              stressEasing,
			"POLICY_RESPONSE":            policyResponse,
			"CROWDING_EXTREME":           crowding,
			"GOLD_TREND_1":               goldTrend1,
			"GOLD_TREND_2":               goldTrend2,
			"ETF_FLOW_POSITIVE":          etfPositive,
			"ETF_FLOW_NEGATIVE":          etfNegative,
			"STRUCTURAL_BID":             structuralBid,
			"OFFICIAL_SALE":              officialSale,
			"SANCTIONS_EVENT":            sanctionsEvent,
			"SANCTIONS_DE_DOLLARIZATION": sanctionsDeDollarization,
			"FIRST_HIKE_CONTEXT":         firstHikeContext,
			"NO_POLICY_RESPONSE":         noPolicyResponse,
			"EVENT_BLACKOUT":             eventBlackout,
			"DRAWDOWN_LIMIT":             drawdownLimit,
		}

		strategies := map[string]any{
			"s1": map[string]any{
				"eligible":    s1Eligible,
				"score":       s1Score,
				"macro_count": macroCount,
				"base":        s1Base,
				"confirmed":   s1Confirmed,
				"conditions": map[string]any{
					"primary_regime_easing": primaryRegime == "EASING",
					"fed_pivot":             policyEasing,
					"real_yield_down":       realYieldDown,
					"gold_trend_1":          goldTrend1,
					"macro_count_ge_2":      macroCount >= 2,
					"no_inflation_shock":    !inflationShock,
					"no_policy_tightening":  !policyTightening,
					"data_ok":               dataOK,
					"no_veto":               !(drawdownLimit || eventBlackout || crowding || riskOffStress || energyEventShock || officialSale),
				},
				"status": statusFor(s1Eligible, "S1_LONG", "WAIT"),
			},
			"s1b": map[string]any{
				"enabled": false,
				"note":    "research branch; disabled in v2.0 (requires independent out-of-sample validation)",
			},
			"s2": map[string]any{
				"eligible":  s2BEligible,
				"branch":    s2Branch,
				"branches":  s2Branches,
				"confirmed": s2BConfirmed,
				"conditions": map[string]any{
					"risk_off_stress":    riskOffStress,
					"risk_off_flight":    riskOffFlight,
					"gold_trend_1":       goldTrend1,
					"energy_event_shock": energyEventShock,
					"official_sale":      officialSale,
					"data_ok":            dataOK,
					"no_veto":            !(drawdownLimit || eventBlackout || crowding),
				},
				"status": s2Status(energyEventShock, officialSale, s2BEligible, sanctionsDeDollarization),
			},
			"s3": map[string]any{
				"phase":              s3Phase,
				"eligible":           s3Eligible,
				"score":              s3Score,
				"base":               s3Base,
				"confirmed":          s3Confirmed,
				"phase1_days":        stressNoResponseDays,
				"no_policy_response": noPolicyResponse,
				"conditions": map[string]any{
					"stress":             stress,
					"policy_response":    policyResponse,
					"stress_easing":      stressEasing,
					"real_yield_down":    realYieldDown,
					"gold_trend_1":       goldTrend1,
					"energy_event_shock": energyEventShock,
					"official_sale":      officialSale,
					"data_ok":            dataOK,
					"no_veto":            !(drawdownLimit || eventBlackout || crowding),
				},
				"status": s3Status(s3Eligible, s3Phase, noPolicyResponse),
			},
		}

		metrics := map[string]any{
			"gold_close":              round(goldClose, 4),
			"gold_atr14":              round(atrNow, 4),
			"atr_proxy":               atrProxy,
			"gold_rsi14":              round(rsiNow, 4),
			"gold_sma20":              round(sma20, 4),
			"gold_sma50":              round(sma50, 4),
			"gold_20d_pct":            round(gold20d, 4),
			"dgs2":                    round(dgs2Now, 4),
			"dgs2_20d_bps":            round(d2y20, 2),
			"dgs2_5d_bps":             round(d2y5, 2),
			"dgs10":                   round(dgs10Now, 4),
			"dgs10_20d_bps":           round(d10y20, 2),
			"dfii10":                  round(dfiiNow, 4),
			"dfii10_20d_bps":          round(real20, 2),
			"dfii10_5d_bps":           round(real5, 2),
			"t10yie":                  round(beNow, 4),
			"t10yie_20d_bps":          round(be20, 2),
			"t10yie_5d_bps":           round(be5, 2),
			"dff":                     round(dffNow, 4),
			"dff_60d_pp":              round(dff60, 4),
			"dtwexbgs":                round(usdNow, 4),
			"usd_20d_pct":             round(usd20, 4),
			"wti":                     round(wtiNow, 4),
			"wti_20d_pct":             round(wti20, 4),
			"wti_5d_pct":              round(wti5, 4),
			"wti_off_high_20d_pct":    round(wtiOffHigh, 4),
			"vixcls":                  round(vixNow, 4),
			"vix_5d_pct":              round(vix5, 4),
			"hy_oas":                  round(hyNow, 4),
			"hy_oas_20d_bps":          round(hy20, 2),
			"hy_oas_5d_bps":           round(hy5, 2),
			"term_premium_10y":        round(tpNow, 4),
			"term_premium_20d_bps":    round(tp20, 2),
			"curve_10y_2y":            round(curve, 4),
			"curve_20d_bps":           round(curve20, 2),
			"cot_available":           cotPct != nil,
			"etf_proxy_available":     etfAvailable,
			"gld_20d_pct":             round(gld20d, 4),
			"s1_score":                s1Score,
			"s3_score":                s3Score,
			"stress_no_response_days": stressNoResponseDays,
		}
		if cotPct != nil {
			metrics["cot_net_percentile"] = round(*cotPct, 2)
		}
		if cotOIAvailable {
			metrics["cot_oi"] = round(cotOI, 2)
		}
		if hasM2 {
			metrics["m2sl"] = round(m2, 4)
			if m2 > 0 {
				putFloat(metrics, "gold_m2_ratio", goldClose/m2)
			}
		}
		if hasSilver {
			metrics["silver"] = round(silver, 4)
			if silver > 0 {
				putFloat(metrics, "gold_silver_ratio", goldClose/silver)
			}
		}
		if hasSPX {
			metrics["spx"] = round(spx, 4)
			if spx > 0 {
				putFloat(metrics, "gold_spx_ratio", goldClose/spx)
			}
		}
		if wtiNow > 0 {
			putFloat(metrics, "gold_oil_ratio", goldClose/wtiNow)
		}

		dataStatus := "ok"
		if dataStale {
			dataStatus = "stale"
		}
		summary := fmt.Sprintf("action=%s primary=%s data=%s gold=%.2f rsi=%.1f s1_eligible=%t s1_score=%d macro=%d/3 s2_branch=%s s3_phase=%s vetoes=[%s]",
			action, primaryRegime, dataStatus, goldClose, rsiNow, s1Eligible, s1Score, macroCount, s2Branch, s3Phase, strings.Join(vetoes, ","))

		out = append(out, model.Analysis{
			AnalysisDate:  t,
			DataStatus:    dataStatus,
			PrimaryRegime: primaryRegime,
			Action:        action,
			S1Eligible:    s1Eligible,
			S1Score:       s1Score,
			S2Branch:      s2Branch,
			S3Phase:       s3Phase,
			RegimeFlags:   regimeFlags,
			Signals:       v2Signals,
			Strategies:    strategies,
			Vetoes:        vetoes,
			Metrics:       metrics,
			ManualFlags:   manualOut,
			Plan:          plan,
			Summary:       summary,
		})

		prev = baseFlags{s1: s1Base, s2b: s2BBase, s3: s3Base}
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("not enough history to build any v2 analysis (need %d observations per P0 series)", requiredObs+1)
	}
	return out, nil
}

type decisionInput struct {
	dataStale        bool
	drawdownLimit    bool
	energyEventShock bool
	officialSale     bool
	riskOffStress    bool
	fiscalStress     bool
	eventBlackout    bool
	crowding         bool
	inflationShock   bool
	policyTightening bool
	policyEasing     bool
	s1Eligible       bool
	s2BEligible      bool
	s3Eligible       bool
	s3Phase          string
}

func decideAction(d decisionInput) string {
	switch {
	case d.dataStale:
		return "WAIT"
	case d.drawdownLimit:
		return "REDUCE"
	case d.energyEventShock:
		return "S2_A_REDUCE"
	case d.officialSale:
		return "S2_D_REDUCE"
	case d.riskOffStress || d.fiscalStress:
		if d.s3Eligible {
			return "S3_PHASE2_LONG"
		}
		if d.riskOffStress && d.s2BEligible {
			return "S2_B_LONG"
		}
		if d.s3Phase == "PHASE2" {
			return "S3_PHASE2_WAIT"
		}
		return "S3_PHASE1_REDUCE"
	case d.eventBlackout:
		return "NO_NEW"
	case d.crowding:
		return "NO_NEW"
	case d.inflationShock || d.policyTightening:
		return "WAIT"
	case d.policyEasing && d.s1Eligible:
		return "S1_LONG"
	default:
		return "WAIT"
	}
}

func statusFor(ok bool, yes, no string) string {
	if ok {
		return yes
	}
	return no
}

func s2Status(energyEventShock, officialSale, s2BEligible, sanctionsDeDollarization bool) string {
	switch {
	case energyEventShock:
		return "S2_A_REDUCE"
	case officialSale:
		return "S2_D_REDUCE"
	case s2BEligible:
		return "S2_B_LONG"
	case sanctionsDeDollarization:
		return "S2_C_OVERLAY"
	default:
		return "WAIT"
	}
}

func s3Status(s3Eligible bool, phase string, noPolicyResponse bool) string {
	switch {
	case s3Eligible:
		return "S3_PHASE2_LONG"
	case phase == "PHASE1" && noPolicyResponse:
		return "S3_PHASE1_CANCELLED"
	case phase == "PHASE1":
		return "S3_PHASE1_REDUCE"
	case phase == "PHASE2":
		return "S3_PHASE2_WAIT"
	default:
		return "S3_NONE"
	}
}

func buildPlan(action string, goldClose, atr float64, atrProxy bool) map[string]any {
	var (
		strategy      string
		stopMult      float64
		riskFull      float64
		entryFraction float64
		timeStop      int
	)
	switch action {
	case "S1_LONG":
		strategy, stopMult, riskFull, entryFraction, timeStop = "S1_A", 2.0, 0.5, 0.5, 60
	case "S2_B_LONG":
		strategy, stopMult, riskFull, entryFraction, timeStop = "S2_B", 2.5, 0.25, 1.0, 20
	case "S3_PHASE2_LONG":
		strategy, stopMult, riskFull, entryFraction, timeStop = "S3", 2.5, 0.5, 0.25, 120
	default:
		return nil
	}
	if math.IsNaN(atr) || math.IsInf(atr, 0) || atr <= 0 || goldClose <= 0 {
		return nil
	}
	stopPrice := goldClose - stopMult*atr
	if stopPrice <= 0 {
		return nil
	}
	stopPct := (goldClose - stopPrice) / goldClose
	plannedNotional := math.Min(riskFull/stopPct, 5.0)
	return map[string]any{
		"strategy":             strategy,
		"entry_reference":      round(goldClose, 2),
		"atr14":                round(atr, 2),
		"atr_proxy":            atrProxy,
		"stop_atr_multiplier":  stopMult,
		"stop_price":           round(stopPrice, 2),
		"risk_pct_full":        riskFull,
		"entry_fraction":       entryFraction,
		"risk_pct_initial":     round(riskFull*entryFraction, 4),
		"max_notional_pct":     5.0,
		"planned_notional_pct": round(plannedNotional, 2),
		"time_stop_days":       timeStop,
	}
}

func asOf(s *model.SeriesData, t time.Time) (int, bool) {
	if s == nil || len(s.Dates) == 0 {
		return -1, false
	}
	i := sort.Search(len(s.Dates), func(i int) bool { return s.Dates[i].After(t) }) - 1
	if i < 0 {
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

func aligned(a, b, c *model.SeriesData) bool {
	if a == nil || b == nil || c == nil {
		return false
	}
	if len(a.Dates) != len(b.Dates) || len(a.Dates) != len(c.Dates) {
		return false
	}
	for i := range a.Dates {
		if !a.Dates[i].Equal(b.Dates[i]) || !a.Dates[i].Equal(c.Dates[i]) {
			return false
		}
	}
	return true
}

// atrSeries computes ATR14. When the high/low series are aligned with gold it
// uses true range; otherwise it falls back to close-to-close range and reports
// proxy=true.
func atrSeries(gold, high, low *model.SeriesData, period int) ([]float64, bool) {
	out := make([]float64, len(gold.Values))
	for i := range out {
		out[i] = math.NaN()
	}
	useOHLC := aligned(gold, high, low)
	tr := make([]float64, len(gold.Values))
	for i := 0; i < len(gold.Values); i++ {
		if useOHLC {
			if i == 0 {
				tr[i] = high.Values[i] - low.Values[i]
			} else {
				prevClose := gold.Values[i-1]
				tr[i] = math.Max(high.Values[i]-low.Values[i],
					math.Max(math.Abs(high.Values[i]-prevClose), math.Abs(low.Values[i]-prevClose)))
			}
		} else if i > 0 {
			tr[i] = math.Abs(gold.Values[i] - gold.Values[i-1])
		}
	}
	if len(gold.Values) <= period {
		return out, !useOHLC
	}
	var sum float64
	for i := 1; i <= period; i++ {
		sum += tr[i]
	}
	out[period] = sum / float64(period)
	for i := period + 1; i < len(gold.Values); i++ {
		out[i] = (out[i-1]*float64(period-1) + tr[i]) / float64(period)
	}
	return out, !useOHLC
}

func freshDaily(last, t time.Time) bool {
	if !last.Before(t) {
		return true
	}
	count := 0
	for d := last.AddDate(0, 0, 1); !d.After(t); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			count++
			if count > dailyStaleDays {
				return false
			}
		}
	}
	return true
}

func optionalDaily(s *model.SeriesData, t time.Time) (int, bool) {
	i, ok := asOf(s, t)
	if !ok || !freshDaily(s.Dates[i], t) {
		return -1, false
	}
	return i, true
}

func optionalDailyValue(s *model.SeriesData, t time.Time) (float64, bool) {
	i, ok := optionalDaily(s, t)
	if !ok {
		return 0, false
	}
	return s.Values[i], true
}

func optionalMonthly(s *model.SeriesData, t time.Time) (float64, bool) {
	i, ok := asOf(s, t)
	if !ok || t.Sub(s.Dates[i]) > monthlyStale {
		return 0, false
	}
	return s.Values[i], true
}

func optionalWeekly(s *model.SeriesData, t time.Time) (float64, bool) {
	i, ok := asOf(s, t)
	if !ok || t.Sub(s.Dates[i]) > cotStaleDays*24*time.Hour {
		return 0, false
	}
	return s.Values[i], true
}

func cotPercentile(s *model.SeriesData, t time.Time) *float64 {
	i, ok := asOf(s, t)
	if !ok || t.Sub(s.Dates[i]) > cotStaleDays*24*time.Hour {
		return nil
	}
	if i+1 < cotLookback {
		return nil
	}
	window := s.Values[i-cotLookback+1 : i+1]
	current := s.Values[i]
	count := 0
	for _, v := range window {
		if v <= current {
			count++
		}
	}
	p := float64(count) / float64(cotLookback) * 100
	return &p
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func putFloat(m map[string]any, key string, v float64) {
	if !math.IsNaN(v) && !math.IsInf(v, 0) {
		m[key] = round(v, 4)
	}
}
