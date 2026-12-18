package stats

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"testing"
)

func sampleCases(n int) []PairedCase {
	r := rand.New(rand.NewPCG(81, 27))
	cs := make([]PairedCase, n)
	for i := range cs {
		for range 1 + i%3 {
			cs[i].Base = append(cs[i].Base, r.Float64())
		}
		for range 1 + i%4 {
			cs[i].Head = append(cs[i].Head, r.Float64())
		}
	}
	return cs
}

func copyCases(cs []PairedCase) []PairedCase {
	out := make([]PairedCase, len(cs))
	for i, c := range cs {
		out[i] = PairedCase{Base: slices.Clone(c.Base), Head: slices.Clone(c.Head)}
	}
	return out
}

func samplingVariants(n int) (cs, reversed, swapped []PairedCase) {
	cs = sampleCases(n)
	reversed, swapped = copyCases(cs), copyCases(cs)
	slices.Reverse(reversed)
	for i := range cs {
		slices.Reverse(reversed[i].Base)
		slices.Reverse(reversed[i].Head)
		swapped[i].Base, swapped[i].Head = swapped[i].Head, swapped[i].Base
	}
	return
}

func TestSamplingProperties(t *testing.T) {
	t.Parallel()
	for _, n := range []int{8, 16, 23, 40} {
		cs, reversed, swapped := samplingVariants(n)
		before := copyCases(cs)
		cfg := Config{Seed: 12345, Resamples: 3000, Confidence: 0.9}
		for _, method := range []struct {
			name string
			fn   func([]PairedCase, Config) Interval
		}{
			{"bootstrap", Bootstrap},
			{"signflip", func(cs []PairedCase, cfg Config) Interval {
				_, iv := SignFlip(cs, cfg)
				return iv
			}},
		} {
			t.Run(method.name+"/n="+strconv.Itoa(n), func(t *testing.T) {
				t.Parallel()
				cs, reversed, swapped := samplingVariants(n)
				before := copyCases(cs)
				iv := method.fn(cs, cfg)
				if iv != method.fn(cs, cfg) || iv != method.fn(reversed, cfg) {
					t.Fatal("interval depends on input order or is nondeterministic")
				}
				mirror := method.fn(swapped, cfg)
				if iv.Lo != -mirror.Hi || iv.Hi != -mirror.Lo {
					t.Fatalf("intervals do not mirror: %+v, %+v", iv, mirror)
				}
				if method.name == "bootstrap" || n > 16 {
					otherCfg := cfg
					otherCfg.Seed++
					if iv == method.fn(cs, otherCfg) {
						t.Fatal("different seeds produced identical intervals")
					}
				}
				if !reflect.DeepEqual(cs, before) {
					t.Fatal("sampling mutated input")
				}
			})
		}
		p, _ := SignFlip(cs, cfg)
		reorderedP, _ := SignFlip(reversed, cfg)
		swappedP, _ := SignFlip(swapped, cfg)
		if p != reorderedP || p != swappedP {
			t.Fatal("p-value depends on order or direction")
		}
		got := Compare(cs, cfg)
		if got != Compare(cs, cfg) || got != Compare(reversed, cfg) {
			t.Fatal("Compare is nondeterministic or depends on input order")
		}
		mirror := Compare(swapped, cfg)
		if got.Delta != -mirror.Delta || got.CohenDz != -mirror.CohenDz {
			t.Fatal("Compare effect sizes do not negate on swap")
		}
		if !reflect.DeepEqual(cs, before) {
			t.Fatal("sampling mutated input")
		}
	}
}

func TestSymmetricRuns(t *testing.T) {
	t.Parallel()
	cs := sampleCases(10)
	for _, c := range copyCases(cs) {
		cs = append(cs, PairedCase{Base: c.Head, Head: c.Base})
	}
	// If swapping leaves the inputs identical, finite Monte Carlo draws can
	// only approximate the underlying distribution's symmetry.
	cfg := Config{Seed: 6, Resamples: 1001}
	bootstrap := Bootstrap(cs, cfg)
	_, signFlip := SignFlip(cs, cfg)
	for _, iv := range []Interval{bootstrap, signFlip} {
		closeFloat(t, iv.Lo, -iv.Hi, 0.1*(iv.Hi-iv.Lo))
	}
}

// With one trial, the clustered-SE interval reduces to the paired t interval.
// This analytic cross-check deliberately stays outside the public API.
func clusteredInterval(cs []PairedCase, critical float64) Interval {
	ds := deltas(cs)
	m, ss := mean(ds), 0.0
	for _, d := range ds {
		centered := d - m
		ss += float64(centered * centered)
	}
	se := math.Sqrt(ss / float64(len(ds)-1) / float64(len(ds)))
	halfWidth := float64(critical * se)
	return Interval{Lo: m - halfWidth, Hi: m + halfWidth}
}

func TestBootstrapAnalyticAgreement(t *testing.T) {
	t.Parallel()
	ref := loadReferences(t).PairedT
	cs := make([]PairedCase, len(ref.Base))
	for i := range cs {
		cs[i] = PairedCase{Base: []float64{ref.Base[i]}, Head: []float64{ref.Head[i]}}
	}
	analytic := clusteredInterval(cs, ref.Critical)
	closeFloat(t, analytic.Lo, ref.Lo, 1e-12)
	closeFloat(t, analytic.Hi, ref.Hi, 1e-12)
	iv := Bootstrap(cs, Config{Seed: 42})
	tolerance := 0.02 * (ref.Hi - ref.Lo)
	closeFloat(t, iv.Lo, ref.Lo, tolerance)
	closeFloat(t, iv.Hi, ref.Hi, tolerance)
	closeFloat(t, iv.Hi-iv.Lo, ref.Hi-ref.Lo, tolerance)
}

func TestBootstrapUsesCaseMeans(t *testing.T) {
	t.Parallel()
	// With one case, resampling cases always redraws the same case mean. Any
	// spread would mean trials are being resampled within the case.
	cs := []PairedCase{{Base: []float64{0, 1}, Head: []float64{0, 0.5, 1}}}
	if iv := Bootstrap(cs, Config{Seed: 7}); iv != (Interval{Lo: 0, Hi: 0}) {
		t.Fatalf("trials were resampled within the case: %+v", iv)
	}
	constant := Bootstrap(casesFromDeltas([]float64{0.25, 0.25, 0.25}), Config{})
	if constant != (Interval{Lo: 0.25, Hi: 0.25}) {
		t.Fatalf("constant data gave %+v", constant)
	}
}

func TestSignFlipInversion(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 5} {
		p, iv := SignFlip(casesFromDeltas(slices.Repeat([]float64{0.25}, n)), Config{})
		if !(p > 0.05) || !math.IsInf(iv.Lo, -1) || !math.IsInf(iv.Hi, 1) {
			t.Fatalf("n=%d: want unbounded interval, got p=%g, iv=%+v", n, p, iv)
		}
	}
	for _, n := range []int{8, 16, 23} {
		cs := sampleCases(n)
		cfg := Config{Seed: 25, Resamples: 10000, Confidence: 0.9}
		_, iv := SignFlip(cs, cfg)
		ds := deltas(cs)
		m := mean(ds)
		if iv.Lo > m || iv.Hi < m {
			t.Fatalf("n=%d interval %+v excludes mean %g", n, iv, m)
		}
		// Use identical case ordering and sign draws, changing only the shift.
		// An independent exhaustive check below verifies the exact endpoints.
		if n <= 16 {
			for _, shift := range []float64{iv.Lo - 1e-8, iv.Hi + 1e-8} {
				p := exactShiftP(ds, shift)
				if p >= 1-cfg.Confidence {
					t.Fatalf("shift outside interval was accepted: n=%d, delta=%g, p=%g", n, shift, p)
				}
			}
			if p := exactShiftP(ds, (iv.Lo+iv.Hi)/2); p < 1-cfg.Confidence {
				t.Fatalf("interior shift rejected: %g", p)
			}
		}
	}
}

func exactShiftP(ds []float64, shift float64) float64 {
	observed := 0.0
	for _, d := range ds {
		observed += d - shift
	}
	count := 0
	for mask := range 1 << len(ds) {
		s := 0.0
		for i, d := range ds {
			if mask&(1<<i) == 0 {
				s += d - shift
			} else {
				s -= d - shift
			}
		}
		if math.Abs(s) >= math.Abs(observed)-1e-14 {
			count++
		}
	}
	return float64(count) / float64(int(1)<<len(ds))
}

func TestCompare(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		n      int
		method string
	}{{SmallN - 1, "sign_flip"}, {SmallN, "bootstrap"}} {
		cs := sampleCases(tc.n)
		cfg := Config{Seed: 42}
		r := Compare(cs, cfg)
		if r.Method != tc.method || r.N != tc.n {
			t.Fatalf("wrong method or n: %+v", r)
		}
		ds := deltas(cs)
		closeFloat(t, r.Delta, mean(ds), 1e-14)
		closeFloat(t, r.CohenDz, CohenDz(ds), 1e-14)
		iv := Bootstrap(cs, cfg)
		if tc.n < SmallN {
			_, iv = SignFlip(cs, cfg)
		}
		if r.Interval != iv {
			t.Fatal("Compare returned the wrong method's interval")
		}
	}
}

// Discrete scores put subset means exactly at 0, so an interval endpoint found
// by bisection used to land an ulp past 0 and report a spurious direction.
func TestSignFlipIntervalAgreesWithTest(t *testing.T) {
	t.Parallel()
	cs := casesFromDeltas([]float64{0.5, 0.5, 0.5, 0.5, 0, 0, 0, 0})
	if p, iv := SignFlip(cs, Config{}); iv.Lo > 0 || iv.Lo < -1e-9 || p < 0.05 {
		t.Fatalf("p=%g interval %+v, want lower bound at 0", p, iv)
	}
	// Several subset sums of these deltas are 0 in decimal but not in float
	// (-.3-.1+.1+.3 sums to -5.6e-17). Exact decimal arithmetic gives p=28/512;
	// without tie tolerance the test reported 22/512 and a false regression.
	cs = make([]PairedCase, 9)
	for i, b := range []float64{.5, 0, .6, .2, 1, 0, .7, .5, .5} {
		cs[i] = PairedCase{Base: []float64{b}, Head: []float64{[]float64{.2, .1, .1, .1, .1, .3, .1, .2, .1}[i]}}
	}
	if p, iv := SignFlip(cs, Config{}); p != 28.0/512 || iv.Hi < 0 {
		t.Fatalf("p=%g interval %+v, want p=28/512 and interval reaching 0", p, iv)
	}
	r := rand.New(rand.NewPCG(1, 2))
	vals := []float64{0, 0.5, 1}
	for _, n := range []int{6, 8, 16, 17, 29} {
		for rep := range 200 {
			cs := make([]PairedCase, n)
			for i := range cs {
				cs[i] = PairedCase{Base: []float64{vals[r.IntN(3)]}, Head: []float64{vals[r.IntN(3)]}}
			}
			p, iv := SignFlip(cs, Config{Seed: uint64(rep), Resamples: 2000})
			if excludes := iv.Lo > 0 || iv.Hi < 0; excludes != (p < 0.05) {
				t.Fatalf("n=%d rep=%d: p=%g but interval %+v", n, rep, p, iv)
			}
		}
	}
}
