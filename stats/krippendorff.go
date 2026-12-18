package stats

import "math"

// KrippendorffInterval measures agreement without giving singleton units weight.
// It returns ok=false when no pairable values exist or all are identical.
// Nonfinite pairable values panic, as in the other statistics functions.
func KrippendorffInterval(units [][]float64) (alpha float64, ok bool) {
	// Alpha is scale-free, so divide by the largest magnitude first: squares of
	// tiny values would underflow to "no variation", and huge ones overflow.
	scale := 0.0
	for _, xs := range units {
		if len(xs) < 2 {
			continue
		}
		for _, x := range xs {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				panic("stats: nonfinite judgment")
			}
			scale = max(scale, math.Abs(x))
		}
	}
	if scale == 0 {
		return krippendorff(units)
	}
	scaled := make([][]float64, len(units))
	for i, xs := range units {
		scaled[i] = make([]float64, len(xs))
		for j, x := range xs {
			scaled[i][j] = x / scale
		}
	}
	return krippendorff(scaled)
}

func krippendorff(units [][]float64) (alpha float64, ok bool) {
	n, origin, sum := 0, 0.0, 0.0
	for _, xs := range units {
		if len(xs) < 2 {
			continue
		}
		if n == 0 {
			origin = xs[0]
		}
		for _, x := range xs {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				panic("stats: nonfinite judgment")
			}
			sum += x - origin
		}
		n += len(xs)
	}
	if n == 0 {
		return 0, false
	}
	center := sum / float64(n)
	within, total := 0.0, 0.0
	for _, xs := range units {
		if len(xs) < 2 {
			continue
		}
		// Center before squaring: subtracting raw sums of squares loses the
		// disagreement when judgments have a large common offset.
		m := 0.0
		for _, x := range xs {
			m += x - xs[0]
		}
		m /= float64(len(xs))
		ss := 0.0
		for _, x := range xs {
			d := (x - xs[0]) - m
			ss += float64(d * d)
			d = (x - origin) - center
			total += float64(d * d)
		}
		within += float64(float64(len(xs)) / float64(len(xs)-1) * ss)
	}
	if total == 0 {
		return 0, false
	}
	// Ordered pair sums are 2*m*SS within a unit and 2*n*SS pooled.
	return 1 - float64(float64(n-1)/float64(n)*(within/total)), true
}
