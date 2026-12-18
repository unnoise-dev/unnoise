// Package reliability separates trial instability from repeated-judge noise.
package reliability

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"net/url"
	"slices"

	"unnoise.dev/internal/ingest"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
	"unnoise.dev/schema"
	"unnoise.dev/stats"
)

// FlakyCase retains the number of independent generations behind each SD.
type FlakyCase struct {
	Suite    string  `json:"suite"`
	Scorer   string  `json:"scorer"`
	CaseID   string  `json:"case_id"`
	Trials   int     `json:"trials"`
	SD       float64 `json:"sd"`
	PassRate float64 `json:"pass_rate"`
	// Errors counts errored records in the case, so instability caused by
	// errors (as_zero) is not mistaken for generation noise.
	Errors int  `json:"errors"`
	Flaky  bool `json:"flaky"`
}

// FlakySummary includes all eligible cases, even when the ranking is truncated.
type FlakySummary struct {
	Suite    string   `json:"suite"`
	Scorer   string   `json:"scorer"`
	Cases    int      `json:"cases"`
	Flaky    int      `json:"flaky"`
	MeanSD   float64  `json:"mean_sd"`
	PassAt1  float64  `json:"pass_at_1"`
	PassAtK  *float64 `json:"pass_at_k"`
	PassHatK *float64 `json:"pass_hat_k"`
	K        int      `json:"k"`
	KCases   int      `json:"k_cases"`
}

// FlakyReport records the cutoff so the ranking can be reproduced.
type FlakyReport struct {
	RunID         string            `json:"run_id"`
	Seed          uint64            `json:"seed"`
	ErrorsMode    string            `json:"errors_mode"`
	PassThreshold float64           `json:"pass_threshold"`
	Top           int               `json:"top"`
	MinSD         float64           `json:"min_sd"`
	Cases         []FlakyCase       `json:"cases"`
	Summaries     []FlakySummary    `json:"summaries"`
	Errors        []pair.ErrorCount `json:"errors"`
}

// Interval uses null when a bootstrap draw has no score variation.
type Interval struct {
	Lo *float64 `json:"lo"`
	Hi *float64 `json:"hi"`
}

// JudgeRow measures consistency, which does not establish accuracy.
type JudgeRow struct {
	Suite     string   `json:"suite"`
	Scorer    string   `json:"scorer"`
	Outputs   int      `json:"outputs"`
	Judgments int      `json:"judgments"`
	Alpha     *float64 `json:"alpha"`
	Interval  Interval `json:"interval"`
	Agreement float64  `json:"agreement"`
	MeanSD    float64  `json:"mean_sd"`
	Status    string   `json:"status"`
	Gated     bool     `json:"gated"`
}

// JudgeReport preserves the fixed bootstrap settings and policy decision.
type JudgeReport struct {
	RunID      string            `json:"run_id"`
	Seed       uint64            `json:"seed"`
	ErrorsMode string            `json:"errors_mode"`
	Confidence float64           `json:"confidence"`
	Resamples  int               `json:"resamples"`
	Rows       []JudgeRow        `json:"rows"`
	Errors     []pair.ErrorCount `json:"errors"`
	ExitCode   int               `json:"exit_code"`
}

type group struct {
	suite, scorer string
	records       []schema.Record
}

func groups(run ingest.Run) ([]group, []pair.ErrorCount) {
	rs := slices.Clone(run.Records)
	slices.SortFunc(rs, func(a, b schema.Record) int {
		for _, c := range []int{cmp.Compare(a.Suite, b.Suite), cmp.Compare(a.Scorer, b.Scorer), cmp.Compare(a.CaseID, b.CaseID), cmp.Compare(a.Trial, b.Trial), cmp.Compare(a.OutputID, b.OutputID), cmp.Compare(a.Judgment, b.Judgment)} {
			if c != 0 {
				return c
			}
		}
		return 0
	})
	gs := []group{}
	counts := map[string]int{}
	for _, r := range rs {
		counts[r.Scorer] += 0
		if r.Error != "" {
			counts[r.Scorer]++
		}
		if len(gs) == 0 || gs[len(gs)-1].suite != r.Suite || gs[len(gs)-1].scorer != r.Scorer {
			gs = append(gs, group{suite: r.Suite, scorer: r.Scorer})
		}
		gs[len(gs)-1].records = append(gs[len(gs)-1].records, r)
	}
	errors := make([]pair.ErrorCount, 0, len(counts))
	for scorer, n := range counts {
		errors = append(errors, pair.ErrorCount{Scorer: scorer, Count: n})
	}
	slices.SortFunc(errors, func(a, b pair.ErrorCount) int { return cmp.Compare(a.Scorer, b.Scorer) })
	return gs, errors
}

func score(r schema.Record, p policy.Policy) (float64, float64, bool) {
	if r.Error != "" {
		return 0, 0, p.Errors == "as_zero"
	}
	x, pass := *r.Score, 0.0
	if r.Pass != nil {
		if *r.Pass {
			pass = 1
		}
	} else if x >= p.PassThreshold {
		pass = 1
	}
	return x, pass, true
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func sd(xs []float64) float64 {
	m, ss := mean(xs), 0.0
	for _, x := range xs {
		d := x - m
		ss += float64(d * d)
	}
	return math.Sqrt(ss / float64(len(xs)-1))
}

// Flaky expects validated records; k=0 selects each scorer's smallest trial count.
func Flaky(run ingest.Run, p policy.Policy, top int, minSD float64, k int) (FlakyReport, error) {
	if err := p.Validate(); err != nil {
		return FlakyReport{}, err
	}
	if top < 1 {
		return FlakyReport{}, fmt.Errorf("top: must be positive")
	}
	if !(minSD >= 0) || math.IsInf(minSD, 0) {
		return FlakyReport{}, fmt.Errorf("min-sd: must be finite and nonnegative")
	}
	if k < 0 {
		return FlakyReport{}, fmt.Errorf("k: must be positive")
	}
	gs, errors := groups(run)
	out := FlakyReport{RunID: run.ID, Seed: p.Seed, ErrorsMode: p.Errors, PassThreshold: p.PassThreshold, Top: top, MinSD: minSD, Cases: []FlakyCase{}, Summaries: []FlakySummary{}, Errors: errors}
	for _, g := range gs {
		summary := FlakySummary{Suite: g.suite, Scorer: g.scorer, K: k}
		var counts [][2]int
		for start := 0; start < len(g.records); {
			end := start + 1
			for end < len(g.records) && g.records[end].CaseID == g.records[start].CaseID {
				end++
			}
			xs, passes := trialMeans(g.records[start:end], p)
			if len(xs) >= 2 {
				c := FlakyCase{Suite: g.suite, Scorer: g.scorer, CaseID: g.records[start].CaseID, Trials: len(xs), SD: sd(xs), PassRate: mean(passes)}
				for _, r := range g.records[start:end] {
					if r.Error != "" {
						c.Errors++
					}
				}
				c.Flaky = mixed(c.PassRate) || c.SD >= minSD
				out.Cases = append(out.Cases, c)
				passed := 0
				for _, pass := range passes {
					if pass == 1 {
						passed++
					}
				}
				counts = append(counts, [2]int{len(xs), passed})
				summary.PassAt1 += stats.PassAtK(len(xs), passed, 1)
				summary.Cases++
				if c.Flaky {
					summary.Flaky++
				}
				summary.MeanSD += c.SD
			}
			start = end
		}
		if summary.Cases > 0 {
			if summary.K == 0 {
				summary.K = counts[0][0]
				for _, count := range counts {
					summary.K = min(summary.K, count[0])
				}
			}
			at, hat := 0.0, 0.0
			for _, count := range counts {
				if count[0] < summary.K {
					continue
				}
				summary.KCases++
				at += stats.PassAtK(count[0], count[1], summary.K)
				hat += stats.PassHatK(count[0], count[1], summary.K)
			}
			if summary.KCases > 0 {
				summary.PassAtK = new(at / float64(summary.KCases))
				summary.PassHatK = new(hat / float64(summary.KCases))
			}
			summary.PassAt1 /= float64(summary.Cases)
			summary.MeanSD /= float64(summary.Cases)
			out.Summaries = append(out.Summaries, summary)
		}
	}
	if len(out.Cases) == 0 {
		return out, fmt.Errorf("flaky needs repeated trials: no case has at least 2 scored trials; emit fresh generations with distinct trial values")
	}
	slices.SortFunc(out.Cases, func(a, b FlakyCase) int {
		if c := cmp.Compare(b.SD, a.SD); c != 0 {
			return c
		}
		if mixed(a.PassRate) != mixed(b.PassRate) {
			if mixed(a.PassRate) {
				return -1
			}
			return 1
		}
		for _, c := range []int{cmp.Compare(a.CaseID, b.CaseID), cmp.Compare(a.Suite, b.Suite), cmp.Compare(a.Scorer, b.Scorer)} {
			if c != 0 {
				return c
			}
		}
		return 0
	})
	out.Cases = out.Cases[:min(top, len(out.Cases))]
	return out, nil
}

func mixed(rate float64) bool { return rate > 0 && rate < 1 }

func trialMeans(rs []schema.Record, p policy.Policy) ([]float64, []float64) {
	// Judgments of one output (shared output_id) are averaged first, so judge
	// noise does not count as trial instability.
	type judgmentMean struct {
		score, pass float64
		n           int
		explicit    bool
	}
	outputs := make(map[string]judgmentMean)
	for _, r := range rs {
		x, pass, ok := score(r, p)
		if !ok {
			continue
		}
		o := outputs[r.OutputID]
		o.score += x
		o.pass += pass
		o.n++
		// Only real pass fields switch to pass votes; an errored record is a
		// score of 0 (as_zero) and must not change how passing is derived.
		o.explicit = o.explicit || r.Pass != nil
		outputs[r.OutputID] = o
	}
	xs, passes := []float64{}, []float64{}
	for start := 0; start < len(rs); {
		end := start + 1
		for end < len(rs) && rs[end].Trial == rs[start].Trial {
			end++
		}
		scores, ps := []float64{}, []float64{}
		explicit := false
		seen := make(map[string]bool)
		for _, r := range rs[start:end] {
			_, _, ok := score(r, p)
			if !ok || seen[r.OutputID] {
				continue
			}
			seen[r.OutputID] = true
			o := outputs[r.OutputID]
			scores = append(scores, o.score/float64(o.n))
			ps = append(ps, o.pass/float64(o.n))
			explicit = explicit || o.explicit
		}
		if len(scores) > 0 {
			x := mean(scores)
			xs = append(xs, x)
			pass := 0.0
			if (explicit && mean(ps) >= 0.5) || (!explicit && x >= p.PassThreshold) {
				pass = 1
			}
			passes = append(passes, pass)
		}
		start = end
	}
	return xs, passes
}

// JudgeCheck requires two non-error judgments to identify a repeated output.
// Gate.Scorers must be empty when no policy file was loaded.
func JudgeCheck(run ingest.Run, p policy.Policy) (JudgeReport, error) {
	if err := p.Validate(); err != nil {
		return JudgeReport{}, err
	}
	gs, errors := groups(run)
	// An errored judgment is a missing value, not a score: counting it as 0
	// would read as judge disagreement. So errors are always left out here.
	out := JudgeReport{RunID: run.ID, Seed: p.Seed, ErrorsMode: "exclude", Confidence: 0.95, Resamples: 10000, Rows: []JudgeRow{}, Errors: errors}
	known := map[string]bool{}
	for _, g := range gs {
		known[g.scorer] = true
		outputs := map[string][]schema.Record{}
		for _, r := range g.records {
			outputs[r.OutputID] = append(outputs[r.OutputID], r)
		}
		ids := make([]string, 0, len(outputs))
		for id := range outputs {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		units := [][]float64{}
		row := JudgeRow{Suite: g.suite, Scorer: g.scorer, Gated: slices.Contains(p.Gate.Scorers, g.scorer)}
		agree, pairs := 0.0, 0.0
		for _, id := range ids {
			rs := outputs[id]
			n := 0
			for _, r := range rs {
				if r.Error == "" {
					n++
				}
			}
			if n < 2 {
				continue
			}
			xs := []float64{}
			for _, r := range rs {
				if r.Error == "" {
					xs = append(xs, *r.Score)
				}
			}
			slices.Sort(xs)
			units = append(units, xs)
			row.Judgments += len(xs)
			row.MeanSD += sd(xs)
			pairs += float64(len(xs)) * float64(len(xs)-1) / 2
			for start := 0; start < len(xs); {
				end := start + 1
				for end < len(xs) && xs[end] == xs[start] {
					end++
				}
				agree += float64(end-start) * float64(end-start-1) / 2
				start = end
			}
		}
		if len(units) == 0 {
			continue
		}
		row.Outputs = len(units)
		row.MeanSD /= float64(len(units))
		row.Agreement = agree / pairs
		if alpha, ok := stats.KrippendorffInterval(units); ok {
			row.Alpha = new(alpha)
			row.Status = judgeStatus(alpha)
			h := fnv.New64a()
			_, _ = h.Write([]byte(url.QueryEscape(g.suite) + "/" + url.QueryEscape(g.scorer) + "/overall"))
			row.Interval = alphaInterval(units, p.Seed^h.Sum64(), out.Resamples)
		} else {
			row.Status = "no_variation"
		}
		if row.Gated && row.Status == "unreliable" {
			out.ExitCode = 1
		}
		out.Rows = append(out.Rows, row)
	}
	for _, scorer := range p.Gate.Scorers {
		if !known[scorer] {
			names := make([]string, 0, len(known))
			for name := range known {
				names = append(names, name)
			}
			slices.Sort(names)
			return out, fmt.Errorf("gate.scorers: %q does not appear in the input; available: %v", scorer, names)
		}
	}
	if len(out.Rows) == 0 {
		return out, fmt.Errorf("judge-check needs repeated judgments: no output has at least 2 non-error judgments; emit repeated scores with a shared output_id")
	}
	return out, nil
}

func judgeStatus(alpha float64) string {
	if alpha >= 0.8 {
		return "reliable"
	}
	if alpha >= 0.667 {
		return "tentative"
	}
	return "unreliable"
}

func alphaInterval(units [][]float64, seed uint64, resamples int) Interval {
	rng := rand.New(rand.NewPCG(seed, 0))
	sample := make([][]float64, len(units))
	draws := make([]float64, 0, resamples)
	for range resamples {
		for i := range sample {
			sample[i] = units[rng.IntN(len(units))]
		}
		if a, ok := stats.KrippendorffInterval(sample); ok {
			draws = append(draws, a)
		}
	}
	// A zero-disagreement draw has undefined alpha. Do not silently discard
	// it and report a narrower, conditional interval as a 95% interval.
	if len(draws) != resamples {
		return Interval{}
	}
	slices.Sort(draws)
	quantile := func(p float64) float64 {
		x := float64(float64(len(draws)-1) * p)
		i := int(x)
		return draws[i] + float64((x-float64(i))*(draws[i+1]-draws[i]))
	}
	return Interval{Lo: new(quantile(0.025)), Hi: new(quantile(0.975))}
}
