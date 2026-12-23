package kit_test

import (
	"math"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestSparklineDrawsTheNewestVisibleSamples(t *testing.T) {
	chart := kit.Sparkline{
		Theme:  kit.Theme{Glyphs: kit.Unicode()},
		Values: []float64{-10, -5, 0, 1, 2, 3},
	}
	if got := chart.HeightForWidth(4); got != 1 {
		t.Fatalf("HeightForWidth = %d, want one row", got)
	}
	gridtest.RequireRows(t, gridtest.Paint(4, 1, chart.Draw), []string{"▁▃▆█"})
}

func TestSparklineCanFixItsDomain(t *testing.T) {
	barelyStarted := kit.Sparkline{
		Theme: kit.Theme{Glyphs: kit.Unicode()}, Minimum: 0, Maximum: 1,
		Values: []float64{0, 0.005, 0.01, 0.015, 0.02},
	}
	nearlyDone := kit.Sparkline{
		Theme: kit.Theme{Glyphs: kit.Unicode()}, Minimum: 0, Maximum: 1,
		Values: []float64{0.96, 0.965, 0.97, 0.975, 0.98},
	}
	gridtest.RequireRows(t, gridtest.Paint(5, 1, barelyStarted.Draw), []string{"▁▁▁▁▁"})
	gridtest.RequireRows(t, gridtest.Paint(5, 1, nearlyDone.Draw), []string{"█████"})
}

func TestSparklineDerivesItsDomainWhenBoundsAreInvalid(t *testing.T) {
	chart := kit.Sparkline{
		Theme: kit.Theme{Glyphs: kit.Unicode()}, Minimum: math.NaN(), Maximum: 10,
		Values: []float64{4, 6},
	}
	gridtest.RequireRows(t, gridtest.Paint(2, 1, chart.Draw), []string{"▁█"})
}

func TestSparklineKeepsItsRowBeforeTheFirstSample(t *testing.T) {
	if got := (kit.Sparkline{}).HeightForWidth(80); got != 1 {
		t.Fatalf("HeightForWidth = %d, want one stable row", got)
	}
}

func TestSparklineKeepsInvalidSamplesOutOfItsScale(t *testing.T) {
	chart := kit.Sparkline{
		Theme:  kit.Theme{Glyphs: kit.Unicode()},
		Values: []float64{math.NaN(), 0, math.Inf(1), 1},
	}
	gridtest.RequireRows(t, gridtest.Paint(4, 1, chart.Draw), []string{".▁.█"})

	constant := kit.Sparkline{Theme: kit.Theme{Glyphs: kit.ASCII()}, Values: []float64{5, 5}}
	gridtest.RequireRows(t, gridtest.Paint(2, 1, constant.Draw), []string{"@@"})
}

func TestBarChartSharesStableColumnsAcrossRows(t *testing.T) {
	chart := kit.BarChart{
		Theme: kit.Theme{Glyphs: kit.ASCII()},
		Bars: []kit.Bar{
			{Label: "one", Value: 5, Text: "5"},
			{Label: "ten", Value: 10, Text: "10"},
		},
	}
	if got := chart.HeightForWidth(20); got != 2 {
		t.Fatalf("HeightForWidth = %d, want two rows", got)
	}
	gridtest.RequireRows(t, gridtest.Paint(20, 2, chart.Draw), []string{
		"one.######-------..5",
		"ten.#############.10",
	})
}

func TestBarChartMaximumAndInvalidValuesHaveDefinedGeometry(t *testing.T) {
	chart := kit.BarChart{
		Theme:   kit.Theme{Glyphs: kit.ASCII()},
		Maximum: 20,
		Bars: []kit.Bar{
			{Label: "half", Value: 10},
			{Label: "bad", Value: math.NaN()},
		},
	}
	gridtest.RequireRows(t, gridtest.Paint(12, 2, chart.Draw), []string{
		"half.###----",
		"bad..-------",
	})
}

func TestBarChartNeverClipsAValueIntoAnotherNumber(t *testing.T) {
	chart := kit.BarChart{
		Theme: kit.Theme{Glyphs: kit.ASCII()}, Maximum: 100,
		Bars: []kit.Bar{{Label: "q", Value: 5, Text: "7000%"}},
	}
	gridtest.RequireRows(t, gridtest.Paint(3, 1, chart.Draw), []string{"q.-"})
	gridtest.RequireRows(t, gridtest.Paint(5, 1, chart.Draw), []string{"7000%"})
}

var (
	_ grid.Drawable = kit.Sparkline{}
	_ grid.Drawable = kit.BarChart{}
)

// Samples at the float64 extremes still span the lowest, middle and highest levels:
// neither the domain width nor a subnormal step may overflow or collapse to zero.
func TestSparklineExtremaKeepTheirLevels(t *testing.T) {
	for _, test := range []struct {
		values []float64
		want   string
	}{
		{[]float64{-math.MaxFloat64, 0, math.MaxFloat64}, ".+@"},
		{[]float64{math.SmallestNonzeroFloat64, 2 * math.SmallestNonzeroFloat64}, ".@"},
	} {
		spark := kit.Sparkline{Theme: kit.Theme{Glyphs: kit.ASCII()}, Values: test.values}
		if got := grid.Render(3, 1, spark.Draw)[0]; got != test.want {
			t.Errorf("Sparkline%v = %q, want %q", test.values, got, test.want)
		}
	}
}

func TestBarChartFractionalMaximumFillsItsTrack(t *testing.T) {
	chart := kit.BarChart{Theme: kit.Theme{Glyphs: kit.ASCII()}, Bars: []kit.Bar{{Value: 0.1}}}
	got := grid.Render(10, 1, chart.Draw)[0]
	if len(strings.TrimSpace(got)) < 5 {
		t.Fatalf("fractional maximum did not fill track: %q", got)
	}
}
