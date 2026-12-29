package web

import (
	"fmt"
	"html"
	"html/template"
	"math"
	"sort"
	"strings"
	"time"
)

type ChartPoint struct {
	Date  time.Time
	Value float64
	Valid bool
}

type ChartSeries struct {
	Name   string
	Color  string
	Points []ChartPoint
}

type Chart struct {
	Title       string
	YLabel      string
	YDecimals   int
	ValueSuffix string
	YMin        *float64
	YMax        *float64
	Series      []ChartSeries
	SVG         template.HTML
}

func (c *Chart) Render() {
	c.SVG = template.HTML(renderSVG(c))
}

func (c *Chart) sortedSeries() []ChartSeries {
	out := make([]ChartSeries, len(c.Series))
	for i, s := range c.Series {
		pts := append([]ChartPoint(nil), s.Points...)
		sort.Slice(pts, func(a, b int) bool { return pts[a].Date.Before(pts[b].Date) })
		s.Points = pts
		out[i] = s
	}
	return out
}

func renderSVG(c *Chart) string {
	series := c.sortedSeries()
	var all []ChartPoint
	var names []string
	for _, s := range series {
		names = append(names, s.Name)
		for _, p := range s.Points {
			if p.Valid {
				all = append(all, p)
			}
		}
	}
	if len(all) == 0 {
		return `<div class="chart-empty">此區間尚無足夠資料</div>`
	}

	const (
		width  = 760.0
		height = 310.0
		left   = 54.0
		right  = 24.0
		top    = 16.0
		bottom = 38.0
		plotW  = width - left - right
		plotH  = height - top - bottom
	)

	var (
		yMin, yMax float64
		fixed      = c.YMin != nil && c.YMax != nil
	)
	if fixed {
		yMin, yMax = *c.YMin, *c.YMax
	} else {
		first := true
		for _, p := range all {
			if first {
				yMin, yMax = p.Value, p.Value
				first = false
				continue
			}
			if p.Value < yMin {
				yMin = p.Value
			}
			if p.Value > yMax {
				yMax = p.Value
			}
		}
		if yMin == yMax {
			pad := math.Abs(yMin) * 0.05
			if pad == 0 {
				pad = 1
			}
			yMin -= pad
			yMax += pad
		}
		pad := (yMax - yMin) * 0.06
		yMin -= pad
		yMax += pad
		yMin, yMax = niceScaleMinMax(yMin, yMax, 4)
	}
	if yMax == yMin {
		yMax = yMin + 1
	}

	xStart, xEnd := all[0].Date, all[0].Date
	for _, p := range all {
		if p.Date.Before(xStart) {
			xStart = p.Date
		}
		if p.Date.After(xEnd) {
			xEnd = p.Date
		}
	}
	if !xEnd.After(xStart) {
		xEnd = xStart.Add(24 * time.Hour)
	}
	xSpan := float64(xEnd.Unix() - xStart.Unix())
	if xSpan <= 0 {
		xSpan = 1
	}
	xOf := func(t time.Time) float64 {
		return left + float64(t.Unix()-xStart.Unix())/xSpan*plotW
	}
	yOf := func(v float64) float64 {
		return top + (yMax-v)/(yMax-yMin)*plotH
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf(`<svg class="chart-svg" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s" preserveAspectRatio="xMidYMid meet" focusable="false">`,
		width, height, html.EscapeString(c.Title)))
	b.WriteString(`<desc>` + html.EscapeString(c.Title+"："+strings.Join(names, "、")) + `</desc>`)
	b.WriteString(`<rect class="chart-bg" x="0" y="0" width="100%" height="100%"/>`)

	// Y grid and labels.
	if fixed {
		step := (yMax - yMin) / 4
		for i := 0; i <= 4; i++ {
			v := yMin + step*float64(i)
			y := yOf(v)
			b.WriteString(fmt.Sprintf(`<line class="chart-grid" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, left, y, left+plotW, y))
			b.WriteString(fmt.Sprintf(`<text class="chart-tick" x="%.1f" y="%.1f" text-anchor="end">%s</text>`, left-9, y+5, formatNumber(v, c.YDecimals)))
		}
	} else {
		step := niceStep(yMax-yMin, 4)
		for i := 0; ; i++ {
			v := yMin + step*float64(i)
			if v > yMax+step*0.001 {
				break
			}
			y := yOf(v)
			b.WriteString(fmt.Sprintf(`<line class="chart-grid" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, left, y, left+plotW, y))
			b.WriteString(fmt.Sprintf(`<text class="chart-tick" x="%.1f" y="%.1f" text-anchor="end">%s</text>`, left-9, y+5, formatNumber(v, c.YDecimals)))
		}
	}

	// Zero baseline when the value range crosses zero.
	if yMin < 0 && yMax > 0 {
		y := yOf(0)
		b.WriteString(fmt.Sprintf(`<line class="chart-zero" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, left, y, left+plotW, y))
	}

	// X grid and labels.
	const xTicks = 5
	for i := 0; i < xTicks; i++ {
		ts := xStart.Add(time.Duration(float64(xEnd.Sub(xStart)) * float64(i) / float64(xTicks-1)))
		x := xOf(ts)
		b.WriteString(fmt.Sprintf(`<line class="chart-grid-x" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, x, top, x, top+plotH))
		label := ts.UTC().Format("01-02")
		if xEnd.Sub(xStart) > 180*24*time.Hour {
			label = ts.UTC().Format("2006-01")
		}
		b.WriteString(fmt.Sprintf(`<text class="chart-tick" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, x, top+plotH+22, label))
	}
	b.WriteString(fmt.Sprintf(`<line class="chart-axis" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, left, top+plotH, left+plotW, top+plotH))
	b.WriteString(fmt.Sprintf(`<line class="chart-axis" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, left, top, left, top+plotH))

	// Series lines and hover targets.
	for _, s := range series {
		var (
			segment strings.Builder
			open    bool
			count   int
		)
		flush := func() {
			if segment.Len() > 0 {
				b.WriteString(fmt.Sprintf(`<polyline class="chart-line" points="%s" style="stroke:%s"/>`, segment.String(), s.Color))
				segment.Reset()
			}
			open = false
		}
		for _, p := range s.Points {
			if !p.Valid {
				flush()
				continue
			}
			x := xOf(p.Date)
			y := yOf(p.Value)
			if !open {
				segment.WriteString(fmt.Sprintf("%.1f,%.1f", x, y))
				open = true
			} else {
				segment.WriteString(fmt.Sprintf(" %.1f,%.1f", x, y))
			}
			count++
			date := p.Date.UTC().Format("2006-01-02")
			value := formatNumber(p.Value, c.YDecimals) + c.ValueSuffix
			b.WriteString(fmt.Sprintf(`<circle class="chart-point" cx="%.1f" cy="%.1f" r="4.5" style="--point-color:%s" data-date="%s" data-series="%s" data-value="%s"><title>%s · %s: %s</title></circle>`,
				x, y, s.Color,
				html.EscapeString(date), html.EscapeString(s.Name), html.EscapeString(value),
				html.EscapeString(date), html.EscapeString(s.Name), html.EscapeString(value)))
		}
		flush()
		if count > 0 {
			// Marker on the last valid point.
			for i := len(s.Points) - 1; i >= 0; i-- {
				if s.Points[i].Valid {
					b.WriteString(fmt.Sprintf(`<circle class="chart-last" cx="%.1f" cy="%.1f" r="4.5" style="fill:%s"/>`, xOf(s.Points[i].Date), yOf(s.Points[i].Value), s.Color))
					break
				}
			}
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func formatNumber(v float64, decimals int) string {
	if decimals < 0 {
		decimals = 0
	}
	return fmt.Sprintf("%.*f", decimals, v)
}

func niceStep(span float64, ticks int) float64 {
	if ticks <= 0 {
		ticks = 4
	}
	if span <= 0 {
		return 1
	}
	raw := span / float64(ticks)
	exp := math.Floor(math.Log10(raw))
	f := raw / math.Pow(10, exp)
	var nf float64
	switch {
	case f <= 1:
		nf = 1
	case f <= 2:
		nf = 2
	case f <= 5:
		nf = 5
	default:
		nf = 10
	}
	return nf * math.Pow(10, exp)
}

func niceScaleMinMax(min, max float64, ticks int) (float64, float64) {
	step := niceStep(max-min, ticks)
	min = math.Floor(min/step) * step
	max = math.Ceil(max/step) * step
	return min, max
}
