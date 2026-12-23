package search

import (
	"strings"
	"testing"
)

func TestLinkedExample(t *testing.T) {
	const prose = "Apply filters with `ChartBuilder` or `RenderChart`."
	const call = "err := plot.RenderChart(rows)"
	const intro = "# Plots\n```go\n" + call + "\n```\n"
	const filters = "## Filters\n" + prose + "\n"
	for _, body := range []string{intro + filters, filters + intro, strings.ReplaceAll(intro, "```", "~~~~") + filters} {
		if name, line := LinkedExample(body, prose); name != "RenderChart" || line != call {
			t.Errorf("example %q %q", name, line)
		}
	}
	for _, body := range []string{
		filters + "```\n" + call + "\n```",
		filters + "## Demo\n" + call,
		filters + "## Demo\n```\n" + call,
		intro + "## Filters\nUnrelated",
		strings.Replace(intro, "RenderChart", "PreRenderChart", 1) + filters,
		strings.Replace(intro, "RenderChart", "renderChart", 1) + filters,
		filters + "## Demo\n```\n// RenderChart()\nfunc RenderChart() {}\ntext := \"RenderChart()\"\n```",
	} {
		if name, line := LinkedExample(body, prose); name != "" || line != "" {
			t.Errorf("unexpected example in %q: %q %q", body, name, line)
		}
	}
	const qualified = "Call `other.RenderChart`."
	if _, line := LinkedExample(intro+"## Details\n"+qualified, qualified); line != "" {
		t.Error("wrong package", line)
	}
}

func TestAnswerFormWithLexicalSupport(t *testing.T) {
	for _, tc := range []struct{ query, mention, answer string }{
		{"How do I export chart data", "An export of chart data can take a while.", "To export chart data:"},
		{"Which function adds filters to charts", "Export charts (using the `SaveChart()` function).", "The `AddFilter()` function adds filters."},
		{"Can I customize Raster charts with filters", "Filters for charts are optional.", "Both `RenderRaster` and `SaveRaster` accept filters for charts:"},
	} {
		_, best := passageFor(tc.query).Best("# Charts\n"+tc.mention+"\n"+tc.answer, nil)
		if best != tc.answer {
			t.Errorf("%q selected %q", tc.query, best)
		}
	}
}
