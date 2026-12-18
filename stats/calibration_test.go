//go:build calibration

package stats_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"unnoise.dev/stats"
)

// TestCalibration checks the public comparison path under a paired null.
func TestCalibration(t *testing.T) {
	const reps = 2000
	limit := 0.05 + 3*math.Sqrt(0.05*0.95/reps)
	distributions := []struct {
		name  string
		score func(*rand.Rand, float64) float64
	}{
		{"beta(2,2)", func(r *rand.Rand, difficulty float64) float64 {
			return calibrationBeta(r, 2*difficulty, 2*(2-difficulty))
		}},
		{"beta(5,1.5)", func(r *rand.Rand, difficulty float64) float64 {
			return calibrationBeta(r, 5*difficulty, 1.5*(2-difficulty))
		}},
		{"discrete", func(r *rand.Rand, difficulty float64) float64 {
			p := (difficulty - 0.75) / 0.5
			score := 0.0
			for range 2 {
				if r.Float64() < p {
					score += 0.5
				}
			}
			return score
		}},
	}
	t.Logf("reps=%d, default Config (10000 resamples, 0.95 confidence), FPR limit=%.6f", reps, limit)
	t.Log("n\ttrials\tdistribution\tmethod\tFPR\tcoverage\tpass")
	cellSeed := uint64(0)
	for _, n := range []int{8, 15, 30, 59, 60, 200} {
		for _, trials := range []int{1, 3} {
			for _, distribution := range distributions {
				cellSeed++
				seed := cellSeed
				t.Run(fmt.Sprintf("n=%d/trials=%d/%s", n, trials, distribution.name), func(t *testing.T) {
					r := rand.New(rand.NewPCG(seed, 0))
					rejections, covered := 0, 0
					method := ""
					for rep := range reps {
						cases := make([]stats.PairedCase, n)
						for i := range cases {
							// Shared difficulty preserves the paired null while
							// varying the score distribution between cases.
							// Beta shapes vary by at most 25% from their labels.
							difficulty := 0.75 + 0.5*r.Float64()
							cases[i].Base = make([]float64, trials)
							cases[i].Head = make([]float64, trials)
							for j := range trials {
								cases[i].Base[j] = distribution.score(r, difficulty)
								cases[i].Head[j] = distribution.score(r, difficulty)
							}
						}
						result := stats.Compare(cases, stats.Config{Seed: seed<<32 | uint64(rep+1)})
						method = result.Method
						verdict := stats.Classify(result.Interval, 0.03)
						if verdict.Kind == stats.Regressed || verdict.Kind == stats.Improved {
							rejections++
						}
						if result.Interval.Lo <= 0 && 0 <= result.Interval.Hi {
							covered++
						}
					}
					fpr := float64(rejections) / reps
					coverage := float64(covered) / reps
					t.Logf("%d\t%d\t%s\t%s\t%.4f\t%.4f\t%t", n, trials, distribution.name, method, fpr, coverage, fpr <= limit)
					if fpr > limit {
						t.Errorf("false positive rate %.4f (%d/%d) exceeds %.6f", fpr, rejections, reps, limit)
					}
				})
			}
		}
	}
}

func calibrationBeta(r *rand.Rand, alpha, beta float64) float64 {
	x, y := calibrationGamma(r, alpha), calibrationGamma(r, beta)
	return x / (x + y)
}

// All shapes in this grid exceed one, so Marsaglia-Tsang needs no small-shape branch.
func calibrationGamma(r *rand.Rand, shape float64) float64 {
	d := shape - 1.0/3
	c := 1 / math.Sqrt(9*d)
	for {
		x := r.NormFloat64()
		v := 1 + c*x
		if v <= 0 {
			continue
		}
		v = v * v * v
		u := r.Float64()
		if u < 1-0.0331*x*x*x*x || math.Log(u) < 0.5*x*x+d*(1-v+math.Log(v)) {
			return d * v
		}
	}
}
