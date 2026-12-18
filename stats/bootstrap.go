package stats

import (
	"math"
	"slices"
)

// Bootstrap resamples cases and their per-case mean deltas. Trials are not
// resampled again within a case: case-level resampling already carries the
// within-case variance, and a second stage counted it twice (null calibration
// with 3 trials gave a 1% false positive rate at a nominal 5%). Empty cases,
// empty trials, nonfinite scores, and
// invalid Config values panic. Scores need not be normalized, but their sums
// must stay within float64 range.
func Bootstrap(cases []PairedCase, cfg Config) Interval {
	cfg = config(cfg)
	cs, direction := canonical(cases)
	r := rng(cfg)
	ds := deltas(cs)
	draws := make([]float64, cfg.Resamples)
	for i := range draws {
		s := 0.0
		for range ds {
			s += ds[r.IntN(len(ds))]
		}
		draws[i] = s / float64(len(ds))
	}
	slices.Sort(draws)
	tail := (1 - cfg.Confidence) / 2
	return reflectInterval(Interval{Lo: quantile(draws, tail), Hi: quantile(draws, 1-tail)}, direction)
}

func quantile(xs []float64, p float64) float64 {
	index := float64(float64(len(xs)-1) * p)
	i := int(index)
	if i == len(xs)-1 {
		return xs[i]
	}
	return xs[i] + float64((index-math.Floor(index))*(xs[i+1]-xs[i]))
}
