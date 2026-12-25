package compare

import (
	"math"

	"unnoise.dev/internal/pair"
)

// The two-sided 80% equivalence target needs z_0.90: P(|Z| < z_0.90)=0.8.
// z_0.80 from the original plan instead gives only 60% equivalence at zero.
const zEquivalence80 = 1.2815515655446004

// RequiredCases ignores the observed delta, so it cannot bias planning. flips
// is FlipNoise: a change of minEffect in a pass rate adds noise of its own.
func RequiredCases(variance, flips, confidence, minEffect float64) *float64 {
	z := math.Sqrt2 * math.Erfinv(confidence)
	variance += flips * math.Max(0, minEffect-minEffect*minEffect)
	ratio := math.Sqrt(variance) / (minEffect / (z + zEquivalence80))
	// Even zero pilot variance needs enough cases for a finite interval.
	return finite(math.Max(minCases(confidence), math.Ceil(float64(ratio*ratio))))
}

// DetectableEffect is the true change that a fresh sample like cs detects about
// 90% of the time. Like RequiredCases it ignores the observed delta, which small
// samples exaggerate. It is nil when cs cannot bound an interval, or holds
// graded scores with no variance to judge noise by.
func DetectableEffect(cs []pair.Case, confidence float64) *float64 {
	n := float64(len(cs))
	variance, flips := DeltaVariance(cs), FlipNoise(cs)
	if n < minCases(confidence) || !(variance+flips > 0) {
		return nil
	}
	// Student's t in place of z: a small sample also misjudges its own noise.
	t := func(z float64) float64 { return z + z*(z*z+1)/(4*(n-1)) }
	z := t(math.Sqrt2*math.Erfinv(confidence)) + t(zEquivalence80)
	k := z * z / n
	// A pass rate only moves by flipping trials, and flips are noise too: a
	// change of d adds up to (d - d*d) / trials. Solve
	// d*d = k * (variance + flips*(d - d*d)), with flips = 0 for other scores.
	f := k * flips
	return finite((f + math.Sqrt(f*f+4*(1+f)*k*variance)) / (2 * (1 + f)))
}

// rulesOut reports whether cs can show that a change is smaller than minEffect.
// Pass/fail cases that never flip show no noise, but a change of minEffect
// would flip some, so assume at least the noise it would cause.
func rulesOut(cs []pair.Case, delta, confidence, minEffect float64) bool {
	z := math.Sqrt2 * math.Erfinv(confidence)
	noise := FlipNoise(cs) * math.Max(0, minEffect-minEffect*minEffect)
	return math.Abs(delta)+float64(z*math.Sqrt(noise/float64(len(cs)))) < minEffect
}

// FlipNoise is 1 / (mean head trials per case) for pass/fail scores, else 0.
func FlipNoise(cs []pair.Case) float64 {
	trials := 0
	for _, c := range cs {
		trials += len(c.Head)
		for _, xs := range [][]float64{c.Base, c.Head} {
			for _, x := range xs {
				if x != 0 && x != 1 {
					return 0
				}
			}
		}
	}
	return float64(len(cs)) / float64(trials)
}

// minCases is the fewest cases with a finite sign-flip interval: the smallest n
// with 2^(1-n) < 1 - confidence (strictly; at 0.75 confidence 3 cases give no
// finite bound, 4 do).
func minCases(confidence float64) float64 {
	return math.Floor(math.Log2(2/(1-confidence))) + 1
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
