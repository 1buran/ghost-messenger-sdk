package bot

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxChartLabels    = 32
	maxChartSeries    = 4
	maxChartTextRunes = 32
	maxChartUnitRunes = 8
	maxChartValue     = 1_000_000
	maxChartJSONBytes = 16384
)

// ChartSeries is one line of a ChartSpec.
type ChartSeries struct {
	// Label is the series name shown in the legend and tooltip.
	Label string `json:"label"`
	// Values are the points matching ChartSpec.Labels.
	Values []float64 `json:"values"`
}

// ChartSpec describes an interactive line chart rendered by ChartHTML.
type ChartSpec struct {
	// Labels are the x-axis category labels, from one to 32 short strings.
	Labels []string `json:"labels"`
	// Series are the plotted lines, from one to four.
	Series []ChartSeries `json:"series"`
	// Unit is appended to the axis and tooltip values, for example "°C".
	Unit string `json:"unit,omitempty"`
}

type chartPayload struct {
	Type   string        `json:"type"`
	Labels []string      `json:"labels"`
	Series []ChartSeries `json:"series"`
	Unit   string        `json:"unit,omitempty"`
}

// ChartHTML validates spec and renders the inert markup of an interactive line
// chart. The core client draws it with its lazily loaded bot SDK; clients
// without that support show the fallback text. A spec accepts 1-32 labels,
// 1-4 series with one value per label, finite values within ±1e6 and short
// text (up to 32 runes per label and 8 per unit); the text is HTML-escaped.
func (b *Bot) ChartHTML(spec ChartSpec) (string, error) {
	if err := validateChart(spec); err != nil {
		return "", fmt.Errorf("failed to render chart: %w", err)
	}

	data, err := json.Marshal(chartPayload{
		Type:   "line",
		Labels: spec.Labels,
		Series: spec.Series,
		Unit:   spec.Unit,
	})
	if err != nil {
		return "", fmt.Errorf("failed to render chart: %w", err)
	}
	if len(data) > maxChartJSONBytes {
		return "", fmt.Errorf("failed to render chart: payload is too large: %d bytes, max %d",
			len(data), maxChartJSONBytes)
	}

	return `<div class="bot-chart" data-chart="` + html.EscapeString(string(data)) +
		`"><span class="bot-slate-200">` + html.EscapeString(chartFallback(spec)) + `</span></div>`, nil
}

func validateChart(spec ChartSpec) error {
	switch {
	case len(spec.Labels) == 0:
		return errors.New("chart has no labels")
	case len(spec.Labels) > maxChartLabels:
		return fmt.Errorf("chart has too many labels: %d, max %d", len(spec.Labels), maxChartLabels)
	case len(spec.Series) == 0:
		return errors.New("chart has no series")
	case len(spec.Series) > maxChartSeries:
		return fmt.Errorf("chart has too many series: %d, max %d", len(spec.Series), maxChartSeries)
	}

	for i, label := range spec.Labels {
		if err := validateChartText(fmt.Sprintf("label %d", i), label, maxChartTextRunes); err != nil {
			return err
		}
	}
	if spec.Unit != "" {
		if err := validateChartText("unit", spec.Unit, maxChartUnitRunes); err != nil {
			return err
		}
	}

	for i, series := range spec.Series {
		if err := validateChartText(fmt.Sprintf("series %d label", i), series.Label, maxChartTextRunes); err != nil {
			return err
		}
		if len(series.Values) != len(spec.Labels) {
			return fmt.Errorf("series %d has %d values, want %d", i, len(series.Values), len(spec.Labels))
		}
		for j, value := range series.Values {
			switch {
			case math.IsNaN(value) || math.IsInf(value, 0):
				return fmt.Errorf("series %d value %d is not finite", i, j)
			case math.Abs(value) > maxChartValue:
				return fmt.Errorf("series %d value %d is too large: %g, max %g",
					i, j, value, float64(maxChartValue))
			}
		}
	}
	return nil
}

func validateChartText(name, value string, maxRunes int) error {
	switch {
	case value == "":
		return fmt.Errorf("%s is empty", name)
	case !utf8.ValidString(value):
		return fmt.Errorf("%s is not valid UTF-8", name)
	case utf8.RuneCountInString(value) > maxRunes:
		return fmt.Errorf("%s is too long: %d runes, max %d", name, utf8.RuneCountInString(value), maxRunes)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return fmt.Errorf("%s contains a control character", name)
		}
	}
	return nil
}

func chartFallback(spec ChartSpec) string {
	names := make([]string, len(spec.Series))
	for i, series := range spec.Series {
		names[i] = series.Label
	}
	span := spec.Labels[0]
	if last := spec.Labels[len(spec.Labels)-1]; len(spec.Labels) > 1 && last != span {
		span += " – " + last
	}
	return strings.Join(names, ", ") + " · " + span
}
