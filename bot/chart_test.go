package bot

import (
	"encoding/json"
	"html"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

var chartAttr = regexp.MustCompile(`data-chart="([^"]*)"`)

type chartTestPayload struct {
	Type   string        `json:"type"`
	Labels []string      `json:"labels"`
	Series []ChartSeries `json:"series"`
	Unit   string        `json:"unit"`
}

func decodeChart(t *testing.T, markup string) chartTestPayload {
	t.Helper()

	match := chartAttr.FindStringSubmatch(markup)
	if match == nil {
		t.Fatalf("❌ ChartHTML() = %q, want a data-chart attribute", markup)
	}
	var payload chartTestPayload
	raw := html.UnescapeString(match[1])
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("❌ data-chart is not valid JSON (%v): %s", err, raw)
	}
	return payload
}

func TestChartHTMLRendersMarkup(t *testing.T) {
	t.Parallel()

	b := new(Bot)
	spec := ChartSpec{
		Labels: []string{"Mon", "Tue", "Wed"},
		Series: []ChartSeries{
			{Label: "High °C", Values: []float64{6, 7, 9}},
			{Label: "Low °C", Values: []float64{2, 1, 3}},
		},
		Unit: "°C",
	}

	got, err := b.ChartHTML(spec)
	if err != nil {
		t.Fatalf("❌ ChartHTML() error = %v, want nil", err)
	}
	if !strings.HasPrefix(got, `<div class="bot-chart" data-chart="`) {
		t.Fatalf("❌ ChartHTML() = %q, want a bot-chart container", got)
	}
	if !strings.HasSuffix(got,
		`"><span class="bot-slate-200">High °C, Low °C · Mon – Wed</span></div>`) {
		t.Fatalf("❌ ChartHTML() = %q, want the fallback text span", got)
	}

	payload := decodeChart(t, got)
	if payload.Type != "line" {
		t.Fatalf("❌ chart type = %q, want line", payload.Type)
	}
	if !reflect.DeepEqual(payload.Labels, spec.Labels) {
		t.Fatalf("❌ chart labels = %v, want %v", payload.Labels, spec.Labels)
	}
	if !reflect.DeepEqual(payload.Series, spec.Series) {
		t.Fatalf("❌ chart series = %v, want %v", payload.Series, spec.Series)
	}
	if payload.Unit != spec.Unit {
		t.Fatalf("❌ chart unit = %q, want %q", payload.Unit, spec.Unit)
	}
}

func TestChartHTMLFallback(t *testing.T) {
	t.Parallel()

	b := new(Bot)
	got, err := b.ChartHTML(ChartSpec{
		Labels: []string{"Now"},
		Series: []ChartSeries{{Label: "Temp", Values: []float64{0}}},
	})
	if err != nil {
		t.Fatalf("❌ ChartHTML() error = %v, want nil", err)
	}
	if !strings.HasSuffix(got, `"><span class="bot-slate-200">Temp · Now</span></div>`) {
		t.Fatalf("❌ ChartHTML() = %q, want the single-label fallback", got)
	}
	if payload := decodeChart(t, got); payload.Unit != "" {
		t.Fatalf("❌ chart unit = %q, want empty", payload.Unit)
	}
}

func TestChartHTMLEscapesContent(t *testing.T) {
	t.Parallel()

	b := new(Bot)
	spec := ChartSpec{
		Labels: []string{`<script>alert(1)</script>`, `a&b "q"`},
		Series: []ChartSeries{{
			Label:  `<b>High & "low"</b>`,
			Values: []float64{1, 2},
		}},
	}

	got, err := b.ChartHTML(spec)
	if err != nil {
		t.Fatalf("❌ ChartHTML() error = %v, want nil", err)
	}
	for _, raw := range []string{"<script>", "<b>", `"High`} {
		if strings.Contains(got, raw) {
			t.Fatalf("❌ ChartHTML() = %q, want no raw %q", got, raw)
		}
	}
	payload := decodeChart(t, got)
	if !reflect.DeepEqual(payload.Labels, spec.Labels) {
		t.Fatalf("❌ chart labels = %v, want %v", payload.Labels, spec.Labels)
	}
	if !reflect.DeepEqual(payload.Series, spec.Series) {
		t.Fatalf("❌ chart series = %v, want %v", payload.Series, spec.Series)
	}
	if !strings.Contains(got, `&lt;b&gt;High &amp; &#34;low&#34;&lt;/b&gt;`) {
		t.Fatalf("❌ ChartHTML() = %q, want the fallback escaped", got)
	}
}

func TestChartHTMLBoundaries(t *testing.T) {
	t.Parallel()

	b := new(Bot)
	labels := make([]string, maxChartLabels)
	for i := range labels {
		labels[i] = strings.Repeat("a", maxChartTextRunes)
	}
	series := make([]ChartSeries, maxChartSeries)
	for i := range series {
		series[i] = ChartSeries{
			Label:  strings.Repeat("s", maxChartTextRunes),
			Values: make([]float64, maxChartLabels),
		}
	}
	if got, err := b.ChartHTML(ChartSpec{
		Labels: labels,
		Series: series,
		Unit:   "°C",
	}); err != nil || got == "" {
		t.Fatalf("❌ ChartHTML() at the limits = %q, %v, want no error", got, err)
	}

	if got, err := b.ChartHTML(ChartSpec{
		Labels: []string{"Now"},
		Series: []ChartSeries{{Label: "Temp", Values: []float64{-12.5}}},
		Unit:   "°C",
	}); err != nil || got == "" {
		t.Fatalf("❌ ChartHTML() with a negative value = %q, %v, want no error", got, err)
	}
}

func TestChartHTMLValidation(t *testing.T) {
	t.Parallel()

	b := new(Bot)
	valid := ChartSpec{
		Labels: []string{"Mon"},
		Series: []ChartSeries{{Label: "High", Values: []float64{1}}},
	}

	tooManyLabels := make([]string, maxChartLabels+1)
	for i := range tooManyLabels {
		tooManyLabels[i] = "d"
	}
	tooManySeries := make([]ChartSeries, maxChartSeries+1)
	for i := range tooManySeries {
		tooManySeries[i] = ChartSeries{Label: "High", Values: []float64{1}}
	}

	cases := []struct {
		name string
		spec ChartSpec
		want string
	}{
		{
			name: "no labels",
			spec: ChartSpec{Series: []ChartSeries{{Label: "High", Values: []float64{1}}}},
			want: "chart has no labels",
		},
		{
			name: "too many labels",
			spec: ChartSpec{Labels: tooManyLabels, Series: []ChartSeries{{Label: "High", Values: make([]float64, len(tooManyLabels))}}},
			want: "chart has too many labels: 33, max 32",
		},
		{
			name: "empty label",
			spec: ChartSpec{Labels: []string{""}, Series: []ChartSeries{{Label: "High", Values: []float64{1}}}},
			want: "label 0 is empty",
		},
		{
			name: "label control character",
			spec: ChartSpec{Labels: []string{"Mon\n"}, Series: []ChartSeries{{Label: "High", Values: []float64{1}}}},
			want: "label 0 contains a control character",
		},
		{
			name: "label invalid utf-8",
			spec: ChartSpec{Labels: []string{string([]byte{0xff})}, Series: []ChartSeries{{Label: "High", Values: []float64{1}}}},
			want: "label 0 is not valid UTF-8",
		},
		{
			name: "label too long",
			spec: ChartSpec{Labels: []string{strings.Repeat("a", maxChartTextRunes+1)}, Series: []ChartSeries{{Label: "High", Values: []float64{1}}}},
			want: "label 0 is too long: 33 runes, max 32",
		},
		{
			name: "no series",
			spec: ChartSpec{Labels: []string{"Mon"}},
			want: "chart has no series",
		},
		{
			name: "too many series",
			spec: ChartSpec{Labels: []string{"Mon"}, Series: tooManySeries},
			want: "chart has too many series: 5, max 4",
		},
		{
			name: "empty series label",
			spec: ChartSpec{Labels: []string{"Mon"}, Series: []ChartSeries{{Values: []float64{1}}}},
			want: "series 0 label is empty",
		},
		{
			name: "series length mismatch",
			spec: ChartSpec{Labels: []string{"Mon"}, Series: []ChartSeries{{Label: "High", Values: []float64{1, 2}}}},
			want: "series 0 has 2 values, want 1",
		},
		{
			name: "nan value",
			spec: ChartSpec{Labels: []string{"Mon"}, Series: []ChartSeries{{Label: "High", Values: []float64{math.NaN()}}}},
			want: "series 0 value 0 is not finite",
		},
		{
			name: "infinite value",
			spec: ChartSpec{Labels: []string{"Mon"}, Series: []ChartSeries{{Label: "High", Values: []float64{math.Inf(1)}}}},
			want: "series 0 value 0 is not finite",
		},
		{
			name: "value too large",
			spec: ChartSpec{Labels: []string{"Mon"}, Series: []ChartSeries{{Label: "High", Values: []float64{maxChartValue + 1}}}},
			want: "series 0 value 0 is too large",
		},
		{
			name: "unit too long",
			spec: ChartSpec{Labels: []string{"Mon"}, Series: []ChartSeries{{Label: "High", Values: []float64{1}}}, Unit: strings.Repeat("u", maxChartUnitRunes+1)},
			want: "unit is too long: 9 runes, max 8",
		},
		{
			name: "unit control character",
			spec: ChartSpec{Labels: []string{"Mon"}, Series: []ChartSeries{{Label: "High", Values: []float64{1}}}, Unit: "\t"},
			want: "unit contains a control character",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := b.ChartHTML(tt.spec)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("❌ ChartHTML() error = %v, want containing %q", err, tt.want)
			}
			if got != "" {
				t.Fatalf("❌ ChartHTML() = %q on error, want empty", got)
			}
		})
	}

	if _, err := b.ChartHTML(valid); err != nil {
		t.Fatalf("❌ ChartHTML(valid) error = %v, want nil", err)
	}
}
