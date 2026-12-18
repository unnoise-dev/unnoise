package compare

import (
	"math"

	"unnoise.dev/internal/pair"
)

// The two-sided 80% equivalence target needs z_0.90: P(|Z| < z_0.90)=0.8.
// z_0.80 from the original plan instead gives only 60% equivalence at zero.
const zEquivalence80 = 1.2815515655446004

// RequiredCases uses variance alone, so observed effects cannot bias planning.
func RequiredCases(variance, z, minEffect float64) *float64 {
	ratio := math.Sqrt(variance) / (minEffect / (z + zEquivalence80))
	return finite(math.Ceil(float64(ratio * ratio)))
}

// DeltaVariance preserves cases as independent units, matching the bootstrap.
// Fewer than two cases cannot estimate variance and return NaN.
func DeltaVariance(cs []pair.Case) float64 {
	if len(cs) < 2 {
		return math.NaN()
	}
	ds := make([]float64, len(cs))
	m := 0.0
	mean := func(xs []float64) float64 {
		s := 0.0
		for _, x := range xs {
			s += x
		}
		return s / float64(len(xs))
	}
	for i, c := range cs {
		ds[i] = mean(c.Head) - mean(c.Base)
		m += ds[i]
	}
	m /= float64(len(ds))
	ss := 0.0
	for _, d := range ds {
		x := d - m
		ss += float64(x * x)
	}
	return ss / float64(len(ds)-1)
}
