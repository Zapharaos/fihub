package handlers

import (
	"fmt"
	"html"
	"math"
	"strings"
)

const (
	reportGridColor   = "#e4e4e7"
	reportOthersColor = "#a1a1aa"
)

// reportColors are the colors of the categories, in the same order as in the app
var reportColors = []string{"#6366f1", "#10b981", "#f59e0b", "#0ea5e9", "#f43f5e", "#84cc16", "#d946ef"}

// reportSeries is an entry of a chart and of its legend
type reportSeries struct {
	label, color string
	values       []float64
	dashed       bool
}

// chartPlot is the area of a chart: from its left axis to its right edge, with 0 at the bottom of the scale
type chartPlot struct {
	width, height, left, top, bottom, max float64
}

func (p chartPlot) y(value float64) float64 {
	return p.height - p.bottom - value/p.max*(p.height-p.top-p.bottom)
}

// chartScale returns a round step so that about four of them reach highest
func chartScale(highest float64) (step, top float64) {
	if highest <= 0 {
		return 1, 1
	}
	raw := highest / 4
	unit := math.Pow(10, math.Floor(math.Log10(raw)))
	step = 10 * unit
	for _, n := range []float64{1, 2, 2.5, 5} {
		if raw <= n*unit {
			step = n * unit
			break
		}
	}
	return step, math.Ceil(highest/step) * step
}

// newChart draws the axis of a chart and its labels, format giving the ones of the amounts
func newChart(b *strings.Builder, width, height, highest float64, format func(float64) string) chartPlot {
	step, top := chartScale(highest)
	p := chartPlot{width: width, height: height, top: 12, bottom: 26, max: top}
	var ticks []float64
	for i := 0.0; i*step <= top+step/2; i++ {
		ticks = append(ticks, i*step)
		p.left = math.Max(p.left, float64(len([]rune(format(i*step))))*6+12)
	}
	fmt.Fprintf(b, `<svg viewBox="0 0 %.0f %.0f">`, width, height)
	for _, tick := range ticks {
		fmt.Fprintf(b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s"/>`, p.left, width-12, p.y(tick), p.y(tick), reportGridColor)
		chartText(b, p.left-6, p.y(tick)+3, "end", format(tick))
	}
	return p
}

func chartText(b *strings.Builder, x, y float64, anchor, text string) {
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" text-anchor="%s" font-size="10" fill="#52525b">%s</text>`, x, y, anchor, html.EscapeString(text))
}

// barChart stacks the series, one bar per label
func barChart(labels []string, series []reportSeries, format func(float64) string) string {
	var b strings.Builder
	highest := 0.0
	for i := range labels {
		total := 0.0
		for _, s := range series {
			total += math.Max(s.values[i], 0)
		}
		highest = math.Max(highest, total)
	}
	p := newChart(&b, 640, 240, highest, format)
	slot := (p.width - 12 - p.left) / float64(len(labels))
	bar := math.Min(slot*0.6, 32)
	every := (len(labels) + 11) / 12
	for i, label := range labels {
		center, total := p.left+slot*(float64(i)+0.5), 0.0
		for _, s := range series {
			if value := s.values[i]; value > 0 {
				total += value
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, center-bar/2, p.y(total), bar, p.y(total-value)-p.y(total), s.color)
			}
		}
		if i%every == 0 {
			chartText(&b, center, p.height-8, "middle", label)
		}
	}
	return b.String() + "</svg>"
}

// lineChart draws each series from the first of the count days
func lineChart(count int, series []reportSeries, format func(float64) string) string {
	var b strings.Builder
	highest := 0.0
	for _, s := range series {
		for _, value := range s.values {
			highest = math.Max(highest, value)
		}
	}
	p := newChart(&b, 360, 220, highest, format)
	x := func(i int) float64 { return p.left + (p.width-12-p.left)*float64(i)/float64(count-1) }
	for _, s := range series {
		dash, points := "", make([]string, len(s.values))
		if s.dashed {
			dash = ` stroke-dasharray="5 4"`
		}
		for i, value := range s.values {
			points[i] = fmt.Sprintf("%.1f,%.1f", x(i), p.y(math.Max(value, 0)))
		}
		fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="2"%s/>`, strings.Join(points, " "), s.color, dash)
	}
	for i := 0; i < count; i += 6 {
		chartText(&b, x(i), p.height-8, "middle", fmt.Sprint(i+1))
	}
	return b.String() + "</svg>"
}

// donutChart draws the first value of each series, which are percentages: the circle has a circumference of 100
func donutChart(series []reportSeries) string {
	var b strings.Builder
	b.WriteString(`<svg viewBox="0 0 42 42" style="max-width:13rem;margin:auto">`)
	start := 25.0 // the top of the circle
	for _, s := range series {
		fmt.Fprintf(&b, `<circle cx="21" cy="21" r="15.9155" fill="none" stroke-width="4.5" stroke="%s" stroke-dasharray="%.2f %.2f" stroke-dashoffset="%.2f"/>`,
			s.color, s.values[0], 100-s.values[0], start)
		start -= s.values[0]
	}
	return b.String() + "</svg>"
}

// chartFigure is a chart with its title and its legend
func chartFigure(title, svg string, series []reportSeries) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<figure><h2>%s</h2>%s<ul>", html.EscapeString(title), svg)
	for _, s := range series {
		fmt.Fprintf(&b, `<li><i style="background:%s"></i>%s</li>`, s.color, html.EscapeString(s.label))
	}
	return b.String() + "</ul></figure>"
}
