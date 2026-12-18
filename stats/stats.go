// Package stats provides deterministic paired comparisons of per-case scores.
package stats

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
)

// SmallN is the case-count cutoff for using sign-flip intervals. The percentile
// bootstrap undercovers at small n (null false positive rate about 7% at n=30,
// 5.6% at n=60), while the exact sign-flip test holds its level at any n.
const SmallN = 60

// PairedCase keeps repeated trials clustered within a case.
type PairedCase struct {
	Base, Head []float64
}

// Config controls reproducible sampling. Zero Resamples and Confidence use
// 10000 and 0.95 respectively; Seed zero is a valid fixed seed.
type Config struct {
	Resamples  int
	Seed       uint64
	Confidence float64
}

// Interval holds confidence bounds, which may be infinite for small samples.
type Interval struct {
	Lo, Hi float64
}

// Result includes effect size so an interval is never reported in isolation.
type Result struct {
	Delta    float64
	Interval Interval
	Method   string
	N        int
	CohenDz  float64
}

// Compare uses sign-flip inversion below SmallN and a percentile bootstrap
// otherwise. Invalid inputs panic, as in Bootstrap and SignFlip.
func Compare(cases []PairedCase, cfg Config) Result {
	cs, direction := canonical(cases)
	ds := deltas(cs)
	r := Result{Delta: direction * mean(ds), N: len(cs), CohenDz: direction * CohenDz(ds)}
	if len(cs) < SmallN {
		r.Method = "sign_flip"
		_, r.Interval = SignFlip(cases, cfg)
	} else {
		r.Method = "bootstrap"
		r.Interval = Bootstrap(cases, cfg)
	}
	return r
}

// CohenDz uses the sample SD of paired deltas. Constant zero deltas return zero;
// other constant deltas return signed infinity. Empty or nonfinite inputs panic.
func CohenDz(ds []float64) float64 {
	if len(ds) == 0 {
		panic("stats: no deltas")
	}
	xs := slices.Clone(ds)
	for _, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			panic("stats: nonfinite delta")
		}
	}
	slices.Sort(xs)
	if xs[0] == xs[len(xs)-1] {
		if xs[0] == 0 {
			return 0
		}
		return math.Copysign(math.Inf(1), xs[0])
	}
	// d_z is scale-free; scaling to unit magnitude keeps squared deviations
	// from underflowing or overflowing at extreme magnitudes.
	scale := math.Max(-xs[0], xs[len(xs)-1])
	for i := range xs {
		xs[i] /= scale
	}
	m := mean(xs)
	ss := 0.0
	for _, x := range xs {
		d := x - m
		ss += float64(d * d)
	}
	if ss == 0 {
		if m == 0 {
			return 0
		}
		return math.Copysign(math.Inf(1), m)
	}
	return m / math.Sqrt(ss/float64(len(xs)-1))
}

func config(cfg Config) Config {
	if cfg.Resamples == 0 {
		cfg.Resamples = 10000
	}
	if cfg.Confidence == 0 {
		cfg.Confidence = 0.95
	}
	if cfg.Resamples < 1 || !(cfg.Confidence > 0 && cfg.Confidence < 1) {
		panic("stats: invalid resamples or confidence")
	}
	return cfg
}

func rng(cfg Config) *rand.Rand {
	return rand.New(rand.NewPCG(cfg.Seed, 0))
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func deltas(cs []PairedCase) []float64 {
	ds := make([]float64, len(cs))
	for i, c := range cs {
		ds[i] = mean(c.Head) - mean(c.Base)
	}
	return ds
}

func compareCase(a, b PairedCase) int {
	if c := slices.Compare(a.Base, b.Base); c != 0 {
		return c
	}
	return slices.Compare(a.Head, b.Head)
}

// A shared orientation couples the draws used for swapped comparisons.
// Copies also ensure callers' data is never reordered by a comparison.
func canonical(cases []PairedCase) ([]PairedCase, float64) {
	if len(cases) == 0 {
		panic("stats: no paired cases")
	}
	cs := make([]PairedCase, len(cases))
	swapped := make([]PairedCase, len(cases))
	for i, c := range cases {
		parts := [2][]float64{c.Base, c.Head}
		for j, xs := range parts {
			if len(xs) == 0 {
				panic("stats: case has no trials")
			}
			parts[j] = slices.Clone(xs)
			for _, x := range xs {
				if math.IsNaN(x) || math.IsInf(x, 0) {
					panic("stats: nonfinite score")
				}
			}
			slices.Sort(parts[j])
		}
		cs[i] = PairedCase{Base: parts[0], Head: parts[1]}
		swapped[i] = PairedCase{Base: parts[1], Head: parts[0]}
	}
	slices.SortFunc(cs, compareCase)
	slices.SortFunc(swapped, compareCase)
	if slices.CompareFunc(cs, swapped, compareCase) > 0 {
		return swapped, -1
	}
	return cs, 1
}

func reflectInterval(iv Interval, direction float64) Interval {
	if direction < 0 {
		return Interval{Lo: -iv.Hi, Hi: -iv.Lo}
	}
	return iv
}

// Holm returns adjusted p-values in input order. Invalid p-values panic.
func Holm(ps []float64) []float64 {
	order := make([]int, len(ps))
	for i, p := range ps {
		if !(p >= 0 && p <= 1) {
			panic("stats: invalid p-value")
		}
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(ps[i], ps[j]) })
	adjusted := make([]float64, len(ps))
	previous := 0.0
	for rank, i := range order {
		previous = math.Min(1, math.Max(previous, float64(float64(len(ps)-rank)*ps[i])))
		adjusted[i] = previous
	}
	return adjusted
}

// McNemarExact returns the two-sided binomial p-value for discordant counts.
// Negative counts or a count sum that overflows int panic.
func McNemarExact(b, c int) float64 {
	if b < 0 || c < 0 || b > int(^uint(0)>>1)-c {
		panic("stats: invalid discordant counts")
	}
	n, k := b+c, min(b, c)
	if k == n/2 {
		return 1
	}
	// Normalize relative to the mode, avoiding both 2^-n underflow and
	// cancellation from subtracting large log-factorials near the center.
	mode := n / 2
	term, total, tail := 1.0, 1.0, 0.0
	if n%2 != 0 {
		total = 2
	}
	for i := mode; i > 0; i-- {
		term = float64(term * (float64(i) / float64(n-i+1)))
		total += float64(2 * term)
		if i-1 <= k {
			tail += term
		}
	}
	return math.Min(1, 2*tail/total)
}
