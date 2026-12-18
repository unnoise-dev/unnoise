package stats

import (
	"math"
	"testing"
)

func TestClassify(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		iv   Interval
		m    float64
		want Verdict
	}{
		{"regression", Interval{-0.3, -0.2}, 0.1, Verdict{Regressed, false}},
		{"small regression", Interval{-0.09, -0.01}, 0.1, Verdict{Regressed, true}},
		{"regression crossing margin", Interval{-0.2, -0.01}, 0.1, Verdict{Regressed, false}},
		{"regression at negative margin", Interval{-0.1, -0.01}, 0.1, Verdict{Regressed, false}},
		{"improvement", Interval{0.2, 0.3}, 0.1, Verdict{Improved, false}},
		{"small improvement", Interval{0.01, 0.09}, 0.1, Verdict{Improved, false}},
		{"equivalence", Interval{-0.09, 0.09}, 0.1, Verdict{NoMeaningfulChange, false}},
		{"hi zero within margin", Interval{-0.09, 0}, 0.1, Verdict{NoMeaningfulChange, false}},
		{"lo zero within margin", Interval{0, 0.09}, 0.1, Verdict{NoMeaningfulChange, false}},
		{"hi zero outside margin", Interval{-0.2, 0}, 0.1, Verdict{Inconclusive, false}},
		{"lo zero outside margin", Interval{0, 0.2}, 0.1, Verdict{Inconclusive, false}},
		{"negative margin", Interval{-0.1, 0.01}, 0.1, Verdict{Inconclusive, false}},
		{"positive margin", Interval{-0.01, 0.1}, 0.1, Verdict{Inconclusive, false}},
		{"both margins", Interval{-0.1, 0.1}, 0.1, Verdict{Inconclusive, false}},
		{"cross both margins", Interval{-0.2, 0.2}, 0.1, Verdict{Inconclusive, false}},
		{"zero point", Interval{0, 0}, 0.1, Verdict{NoMeaningfulChange, false}},
		{"zero margin", Interval{0, 0}, 0, Verdict{Inconclusive, false}},
		{"unbounded", Interval{math.Inf(-1), math.Inf(1)}, 0.1, Verdict{Inconclusive, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Classify(tc.iv, tc.m); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
