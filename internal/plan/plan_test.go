package plan

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
	"unnoise.dev/schema"
)

func closeTo(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > 1e-12 {
		t.Fatalf("got %.17g want %.17g", got, want)
	}
}

func pilot(cs ...pair.Case) pair.Result {
	return pair.Result{Groups: []pair.Group{{Suite: "s", Scorer: "q", Cases: cs}}}
}

func TestVarianceSplit(t *testing.T) {
	t.Parallel()
	cs := []pair.Case{
		{Base: []float64{.2, .4}, Head: []float64{.3, .7}, BaseTrials: []int{0, 1}, HeadTrials: []int{0, 1}},
		{Base: []float64{.3, .5}, Head: []float64{.1, .3}, BaseTrials: []int{0, 1}, HeadTrials: []int{0, 1}},
	}
	r, err := Analyze(pilot(cs...), policy.Default())
	if err != nil {
		t.Fatal(err)
	}
	row := r.Rows[0]
	// Case deltas are .2 and -.2: sample variance .08. Within-case
	// delta variances are .02 and 0, so the mean noise of a mean is .005.
	closeTo(t, *row.Sigma2W, .01)
	closeTo(t, *row.Sigma2B, .075)
	if row.N != 2 || row.BaseTrials != 4 || row.HeadTrials != 4 || row.RepeatedCases != 2 || len(row.Estimates) != 4 {
		t.Fatal(row)
	}
	z := math.Sqrt2 * math.Erfinv(.95)
	for i, trials := range []int{1, 2, 3, 5} {
		want := math.Ceil(math.Pow(z+1.2815515655446004, 2) * (.075 + .01/float64(trials)) / .0009)
		if row.Estimates[i].Trials != trials || *row.Estimates[i].CasesNeeded != want {
			t.Fatalf("T=%d got %+v want %g", trials, row.Estimates[i], want)
		}
	}
	cr, err := compare.Analyze(pilot(cs...), policy.Default(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Compare budgets the pilot's two-trial means; plan's T=1 adds trial noise.
	if cr.Rows[0].CasesNeeded == nil || *cr.Rows[0].CasesNeeded >= *row.Estimates[0].CasesNeeded {
		t.Fatal("repeated-trial planning should differ from compare's hint")
	}
}

func TestTrialVariance(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		c        pair.Case
		w, noise float64
	}{
		{"paired labels despite output ordering", pair.Case{Base: []float64{0, .2}, Head: []float64{.4, .2}, BaseTrials: []int{2, 10}, HeadTrials: []int{10, 2}}, 0, 0},
		{"unequal counts", pair.Case{Base: []float64{0, .2}, Head: []float64{0, .2, .4}, BaseTrials: []int{0, 1}, HeadTrials: []int{0, 1, 2}}, math.NaN(), math.NaN()},
		{"different labels", pair.Case{Base: []float64{0, .2}, Head: []float64{0, .2}, BaseTrials: []int{0, 1}, HeadTrials: []int{2, 3}}, math.NaN(), math.NaN()},
		{"partially overlapping labels", pair.Case{Base: []float64{0, .2}, Head: []float64{0, .2}, BaseTrials: []int{0, 1}, HeadTrials: []int{1, 2}}, math.NaN(), math.NaN()},
		{"ambiguous labels", pair.Case{Base: []float64{0, .2}, Head: []float64{0, .2}}, math.NaN(), math.NaN()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, n := trialVariance(tc.c)
			if math.IsNaN(tc.w) {
				if !math.IsNaN(w) || !math.IsNaN(n) {
					t.Fatal("unmatched labels supplied within-case variance")
				}
			} else {
				closeTo(t, w, tc.w)
				closeTo(t, n, tc.noise)
			}
		})
	}
}

func TestSparseAndClampedVariance(t *testing.T) {
	t.Parallel()
	c := pair.Case{Base: []float64{0, 1}, Head: []float64{1, 0}, BaseTrials: []int{0, 1}, HeadTrials: []int{0, 1}}
	r, err := Analyze(pilot(c, c), policy.Default())
	if err != nil {
		t.Fatal(err)
	}
	if *r.Rows[0].Sigma2B != 0 || *r.Rows[0].Sigma2W != 2 {
		t.Fatal(r.Rows[0])
	}
	for _, cs := range [][]pair.Case{
		{{Base: []float64{0}, Head: []float64{.1}}, {Base: []float64{0}, Head: []float64{.3}}},
		{{Base: []float64{0}, Head: []float64{.1}}},
		{c},
	} {
		r, err := Analyze(pilot(cs...), policy.Default())
		if err != nil {
			t.Fatal(err)
		}
		row := r.Rows[0]
		if row.Note == "" {
			t.Fatal("missing limited-pilot explanation")
		}
		if len(cs) == 1 && (row.Sigma2B != nil || row.Estimates[0].CasesNeeded != nil) {
			t.Fatal("one case supplied between-case variance")
		}
		if row.RepeatedCases == 0 && (len(row.Estimates) != 1 || row.Sigma2W != nil) {
			t.Fatal("invented within-case variance")
		}
	}
	r, err = Analyze(pilot(c, pair.Case{Base: []float64{0}, Head: []float64{0}}), policy.Default())
	if err != nil {
		t.Fatal(err)
	}
	if r.Rows[0].RepeatedCases != 1 || r.Rows[0].Note == "" {
		t.Fatal("partial replication not explained")
	}
}

func TestRowSelectionMatchesCompare(t *testing.T) {
	t.Parallel()
	cs := make([]pair.Case, 60)
	for i := range cs {
		cs[i] = pair.Case{Base: []float64{.5}, Head: []float64{.05 + float64(i%7)*.15}, Slices: []pair.Slice{{Dimension: "category", Value: "a"}, {Dimension: "tag", Value: "x"}}}
	}
	p := policy.Default()
	p.Gate.Slices = []string{"category"}
	pairs := pilot(cs...)
	// Name validation uses the original records, as in the CLI.
	pairs.Base.Records = append(pairs.Base.Records, schema.Record{Scorer: "q", Tags: []string{"category:a", "x"}})
	before, _ := json.Marshal(pairs)
	pr, err := Analyze(pairs, p)
	if err != nil {
		t.Fatal(err)
	}
	cr, err := compare.Analyze(pairs, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pr.FamilyMemberIDs, cr.FamilyMemberIDs) || len(pr.Rows) != len(cr.Rows) {
		t.Fatal("family or selection diverged")
	}
	for i, row := range pr.Rows {
		c := cr.Rows[i]
		if c.CasesNeeded == nil {
			t.Fatalf("expected inconclusive hint for %s", c.ID)
		}
		if *row.Estimates[0].CasesNeeded != *c.CasesNeeded {
			t.Fatalf("T=1 differs from compare hint for %s: %g vs %g", row.ID, *row.Estimates[0].CasesNeeded, *c.CasesNeeded)
		}
		if row.ID != c.ID || row.Confidence != c.Confidence || row.Family != c.Family || row.N != c.N {
			t.Fatal("row diverged")
		}
	}
	after, _ := json.Marshal(pairs)
	if string(before) != string(after) {
		t.Fatal("analysis mutated pilot")
	}
}

func TestInvalidPolicyAndNames(t *testing.T) {
	t.Parallel()
	p := policy.Default()
	p.Confidence = 1
	if _, err := Analyze(pair.Result{}, p); err == nil {
		t.Fatal("invalid confidence accepted")
	}
	p = policy.Default()
	p.Gate.Scorers = []string{"typo"}
	if _, err := Analyze(pair.Result{}, p); err == nil {
		t.Fatal("unknown scorer accepted")
	}
}

func TestSingleTrialSignFlipHintParity(t *testing.T) {
	t.Parallel()
	cs := make([]pair.Case, 12)
	for i := range cs {
		cs[i] = pair.Case{Base: []float64{.5}, Head: []float64{.05 + float64(i%7)*.15}}
	}
	p := policy.Default()
	pr, err := Analyze(pilot(cs...), p)
	if err != nil {
		t.Fatal(err)
	}
	cr, err := compare.Analyze(pilot(cs...), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cr.Rows[0].CasesNeeded == nil || *cr.Rows[0].CasesNeeded != *pr.Rows[0].Estimates[0].CasesNeeded {
		t.Fatal("sign-flip hint diverged", cr.Rows[0], pr.Rows[0])
	}
}

func TestPlanningBudgetsUseVarianceNotEffect(t *testing.T) {
	t.Parallel()
	cs := []pair.Case{{Base: []float64{.5}, Head: []float64{.2}}, {Base: []float64{.5}, Head: []float64{.8}}}
	p := policy.Default()
	first, err := Analyze(pilot(cs...), p)
	if err != nil {
		t.Fatal(err)
	}
	for i := range cs {
		cs[i].Head[0] += .1
	}
	second, err := Analyze(pilot(cs...), p)
	if err != nil {
		t.Fatal(err)
	}
	if *first.Rows[0].Estimates[0].CasesNeeded != *second.Rows[0].Estimates[0].CasesNeeded {
		t.Fatal("observed effect changed planning budget")
	}
	p.MinEffect = 0
	r, err := Analyze(pilot(cs...), p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Rows[0].Estimates[0].CasesNeeded != nil {
		t.Fatal("zero effect yielded finite budget")
	}
	p.MinEffect = math.SmallestNonzeroFloat64
	r, err = Analyze(pilot(cs...), p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Rows[0].Estimates[0].CasesNeeded != nil {
		t.Fatal("overflowed budget should be null")
	}
}

func TestPassFailEstimates(t *testing.T) {
	t.Parallel()
	// Identical runs show no variance, but a real drop would still flip cases.
	c := pair.Case{Base: []float64{1, 1}, Head: []float64{1, 1}, BaseTrials: []int{0, 1}, HeadTrials: []int{0, 1}}
	r, err := Analyze(pilot(c, c), policy.Default())
	if err != nil {
		t.Fatal(err)
	}
	k := math.Pow(math.Sqrt2*math.Erfinv(.95)+1.2815515655446004, 2)
	for _, e := range r.Rows[0].Estimates {
		if want := math.Ceil(k * (.03 - .0009) / float64(e.Trials) / .0009); *e.CasesNeeded != want {
			t.Errorf("T=%d: got %g, want %g", e.Trials, *e.CasesNeeded, want)
		}
	}
}
