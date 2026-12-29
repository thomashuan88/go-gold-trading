package web

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"go-gold-trading/internal/model"
)

type PageData struct {
	Title       string
	GeneratedAt string
	Latest      *LatestView
	Charts      []Chart
	Strategies  []StrategyView
	ActiveFlags []FlagView
	AllFlags    []FlagView
	Vetoes      []FlagView
	Plan        *PlanView
	Rows        []RowView
	Stats       *model.DBStats
	Days        int
	DayOptions  []DayOption
	NoData      bool
}

type LatestView struct {
	Date            string
	RegimeCode      string
	RegimeLabel     string
	RegimeClass     string
	ActionCode      string
	ActionLabel     string
	ActionClass     string
	DataStatusLabel string
	DataStatusClass string
	Stale           bool
	Cards           []MetricCard
}

type MetricCard struct {
	Label string
	Value string
	Sub   string
}

type StrategyView struct {
	Code        string
	Name        string
	StatusCode  string
	StatusLabel string
	StatusClass string
	Summary     string
	Conditions  []ConditionView
	Note        string
}

type ConditionView struct {
	Label string
	On    bool
}

type FlagView struct {
	Code  string
	Label string
	On    bool
}

type PlanView struct {
	Items []KV
	Note  string
}

type KV struct {
	Label string
	Value string
}

type RowView struct {
	Date            string
	DataStatusLabel string
	RegimeLabel     string
	RegimeClass     string
	ActionLabel     string
	ActionClass     string
	S1Text          string
	S2Branch        string
	S3Phase         string
	Gold            string
	RSI             string
}

type DayOption struct {
	Days   int
	Label  string
	Active bool
}

var regimeLabels = map[string]string{
	"RISK_OFF_STRESS":    "風險趨避壓力",
	"FISCAL_STRESS":      "財政壓力",
	"ENERGY_EVENT_SHOCK": "能源事件衝擊",
	"INFLATION_SHOCK":    "通膨衝擊",
	"POLICY_TIGHTENING":  "政策緊縮",
	"EASING":             "政策寬鬆",
	"NEUTRAL":            "中性",
}

var actionLabels = map[string]string{
	"WAIT":                "觀望",
	"NO_NEW":              "暫停新倉",
	"REDUCE":              "降低部位",
	"S1_LONG":             "策略一：做多訊號",
	"S2_A_REDUCE":         "策略二 A：能源衝擊，減碼",
	"S2_B_LONG":           "策略二 B：避險做多",
	"S2_D_REDUCE":         "策略二 D：官方拋售，減碼",
	"S3_PHASE1_REDUCE":    "策略三第一階段：減碼",
	"S3_PHASE1_CANCELLED": "策略三第一階段：取消設定",
	"S3_PHASE2_LONG":      "策略三第二階段：做多",
	"S3_PHASE2_WAIT":      "策略三第二階段：等待確認",
	"S3_NONE":             "策略三：無設定",
	"S2_C_OVERLAY":        "策略二 C：結構性觀察",
	"NONE":                "無",
}

var s2BranchLabels = map[string]string{
	"A": "A. 能源／通膨衝擊",
	"B": "B. 避險／成長下修",
	"C": "C. 制裁／去美元化",
	"D": "D. 官方拋售",
	"E": "E. 無",
}

var s2BranchShort = map[string]string{
	"A": "A 能源",
	"B": "B 避險",
	"C": "C 去美元化",
	"D": "D 官方拋售",
	"E": "無",
}

var s3PhaseLabels = map[string]string{
	"NONE":   "無",
	"PHASE1": "第一階段",
	"PHASE2": "第二階段",
}

var dataStatusLabels = map[string]string{
	"ok":    "資料正常",
	"stale": "資料過期",
}

var planStrategyLabels = map[string]string{
	"S1_A": "策略一（S1-A）",
	"S2_B": "策略二 B 分支",
	"S3":   "策略三",
}

var flagLabels = map[string]string{
	"DATA_STALE":                 "資料過期",
	"POLICY_EASING":              "政策寬鬆",
	"FED_PIVOT":                  "聯準會轉向",
	"POLICY_TIGHTENING":          "政策緊縮",
	"REAL_YIELD_DOWN":            "實質利率下行",
	"REAL_YIELD_UP":              "實質利率上行",
	"USD_WEAK":                   "美元轉弱",
	"USD_STRONG":                 "美元轉強",
	"OIL_EASING":                 "油價回落",
	"OIL_EASING_QUALITY":         "油價回落（品質確認）",
	"RISK_OFF_STRESS":            "風險趨避壓力",
	"RISK_OFF_FLIGHT":            "避險資金流向",
	"ENERGY_EVENT_SHOCK":         "能源事件衝擊",
	"INFLATION_SHOCK":            "通膨衝擊",
	"FISCAL_STRESS":              "財政壓力",
	"STRESS_EASING":              "壓力緩解",
	"POLICY_RESPONSE":            "政策回應",
	"CROWDING_EXTREME":           "擁擠交易",
	"GOLD_TREND_1":               "金價站上 20 日均線",
	"GOLD_TREND_2":               "金價站上 50 日均線",
	"ETF_FLOW_POSITIVE":          "ETF 資金偏流入",
	"ETF_FLOW_NEGATIVE":          "ETF 資金偏流出",
	"STRUCTURAL_BID":             "結構性買盤",
	"OFFICIAL_SALE":              "官方拋售",
	"SANCTIONS_EVENT":            "制裁事件",
	"SANCTIONS_DE_DOLLARIZATION": "去美元化",
	"FIRST_HIKE_CONTEXT":         "首次升息背景",
	"NO_POLICY_RESPONSE":         "未見政策回應",
	"EVENT_BLACKOUT":             "事件封鎖期",
	"DRAWDOWN_LIMIT":             "回撤限制",
}

var conditionLabels = map[string]string{
	"primary_regime_easing": "主要狀態為寬鬆",
	"fed_pivot":             "聯準會轉向",
	"real_yield_down":       "實質利率下行",
	"gold_trend_1":          "金價站上 20 日均線",
	"macro_count_ge_2":      "宏觀訊號至少 2 項",
	"no_inflation_shock":    "非通膨衝擊",
	"no_policy_tightening":  "非政策緊縮",
	"risk_off_stress":       "風險趨避壓力",
	"risk_off_flight":       "避險資金流向",
	"energy_event_shock":    "能源事件衝擊",
	"official_sale":         "官方拋售",
	"stress":                "壓力狀態",
	"policy_response":       "政策回應",
	"stress_easing":         "壓力緩解",
	"data_ok":               "資料正常",
	"no_veto":               "無否決條件",
	"confirmed":             "連續 2 日確認",
}

var s1ConditionOrder = []string{
	"primary_regime_easing", "fed_pivot", "real_yield_down", "gold_trend_1",
	"macro_count_ge_2", "no_inflation_shock", "no_policy_tightening", "data_ok", "no_veto",
}

var s2ConditionOrder = []string{
	"risk_off_stress", "risk_off_flight", "gold_trend_1", "energy_event_shock",
	"official_sale", "data_ok", "no_veto",
}

var s3ConditionOrder = []string{
	"stress", "policy_response", "stress_easing", "real_yield_down", "gold_trend_1",
	"energy_event_shock", "official_sale", "data_ok", "no_veto",
}

func buildPageData(latest *model.AnalysisRecord, analyses []model.AnalysisRecord, stats *model.DBStats, days int, loc *time.Location) PageData {
	data := PageData{
		Title:       "黃金交易每日儀表板",
		GeneratedAt: time.Now().In(loc).Format("2006-01-02 15:04:05"),
		Days:        days,
		Stats:       stats,
		NoData:      latest == nil,
	}
	for _, d := range []int{90, 180, 365, 730} {
		label := fmt.Sprintf("%d 天", d)
		if d == 730 {
			label = "2 年"
		}
		data.DayOptions = append(data.DayOptions, DayOption{Days: d, Label: label, Active: d == days})
	}
	if latest == nil {
		return data
	}
	data.Latest = buildLatestView(latest)
	data.Strategies = buildStrategies(latest)
	data.ActiveFlags, data.AllFlags = buildFlags(latest)
	data.Vetoes = buildVetoes(latest)
	data.Plan = buildPlan(latest)
	data.Charts = buildCharts(analyses)
	data.Rows = buildRows(analyses)
	return data
}

func buildLatestView(rec *model.AnalysisRecord) *LatestView {
	m := rec.Metrics
	cards := []MetricCard{
		{
			Label: "黃金收盤價",
			Value: metricNum(m, "gold_close", 2),
			Sub:   "美元/盎司｜20 日 " + metricPct(m, "gold_20d_pct", 2),
		},
		{
			Label: "10Y 實質利率",
			Value: metricNum(m, "dfii10", 2) + "%",
			Sub:   "20 日 " + metricBps(m, "dfii10_20d_bps", 1),
		},
		{
			Label: "2Y 殖利率",
			Value: metricNum(m, "dgs2", 2) + "%",
			Sub:   "20 日 " + metricBps(m, "dgs2_20d_bps", 1),
		},
		{
			Label: "美元（廣義）",
			Value: metricPct(m, "usd_20d_pct", 2),
			Sub:   "DTWEXBGS｜20 日變動",
		},
		{
			Label: "WTI 原油",
			Value: metricPct(m, "wti_20d_pct", 2),
			Sub:   "20 日變動",
		},
		{
			Label: "VIX",
			Value: metricNum(m, "vixcls", 2),
			Sub:   "5 日 " + metricPct(m, "vix_5d_pct", 1),
		},
		{
			Label: "高收益債利差",
			Value: metricNum(m, "hy_oas", 2) + "%",
			Sub:   "20 日 " + metricBps(m, "hy_oas_20d_bps", 1),
		},
		{
			Label: "黃金 RSI(14)",
			Value: metricNum(m, "gold_rsi14", 1),
			Sub:   "20 日報酬 " + metricPct(m, "gold_20d_pct", 2),
		},
	}
	return &LatestView{
		Date:            rec.AnalysisDate.Format("2006-01-02"),
		RegimeCode:      rec.PrimaryRegime,
		RegimeLabel:     regimeLabel(rec.PrimaryRegime),
		RegimeClass:     regimeClass(rec.PrimaryRegime),
		ActionCode:      rec.Action,
		ActionLabel:     actionLabel(rec.Action),
		ActionClass:     actionClass(rec.Action),
		DataStatusLabel: dataStatusLabel(rec.DataStatus),
		DataStatusClass: dataStatusClass(rec.DataStatus),
		Stale:           rec.DataStatus != "ok",
		Cards:           cards,
	}
}

func buildStrategies(rec *model.AnalysisRecord) []StrategyView {
	var out []StrategyView
	if s1 := object(rec.Strategies, "s1"); s1 != nil {
		status := stringValue(s1, "status")
		score := floatValue(s1, "score")
		macro := floatValue(s1, "macro_count")
		confirmed := boolValue(s1, "confirmed")
		conds := conditions(s1, s1ConditionOrder)
		conds = append(conds, ConditionView{Label: conditionLabels["confirmed"], On: confirmed})
		out = append(out, StrategyView{
			Code:        "S1",
			Name:        "策略一：升息末端布局",
			StatusCode:  status,
			StatusLabel: actionLabel(status),
			StatusClass: actionClass(status),
			Summary:     fmt.Sprintf("分數 %.0f/6 · 宏觀訊號 %.0f/3 · %s", score, macro, confirmedText(confirmed)),
			Conditions:  conds,
			Note:        "S1-B（首次升息）分支已停用，需獨立驗證。",
		})
	}
	if s2 := object(rec.Strategies, "s2"); s2 != nil {
		status := stringValue(s2, "status")
		branch := stringValue(s2, "branch")
		confirmed := boolValue(s2, "confirmed")
		branches := stringSlice(s2["branches"])
		var labels []string
		for _, b := range branches {
			labels = append(labels, s2BranchShort[b])
		}
		conds := conditions(s2, s2ConditionOrder)
		conds = append(conds, ConditionView{Label: conditionLabels["confirmed"], On: confirmed})
		out = append(out, StrategyView{
			Code:        "S2",
			Name:        "策略二：地緣政治與能源事件",
			StatusCode:  status,
			StatusLabel: actionLabel(status),
			StatusClass: actionClass(status),
			Summary: fmt.Sprintf("主要分支：%s · 全部分支：%s · %s",
				s2BranchLabels[branch], strings.Join(labels, "、"), confirmedText(confirmed)),
			Conditions: conds,
			Note:       "事件偵測可透過 manual_flags 手動覆寫。",
		})
	}
	if s3 := object(rec.Strategies, "s3"); s3 != nil {
		status := stringValue(s3, "status")
		phase := stringValue(s3, "phase")
		score := floatValue(s3, "score")
		phase1Days := floatValue(s3, "phase1_days")
		noPolicy := boolValue(s3, "no_policy_response")
		confirmed := boolValue(s3, "confirmed")
		conds := conditions(s3, s3ConditionOrder)
		conds = append(conds, ConditionView{Label: conditionLabels["confirmed"], On: confirmed})
		out = append(out, StrategyView{
			Code:        "S3",
			Name:        "策略三：財政／信用壓力",
			StatusCode:  status,
			StatusLabel: actionLabel(status),
			StatusClass: actionClass(status),
			Summary: fmt.Sprintf("%s · 分數 %.0f/7 · 壓力天數 %.0f · %s",
				s3PhaseLabels[phase], score, phase1Days, noPolicyText(noPolicy)),
			Conditions: conds,
			Note:       "QE 不是必然；需等待政策回應與壓力緩解確認。",
		})
	}
	return out
}

func buildFlags(rec *model.AnalysisRecord) (active, all []FlagView) {
	keys := make([]string, 0, len(rec.Signals))
	for k := range rec.Signals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		on := boolValue(rec.Signals, k)
		fv := FlagView{Code: k, Label: flagLabel(k), On: on}
		all = append(all, fv)
		if on {
			active = append(active, fv)
		}
	}
	return active, all
}

func buildVetoes(rec *model.AnalysisRecord) []FlagView {
	out := make([]FlagView, 0, len(rec.Vetoes))
	for _, v := range rec.Vetoes {
		out = append(out, FlagView{Code: v, Label: flagLabel(v), On: true})
	}
	return out
}

func buildPlan(rec *model.AnalysisRecord) *PlanView {
	if len(rec.Plan) == 0 {
		return nil
	}
	p := rec.Plan
	strategy := stringValue(p, "strategy")
	items := []KV{
		{Label: "策略", Value: planStrategyLabels[strategy]},
		{Label: "進場參考價", Value: numValue(p, "entry_reference", 2) + " 美元/盎司"},
		{Label: "ATR(14)", Value: numValue(p, "atr14", 2) + " 美元"},
		{Label: "停損價", Value: numValue(p, "stop_price", 2) + " 美元/盎司"},
		{Label: "停損方式", Value: numValue(p, "stop_atr_multiplier", 1) + " × ATR"},
		{Label: "風險預算（全額）", Value: numValue(p, "risk_pct_full", 2) + "% 淨值"},
		{Label: "風險預算（初始）", Value: numValue(p, "risk_pct_initial", 2) + "% 淨值"},
		{Label: "進場比例", Value: numValue(p, "entry_fraction", 2) + "（占計畫部位）"},
		{Label: "名目上限", Value: numValue(p, "max_notional_pct", 2) + "% 淨值"},
		{Label: "計畫名目", Value: numValue(p, "planned_notional_pct", 2) + "% 淨值"},
		{Label: "時間停損", Value: numValue(p, "time_stop_days", 0) + " 個交易日"},
	}
	note := ""
	if boolValue(p, "atr_proxy") {
		note = "ATR 以收盤價代理計算（缺少完整 OHLC）。"
	}
	return &PlanView{Items: items, Note: note}
}

func buildRows(analyses []model.AnalysisRecord) []RowView {
	if len(analyses) == 0 {
		return nil
	}
	start := len(analyses) - 20
	if start < 0 {
		start = 0
	}
	recent := analyses[start:]
	rows := make([]RowView, 0, len(recent))
	for i := len(recent) - 1; i >= 0; i-- {
		rec := recent[i]
		s1Text := fmt.Sprintf("%d", rec.S1Score)
		if rec.S1Eligible {
			s1Text += " ✓"
		}
		rows = append(rows, RowView{
			Date:            rec.AnalysisDate.Format("2006-01-02"),
			DataStatusLabel: dataStatusLabel(rec.DataStatus),
			RegimeLabel:     regimeLabel(rec.PrimaryRegime),
			RegimeClass:     regimeClass(rec.PrimaryRegime),
			ActionLabel:     actionLabel(rec.Action),
			ActionClass:     actionClass(rec.Action),
			S1Text:          s1Text,
			S2Branch:        s2BranchShort[rec.S2Branch],
			S3Phase:         s3PhaseLabels[rec.S3Phase],
			Gold:            metricNum(rec.Metrics, "gold_close", 2),
			RSI:             metricNum(rec.Metrics, "gold_rsi14", 1),
		})
	}
	return rows
}

func buildCharts(analyses []model.AnalysisRecord) []Chart {
	chart1 := Chart{
		Title:       "黃金價格與均線",
		YLabel:      "美元/盎司",
		YDecimals:   0,
		ValueSuffix: " 美元/盎司",
		Series: []ChartSeries{
			seriesFor(analyses, "黃金收盤", "var(--series-gold)", "gold_close"),
			seriesFor(analyses, "20 日均線", "var(--series-blue)", "gold_sma20"),
			seriesFor(analyses, "50 日均線", "var(--series-green)", "gold_sma50"),
		},
	}
	chart1.Render()

	chart2 := Chart{
		Title:       "實質利率與殖利率",
		YLabel:      "%",
		YDecimals:   2,
		ValueSuffix: "%",
		Series: []ChartSeries{
			seriesFor(analyses, "10Y 實質利率", "var(--series-purple)", "dfii10"),
			seriesFor(analyses, "2Y 殖利率", "var(--series-blue)", "dgs2"),
			seriesFor(analyses, "10Y 殖利率", "var(--series-teal)", "dgs10"),
		},
	}
	chart2.Render()

	zero, eight := 0.0, 8.0
	chart3 := Chart{
		Title:     "策略分數",
		YLabel:    "分數",
		YDecimals: 0,
		YMin:      &zero,
		YMax:      &eight,
		Series: []ChartSeries{
			seriesFor(analyses, "S1 分數", "var(--series-gold)", "s1_score"),
			seriesFor(analyses, "S3 分數", "var(--series-red)", "s3_score"),
		},
	}
	chart3.Render()

	chart4 := Chart{
		Title:       "美元與油價動能",
		YLabel:      "20 日變動（%）",
		YDecimals:   1,
		ValueSuffix: "%",
		Series: []ChartSeries{
			seriesFor(analyses, "美元 20 日變動", "var(--series-blue)", "usd_20d_pct"),
			seriesFor(analyses, "WTI 20 日變動", "var(--series-orange)", "wti_20d_pct"),
		},
	}
	chart4.Render()

	return []Chart{chart1, chart2, chart3, chart4}
}

func seriesFor(analyses []model.AnalysisRecord, name, color, key string) ChartSeries {
	pts := make([]ChartPoint, 0, len(analyses))
	for _, rec := range analyses {
		v, ok := metricFloat(rec.Metrics, key)
		pts = append(pts, ChartPoint{Date: rec.AnalysisDate, Value: v, Valid: ok})
	}
	return ChartSeries{Name: name, Color: color, Points: pts}
}

func conditions(strategy map[string]any, order []string) []ConditionView {
	raw := asMap(strategy["conditions"])
	out := make([]ConditionView, 0, len(order))
	for _, key := range order {
		if raw == nil {
			continue
		}
		if _, ok := raw[key]; !ok {
			continue
		}
		out = append(out, ConditionView{Label: conditionLabel(key), On: boolValue(raw, key)})
	}
	return out
}

func metricFloat(m map[string]any, key string) (float64, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func metricNum(m map[string]any, key string, decimals int) string {
	if v, ok := metricFloat(m, key); ok {
		return fmt.Sprintf("%.*f", decimals, v)
	}
	return "—"
}

func metricPct(m map[string]any, key string, decimals int) string {
	if v, ok := metricFloat(m, key); ok {
		return fmt.Sprintf("%+.*f%%", decimals, v)
	}
	return "—"
}

func metricBps(m map[string]any, key string, decimals int) string {
	if v, ok := metricFloat(m, key); ok {
		return fmt.Sprintf("%+.*f bp", decimals, v)
	}
	return "—"
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func object(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	return asMap(m[key])
}

func stringValue(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func boolValue(m map[string]any, key string) bool {
	v, _ := m[key].(bool)
	return v
}

func floatValue(m map[string]any, key string) float64 {
	v, _ := metricFloat(m, key)
	return v
}

func stringSlice(v any) []string {
	raw, _ := v.([]any)
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		if s, ok := r.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func numValue(m map[string]any, key string, decimals int) string {
	if v, ok := metricFloat(m, key); ok {
		return fmt.Sprintf("%.*f", decimals, v)
	}
	return "—"
}

func confirmedText(ok bool) string {
	if ok {
		return "已連續確認"
	}
	return "尚未確認"
}

func noPolicyText(no bool) string {
	if no {
		return "已達 60 日未見政策回應"
	}
	return "未觸發無政策回應限制"
}

func regimeLabel(code string) string {
	if l, ok := regimeLabels[code]; ok {
		return l
	}
	return code
}

func actionLabel(code string) string {
	if l, ok := actionLabels[code]; ok {
		return l
	}
	return code
}

func flagLabel(code string) string {
	if l, ok := flagLabels[code]; ok {
		return l
	}
	return code
}

func conditionLabel(code string) string {
	if l, ok := conditionLabels[code]; ok {
		return l
	}
	return flagLabel(code)
}

func regimeClass(code string) string {
	switch code {
	case "EASING":
		return "badge-good"
	case "RISK_OFF_STRESS":
		return "badge-bad"
	case "NEUTRAL":
		return "badge-neutral"
	default:
		return "badge-warn"
	}
}

func actionClass(code string) string {
	switch {
	case strings.Contains(code, "LONG"):
		return "badge-good"
	case strings.Contains(code, "REDUCE"), strings.Contains(code, "CANCELLED"):
		return "badge-bad"
	case code == "NO_NEW":
		return "badge-warn"
	case strings.Contains(code, "OVERLAY"):
		return "badge-info"
	default:
		return "badge-neutral"
	}
}

func dataStatusLabel(code string) string {
	if l, ok := dataStatusLabels[code]; ok {
		return l
	}
	return code
}

func dataStatusClass(code string) string {
	if code == "ok" {
		return "badge-good"
	}
	return "badge-warn"
}
