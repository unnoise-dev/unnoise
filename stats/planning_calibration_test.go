//go:build calibration

package stats_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/plan"
	"unnoise.dev/internal/policy"
	"unnoise.dev/stats"
)

// TestPlanningCalibration uses independent pilots and fresh comparisons, so the
// predicted budget cannot benefit from reusing the pilot's favorable noise.
func TestPlanningCalibration(t *testing.T) {
	const reps = 400
	const pilotN = 600
	p := policy.Default()
	for _, trials := range []int{1, 3} {
		for _, delta := range []float64{0, -p.MinEffect, p.MinEffect} {
			t.Run(fmt.Sprintf("trials=%d/delta=%g", trials, delta), func(t *testing.T) {
				rng := rand.New(rand.NewPCG(uint64(trials), uint64(math.Float64bits(delta))))
				equivalent, totalN := 0, 0
				for rep := range reps {
					pilot := planningPilot(rng, pilotN, trials, delta)
					r, err := plan.Analyze(pilot, p)
					if err != nil {
						t.Fatal(err)
					}
					n := int(*r.Rows[0].Estimates[0].CasesNeeded)
					totalN += n
					fresh := planningPilot(rng, n, 1, delta)
					cs := make([]stats.PairedCase, n)
					for i, c := range fresh.Groups[0].Cases {
						cs[i] = stats.PairedCase{Base: c.Base, Head: c.Head}
					}
					result := stats.Compare(cs, stats.Config{Seed: uint64(rep + 1), Confidence: p.Confidence})
					if stats.Classify(result.Interval, p.MinEffect).Kind == stats.NoMeaningfulChange {
						equivalent++
					}
				}
				rate := float64(equivalent) / reps
				t.Logf("pilot trials=%d true delta=%+.3f reps=%d mean planned n=%.1f no_meaningful_change=%.4f", trials, delta, reps, float64(totalN)/reps, rate)
				if delta == 0 {
					const target = .80
					tolerance := 3 * math.Sqrt(target*(1-target)/reps)
					if math.Abs(rate-target) > tolerance {
						t.Errorf("equivalence rate %.4f outside %.2f +/- %.4f", rate, target, tolerance)
					}
				} else {
					limit := .05 + 3*math.Sqrt(.05*.95/reps)
					if rate > limit {
						t.Errorf("boundary equivalence rate %.4f exceeds %.4f", rate, limit)
					}
				}
			})
		}
	}
}

// TestDetectableEffectCalibration plants the change a pilot says it can detect
// in a fresh sample of the same size, and expects to find it about 90% of the time.
func TestDetectableEffectCalibration(t *testing.T) {
	const reps = 1000
	const confidence = .95
	passFail := func(rng *rand.Rand, n, trials int, drop float64) []pair.Case {
		cs := make([]pair.Case, n)
		for i := range cs {
			p := .7 + .3*rng.Float64()
			for range trials {
				b, h := 0., 0.
				if rng.Float64() < p {
					b = 1
				}
				if rng.Float64() < p-drop {
					h = 1
				}
				cs[i].Base, cs[i].Head = append(cs[i].Base, b), append(cs[i].Head, h)
			}
		}
		return cs
	}
	for name, sample := range map[string]func(*rand.Rand, int, float64) []pair.Case{
		"scores": func(rng *rand.Rand, n int, drop float64) []pair.Case {
			return planningPilot(rng, n, 1, -drop).Groups[0].Cases
		},
		"pass/fail":          func(rng *rand.Rand, n int, drop float64) []pair.Case { return passFail(rng, n, 1, drop) },
		"pass/fail 3 trials": func(rng *rand.Rand, n int, drop float64) []pair.Case { return passFail(rng, n, 3, drop) },
	} {
		for _, n := range []int{23, 60, 200} {
			t.Run(fmt.Sprintf("%s/n=%d", name, n), func(t *testing.T) {
				t.Parallel()
				rng := rand.New(rand.NewPCG(uint64(n), 90))
				detected, claims := 0, 0
				for rep := range reps {
					d := compare.DetectableEffect(sample(rng, n, 0), confidence)
					if d == nil || *d >= 1 {
						continue // no claim is shown
					}
					claims++
					cs := make([]stats.PairedCase, n)
					for i, c := range sample(rng, n, *d) {
						cs[i] = stats.PairedCase{Base: c.Base, Head: c.Head}
					}
					if stats.Compare(cs, stats.Config{Seed: uint64(rep + 1), Confidence: confidence}).Interval.Hi < 0 {
						detected++
					}
				}
				rate := float64(detected) / float64(claims)
				t.Logf("claims=%d detected=%.4f", claims, rate)
				if claims < reps*9/10 || rate < .85 || rate > .97 {
					t.Errorf("claims=%d, detection rate %.4f outside 0.85 to 0.97", claims, rate)
				}
			})
		}
	}
}

func planningPilot(rng *rand.Rand, n, trials int, delta float64) pair.Result {
	cs := make([]pair.Case, n)
	for i := range cs {
		// Bounded, symmetric case and generation noise keep all scores in
		// [0,1] and provide nonzero between- and within-case variance.
		caseNoise := .3 * (rng.Float64() - .5)
		c := pair.Case{Base: make([]float64, trials), Head: make([]float64, trials), BaseTrials: make([]int, trials), HeadTrials: make([]int, trials)}
		for j := range trials {
			c.Base[j] = .5
			c.Head[j] = .5 + delta + caseNoise + .5*(rng.Float64()-.5)
			c.BaseTrials[j], c.HeadTrials[j] = j, j
		}
		cs[i] = c
	}
	return pair.Result{Groups: []pair.Group{{Suite: "pilot", Scorer: "quality", Cases: cs}}}
}
