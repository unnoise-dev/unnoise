// Package plan estimates case and trial budgets from a pilot comparison.
package plan

import (
	"math"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
)

// Estimate keeps the trial budget beside its required case count.
type Estimate struct {
	Trials      int      `json:"trials"`
	CasesNeeded *float64 `json:"cases_needed"`
}

// Row retains pilot counts so estimates cannot hide limited replication.
type Row struct {
	ID            string      `json:"id"`
	Suite         string      `json:"suite"`
	Scorer        string      `json:"scorer"`
	Slice         *pair.Slice `json:"slice"`
	Family        bool        `json:"family"`
	Confidence    float64     `json:"confidence"`
	N             int         `json:"n"`
	BaseTrials    int         `json:"base_trials"`
	HeadTrials    int         `json:"head_trials"`
	RepeatedCases int         `json:"repeated_cases"`
	Sigma2B       *float64    `json:"sigma2_b"`
	Sigma2W       *float64    `json:"sigma2_w"`
	Estimates     []Estimate  `json:"estimates"`
	Note          string      `json:"note"`
}

// Report omits verdicts because planning precedes a fresh comparison.
type Report struct {
	BaseRunID       string           `json:"base_run_id"`
	HeadRunID       string           `json:"head_run_id"`
	ErrorsMode      string           `json:"errors_mode"`
	MinEffect       float64          `json:"min_effect"`
	Confidence      float64          `json:"confidence"`
	FamilyMemberIDs []string         `json:"family_member_ids"`
	Rows            []Row            `json:"rows"`
	Unpaired        compare.Unpaired `json:"unpaired"`
	Errors          pair.ErrorCounts `json:"errors"`
}

// Analyze reuses compare's row selection, family correction, and normal quantile.
func Analyze(pairs pair.Result, p policy.Policy) (Report, error) {
	analysis, err := compare.AnalysisRows(pairs, p)
	if err != nil {
		return Report{}, err
	}
	r := Report{BaseRunID: pairs.Base.ID, HeadRunID: pairs.Head.ID, ErrorsMode: p.Errors, MinEffect: p.MinEffect, Confidence: p.Confidence, FamilyMemberIDs: []string{}, Rows: []Row{}, Unpaired: compare.Unpaired{BaseOnly: pairs.BaseOnly, HeadOnly: pairs.HeadOnly}, Errors: pairs.Errors}
	for _, a := range analysis {
		row := split(a)
		if row.Family {
			r.FamilyMemberIDs = append(r.FamilyMemberIDs, row.ID)
		}
		trials := []int{1}
		if row.Sigma2W != nil {
			trials = []int{1, 2, 3, 5}
		}
		for _, t := range trials {
			var n *float64
			if row.Sigma2B != nil {
				v := *row.Sigma2B
				if row.Sigma2W != nil {
					v += *row.Sigma2W / float64(t)
				}
				n = compare.RequiredCases(v, a.Z, p.MinEffect)
			}
			row.Estimates = append(row.Estimates, Estimate{Trials: t, CasesNeeded: n})
		}
		r.Rows = append(r.Rows, row)
	}
	return r, nil
}

func split(a compare.AnalysisRow) Row {
	r := Row{ID: a.Row.ID, Suite: a.Row.Suite, Scorer: a.Row.Scorer, Slice: a.Row.Slice, Family: a.Row.Family, Confidence: a.Row.Confidence, N: len(a.Cases), Estimates: []Estimate{}}
	noise := make([]float64, len(a.Cases))
	repeated := make([]bool, len(a.Cases))
	within := 0.0
	for i, c := range a.Cases {
		r.BaseTrials += len(c.Base)
		r.HeadTrials += len(c.Head)
		if len(c.Base) < 2 || len(c.Head) < 2 {
			continue
		}
		w, n := trialVariance(c)
		within += w
		noise[i] = n
		repeated[i] = true
		r.RepeatedCases++
	}
	if r.RepeatedCases == 0 {
		r.Note = "no case has repeated trials on both sides; within-case variance is unknown, so only T=1 is available."
	} else {
		within /= float64(r.RepeatedCases)
		r.Sigma2W = new(within)
	}
	if len(a.Cases) < 2 {
		r.Note = "At least 2 paired cases are needed to estimate between-case variance."
		return r
	}
	correction := 0.0
	if r.RepeatedCases > 0 {
		for i, c := range a.Cases {
			if !repeated[i] {
				// Without replication on both sides, use the row's estimated
				// single-trial noise, assuming equal noise on the two sides.
				noise[i] = within * (1/float64(len(c.Base)) + 1/float64(len(c.Head))) / 2
			}
			correction += noise[i] / float64(len(a.Cases))
		}
		if r.RepeatedCases < len(a.Cases) {
			r.Note = "Within-case noise for cases without repeats on both sides is estimated from the repeated cases."
		}
	}
	r.Sigma2B = new(math.Max(0, compare.DeltaVariance(a.Cases)-correction))
	return r
}

func trialVariance(c pair.Case) (float64, float64) {
	// Matching trial labels permit an unbiased sample variance of paired
	// deltas, retaining their covariance. Otherwise independent trial means
	// have variance s_base^2/n_base + s_head^2/n_head. Their single-trial
	// variance is s_base^2+s_head^2; this also handles unequal trial counts
	// without imposing a common T_case.
	if len(c.Base) == len(c.Head) && len(c.BaseTrials) == len(c.Base) && len(c.HeadTrials) == len(c.Head) {
		head := make(map[int]float64, len(c.Head))
		for i, id := range c.HeadTrials {
			head[id] = c.Head[i]
		}
		ds := make([]float64, 0, len(c.Base))
		for i, id := range c.BaseTrials {
			if x, ok := head[id]; ok {
				ds = append(ds, x-c.Base[i])
			}
		}
		if len(ds) == len(c.Base) {
			w := variance(ds)
			return w, w / float64(len(ds))
		}
	}
	b, h := variance(c.Base), variance(c.Head)
	return b + h, b/float64(len(c.Base)) + h/float64(len(c.Head))
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func variance(xs []float64) float64 {
	m, ss := mean(xs), 0.0
	for _, x := range xs {
		d := x - m
		ss += float64(d * d)
	}
	return ss / float64(len(xs)-1)
}
