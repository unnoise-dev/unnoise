package stats

import (
	"math"
	"slices"
)

// SignFlip tests per-case mean deltas with all sign assignments through n=16,
// otherwise with Config.Resamples Monte Carlo draws (including the usual +1
// correction). Its interval inverts the equal-tailed two-sided test. Bounds can
// be infinite when the test cannot reject any shift. Invalid inputs panic.
func SignFlip(cases []PairedCase, cfg Config) (float64, Interval) {
	cfg = config(cfg)
	cs, direction := canonical(cases)
	ds := deltas(cs)
	slices.Sort(ds)
	exact := len(ds) <= 16
	draws := cfg.Resamples
	if exact {
		draws = 1 << len(ds)
	}
	r := rng(cfg)
	thresholds := make([]float64, 0, draws)
	empty := 0
	for draw := range draws {
		sum, count := 0.0, 0
		for i, d := range ds {
			flip := false
			if exact {
				flip = draw&(1<<i) != 0
			} else {
				flip = r.Uint64()&1 != 0
			}
			if flip {
				sum += d
				count++
			}
		}
		if count == 0 {
			empty++
		} else {
			thresholds = append(thresholds, sum/float64(count))
		}
	}
	if !exact {
		empty++
		draws++
	}
	// For a flipped subset S, T_perm >= T_obs exactly when mean(d[S])
	// <= delta. Keeping these thresholds reuses the same signs for all shifts
	// and makes each one-sided tail monotone in delta.
	slices.Sort(thresholds)
	// Subset means that are equal in exact arithmetic can differ by rounding
	// (-.3-.1+.1+.3 sums to -5.6e-17), which would drop ties from both tails.
	// Counting anything within tol of delta as a tie keeps them, as SciPy's
	// permutation_test does. The bound is far above n-term summation error
	// and far below any real difference between eval scores.
	tol := float64(len(ds)) * 1e-13 * math.Max(-ds[0], ds[len(ds)-1])
	tails := func(delta float64) (float64, float64) {
		below, _ := slices.BinarySearch(thresholds, delta-tol)
		above := sortAfter(thresholds, delta+tol)
		upper := float64(empty+above) / float64(draws)
		lower := float64(empty+len(thresholds)-below) / float64(draws)
		return upper, lower
	}
	u, l := tails(0)
	p := math.Min(1, 2*math.Min(u, l))
	iv := Interval{Lo: math.Inf(-1), Hi: math.Inf(1)}
	cutoff := (1 - cfg.Confidence) / 2
	// Both tails are step functions that jump only at threshold values, so the
	// closed interval's endpoints are exact thresholds. Searching for them by
	// bisection lands an ulp off the step and can exclude a delta of exactly 0
	// that the test does not reject, which discrete scores hit constantly.
	if float64(empty)/float64(draws) < cutoff {
		k := 1
		for float64(empty+k)/float64(draws) < cutoff {
			k++
		}
		iv.Lo = thresholds[k-1] - tol
		iv.Hi = thresholds[len(thresholds)-k] + tol
	}
	return p, reflectInterval(iv, direction)
}

func sortAfter(xs []float64, x float64) int {
	lo, hi := 0, len(xs)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if xs[mid] <= x {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}
