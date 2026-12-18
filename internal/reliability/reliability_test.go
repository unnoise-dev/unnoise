package reliability

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"unnoise.dev/internal/ingest"
	"unnoise.dev/internal/policy"
	"unnoise.dev/schema"
)

func record(id string, trial int, output string, x float64) schema.Record {
	return schema.Record{Schema: "unnoise/v1", RunID: "run", Suite: "suite", Scorer: "quality", CaseID: id, Trial: trial, OutputID: output, Score: new(x)}
}

func input(t *testing.T, rs ...schema.Record) ingest.Run {
	t.Helper()
	if err := schema.Validate(rs); err != nil {
		t.Fatal(err)
	}
	return ingest.Run{ID: "run", Records: rs}
}

func near(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > 1e-10 {
		t.Fatalf("got %.12g, want %.12g", got, want)
	}
}

func TestFlakyTrialRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		rs       []schema.Record
		sd, rate float64
		flaky    bool
	}{
		{"sample SD", []schema.Record{record("c", 0, "a", 0), record("c", 1, "b", 1)}, math.Sqrt(0.5), 0.5, true},
		{"judge noise averaged", []schema.Record{record("c", 0, "a", 0), record("c", 0, "b", 1), record("c", 1, "c", 0), record("c", 1, "d", 1)}, 0, 1, false},
		{"shared output judge noise", []schema.Record{record("c", 0, "shared", 0), record("c", 1, "shared", 1)}, 0, 1, false},
		{"trials equal weight", []schema.Record{record("c", 0, "a", 0), record("c", 0, "b", 0), record("c", 0, "c", 0), record("c", 1, "d", 1)}, math.Sqrt(0.5), 0.5, true},
		{"threshold on mean", []schema.Record{record("c", 0, "a", 0.4), record("c", 0, "b", 0.4), record("c", 0, "c", 0.9), record("c", 1, "d", 1.7/3)}, 0, 1, false},
		{"SD flags without mixed passes", []schema.Record{record("c", 0, "a", 0.6), record("c", 1, "b", 1)}, math.Sqrt(0.08), 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, err := Flaky(input(t, tc.rs...), policy.Default(), 20, 0.1, 0)
			if err != nil {
				t.Fatal(err)
			}
			c := r.Cases[0]
			near(t, c.SD, tc.sd)
			near(t, c.PassRate, tc.rate)
			if c.Flaky != tc.flaky || c.Trials != 2 || r.Summaries[0].Cases != 1 {
				t.Fatalf("%+v", r)
			}
		})
	}
	// Explicit pass takes precedence over a contradictory score; missing pass
	// values in that same trial are derived from the policy threshold.
	a, b, c := record("c", 0, "a", 0.9), record("c", 0, "b", 0.9), record("c", 1, "c", 0.9)
	a.Pass = new(false)
	b.Pass = new(false)
	r, err := Flaky(input(t, a, b, c), policy.Default(), 20, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	near(t, r.Cases[0].PassRate, 0.5)
	if !r.Cases[0].Flaky {
		t.Fatal("mixed passes must flag even with zero SD")
	}
	// Both boundaries are inclusive.
	a.Pass = new(false)
	b.Pass = new(true)
	c.Pass = new(true)
	r, err = Flaky(input(t, a, b, c), policy.Default(), 20, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	near(t, r.Cases[0].PassRate, 1)
	if !r.Cases[0].Flaky {
		t.Fatal("SD equal to cutoff must flag")
	}
}

func TestFlakyErrorsAndNamespaces(t *testing.T) {
	t.Parallel()
	a, b := record("c", 0, "a", 0.8), record("c", 1, "b", 1)
	b.Error = "crash"
	b.Pass = new(true)
	for _, mode := range []string{"as_zero", "exclude"} {
		p := policy.Default()
		p.Errors = mode
		r, err := Flaky(input(t, a, b), p, 20, 0.1, 0)
		if mode == "exclude" {
			if err == nil || !strings.Contains(err.Error(), "trial") {
				t.Fatal("excluded errors must not supply trials")
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			near(t, r.Cases[0].PassRate, 0.5)
			near(t, r.Cases[0].SD, 0.8/math.Sqrt2)
			if r.Errors[0].Count != 1 {
				t.Fatal(r.Errors)
			}
		}
	}
	for _, other := range []schema.Record{record("other", 1, "b", 1), func() schema.Record { r := b; r.Suite = "other"; return r }(), func() schema.Record { r := b; r.Scorer = "other"; return r }()} {
		if _, err := Flaky(input(t, a, other), policy.Default(), 20, 0.1, 0); err == nil {
			t.Fatal("namespaces were combined")
		}
	}
	for _, flags := range []struct {
		top int
		sd  float64
	}{{0, 0.1}, {-1, 0.1}, {1, -0.1}, {1, math.NaN()}, {1, math.Inf(1)}} {
		if _, err := Flaky(input(t, a, b), policy.Default(), flags.top, flags.sd, 0); err == nil {
			t.Fatal("invalid cutoff accepted")
		}
	}
}

func TestFlakyRankingAndSummary(t *testing.T) {
	t.Parallel()
	var rs []schema.Record
	for _, id := range []string{"z", "a", "mixed"} {
		for trial := range 2 {
			r := record(id, trial, fmt.Sprintf("%s/%d", id, trial), 0.75)
			r.Pass = new(id != "mixed" || trial == 0)
			rs = append(rs, r)
		}
	}
	run := input(t, rs...)
	r, err := Flaky(run, policy.Default(), 2, 0.1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Cases) != 2 || r.Cases[0].CaseID != "mixed" || r.Cases[1].CaseID != "a" || r.Summaries[0].Cases != 3 || r.Summaries[0].Flaky != 1 {
		t.Fatalf("%+v", r)
	}
	slices.Reverse(run.Records)
	other, err := Flaky(run, policy.Default(), 2, 0.1, 0)
	if err != nil || !reflect.DeepEqual(r, other) {
		t.Fatal("record order changed flakiness")
	}
}

func TestJudgeUnitsAndAgreement(t *testing.T) {
	t.Parallel()
	// Shared output IDs connect judgments across case and trial labels.
	rs := []schema.Record{record("a", 0, "x", 0), record("b", 0, "x", 1), record("a", 1, "y", 1), record("b", 1, "y", 1), record("c", 1, "y", 0), record("single", 0, "single", 0.2)}
	r, err := JudgeCheck(input(t, rs...), policy.Default())
	if err != nil {
		t.Fatal(err)
	}
	row := r.Rows[0]
	if row.Outputs != 2 || row.Judgments != 5 || row.Alpha == nil || row.Status != "unreliable" || row.Gated || r.ExitCode != 0 {
		t.Fatalf("%+v", r)
	}
	near(t, *row.Alpha, -1.0/3)
	near(t, row.Agreement, 0.25)
	near(t, row.MeanSD, (math.Sqrt(0.5)+math.Sqrt(1.0/3))/2)
	if row.Interval.Lo == nil || row.Interval.Hi == nil {
		t.Fatal("missing interval")
	}
	if *row.Interval.Lo > *row.Alpha || *row.Interval.Hi < *row.Alpha {
		t.Fatal("interval excludes estimate")
	}
	for _, other := range []schema.Record{func() schema.Record { r := rs[1]; r.Suite = "other"; return r }(), func() schema.Record { r := rs[1]; r.Scorer = "other"; return r }()} {
		if _, err := JudgeCheck(input(t, rs[0], other), policy.Default()); err == nil {
			t.Fatal("namespaces combined")
		}
	}
}

func TestJudgeErrorsVariationAndGate(t *testing.T) {
	t.Parallel()
	a, b, c := record("a", 0, "x", 1), record("b", 0, "x", 1), record("c", 0, "x", 1)
	c.Error = "failed"
	for _, mode := range []string{"as_zero", "exclude"} {
		p := policy.Default()
		p.Errors = mode
		p.Gate.Scorers = []string{"quality"}
		r, err := JudgeCheck(input(t, a, b, c), p)
		if err != nil {
			t.Fatal(err)
		}
		row := r.Rows[0]
		if r.Errors[0].Count != 1 {
			t.Fatal("errors not reported")
		}
		// An errored judgment is missing, never a 0, whatever the errors mode.
		if row.Alpha != nil || row.Interval.Lo != nil || row.Status != "no_variation" || row.Judgments != 2 || r.ExitCode != 0 {
			t.Fatalf("%+v", r)
		}
		// Errors never qualify an output as having two non-error judgments.
		if _, err := JudgeCheck(input(t, a, c), p); err == nil {
			t.Fatal("error qualified a singleton")
		}
	}
	p := policy.Default()
	p.Gate.Scorers = []string{"typo"}
	if _, err := JudgeCheck(input(t, a, b), p); err == nil || !strings.Contains(err.Error(), "quality") {
		t.Fatal("unknown gate scorer accepted")
	}
	for _, tc := range []struct {
		a      float64
		status string
	}{{0.8, "reliable"}, {0.799999, "tentative"}, {0.667, "tentative"}, {0.666999, "unreliable"}, {-1, "unreliable"}} {
		if got := judgeStatus(tc.a); got != tc.status {
			t.Fatalf("%g: %s", tc.a, got)
		}
	}
	// Distinct constant outputs have perfect agreement, but resampling only
	// one constant output can make the interval undefined.
	r, err := JudgeCheck(input(t, a, b, record("c", 0, "y", 0), record("d", 0, "y", 0)), policy.Default())
	if err != nil {
		t.Fatal(err)
	}
	if r.Rows[0].Status != "reliable" || *r.Rows[0].Alpha != 1 || r.Rows[0].Interval.Lo != nil {
		t.Fatalf("%+v", r)
	}
}

func TestJudgeDeterminism(t *testing.T) {
	t.Parallel()
	rs := []schema.Record{}
	for i := range 12 {
		for j := range 3 {
			rs = append(rs, record(fmt.Sprint(i), j, fmt.Sprint(i), float64(i+j)/15))
		}
	}
	run := input(t, rs...)
	p := policy.Default()
	p.Seed = 41
	a, err := JudgeCheck(run, p)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(run.Records)
	b, err := JudgeCheck(run, p)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("record order or repeat changed output")
	}
	p.Seed++
	c, err := JudgeCheck(run, p)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(a.Rows, c.Rows) {
		t.Fatal("seed did not change bootstrap")
	}
	p.Seed = 41
	extra := slices.Clone(run.Records)
	for i := range extra {
		extra[i].Scorer = "another"
	}
	run.Records = append(run.Records, extra...)
	d, err := JudgeCheck(run, p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Rows[0], d.Rows[1]) {
		t.Fatal("another scorer changed row seed")
	}
}

func TestSimulatedJudgeGroundTruth(t *testing.T) {
	t.Parallel()
	for _, seed := range []uint64{7, 17, 47} {
		rng := rand.New(rand.NewPCG(seed, 0))
		rs := []schema.Record{}
		// Independent uniforms: Var(true)=.2^2/3, Var(noise)=.1^2/3,
		// hence population alpha=.8. No clipping changes those variances.
		for i := range 400 {
			truth := 0.5 + (rng.Float64()*2-1)*0.2
			for j := range 3 {
				rs = append(rs, record(fmt.Sprint(i), j, fmt.Sprint(i), truth+(rng.Float64()*2-1)*0.1))
			}
		}
		r, err := JudgeCheck(input(t, rs...), policy.Default())
		if err != nil {
			t.Fatal(err)
		}
		row := r.Rows[0]
		if row.Alpha == nil || math.Abs(*row.Alpha-0.8) > 0.06 || row.Interval.Lo == nil || row.Interval.Hi == nil {
			t.Fatalf("seed=%d: %+v", seed, row)
		}
		if *row.Interval.Lo >= *row.Interval.Hi || *row.Interval.Hi-*row.Interval.Lo > 0.15 {
			t.Fatalf("implausible bootstrap interval: %+v", row.Interval)
		}
	}
}

func TestSimulatedFlakyGroundTruth(t *testing.T) {
	t.Parallel()
	for _, seed := range []uint64{7, 17, 47} {
		rng := rand.New(rand.NewPCG(seed, 0))
		rs := []schema.Record{}
		for i := range 100 {
			for trial := range 4 {
				truth := 0.8
				if i < 20 && trial%2 == 0 {
					truth = 0.2
				}
				for judge := range 3 {
					// Multiple output labels in the same generation exercise the
					// trial mean without treating judgments as fresh trials.
					rs = append(rs, record(fmt.Sprintf("c%03d", i), trial, fmt.Sprintf("%d/%d/%d", i, trial, judge), truth+(rng.Float64()*2-1)*0.03))
				}
			}
		}
		r, err := Flaky(input(t, rs...), policy.Default(), 100, 0.1, 0)
		if err != nil {
			t.Fatal(err)
		}
		found, falseFlags := 0, 0
		for _, c := range r.Cases {
			if c.Flaky {
				if c.CaseID < "c020" {
					found++
				} else {
					falseFlags++
				}
			}
		}
		if found != 20 || falseFlags > 2 {
			t.Fatalf("seed=%d: recovered %d/20, false flags %d", seed, found, falseFlags)
		}
	}
}

func TestFlakyErrorDoesNotSwitchPassRule(t *testing.T) {
	t.Parallel()
	e := record("c", 0, "c/0", 0)
	e.Score, e.Error = nil, "timeout"
	rs := []schema.Record{record("c", 0, "c/0", 0.6), record("c", 0, "c/0", 0.6), e, record("c", 1, "c/1", 0.4)}
	for i := range rs {
		rs[i].Judgment = i
	}
	rs[3].Judgment = 0
	r, err := Flaky(input(t, rs...), policy.Default(), 20, 0.1, 0)
	if err != nil || r.Cases[0].PassRate != 0 || r.Cases[0].Flaky {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestFlakyOrderInvariant(t *testing.T) {
	t.Parallel()
	rs := []schema.Record{record("c", 0, "c/0", 0.97), record("c", 0, "c/0", 0.12), record("c", 0, "c/0", 0.41), record("c", 1, "c/1", 0.4)}
	rs[1].Judgment, rs[2].Judgment = 1, 2
	a, err := Flaky(input(t, rs...), policy.Default(), 20, 0.1, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Flaky(input(t, rs[0], rs[2], rs[1], rs[3]), policy.Default(), 20, 0.1, 0)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatalf("order changed the report:\n%+v\n%+v", a, b)
	}
}

func TestFlakyPassMetrics(t *testing.T) {
	t.Parallel()
	var rs []schema.Record
	for i, xs := range [][]float64{{0, 1}, {1, 1, 0}, {0, 0, 0, 0}} {
		for trial, x := range xs {
			r := record(fmt.Sprint(i), trial, "", x)
			rs = append(rs, r)
		}
	}
	for _, k := range []int{0, 1, 3, 5} {
		r, err := Flaky(input(t, rs...), policy.Default(), 1, .1, k)
		if err != nil {
			t.Fatal(err)
		}
		s := r.Summaries[0]
		closeFloat := func(got, want float64) {
			t.Helper()
			if math.Abs(got-want) > 1e-12 {
				t.Fatalf("k=%d got %g want %g", k, got, want)
			}
		}
		closeFloat(s.PassAt1, (.5+2.0/3)/3)
		if k == 0 {
			if s.K != 2 || s.KCases != 3 {
				t.Fatal(s)
			}
			closeFloat(*s.PassAtK, 2.0/3)
			closeFloat(*s.PassHatK, 1.0/9)
		} else if k == 1 {
			if s.KCases != 3 {
				t.Fatal(s)
			}
			closeFloat(*s.PassAtK, s.PassAt1)
			closeFloat(*s.PassHatK, s.PassAt1)
		} else if k == 3 {
			if s.KCases != 2 {
				t.Fatal(s)
			}
			closeFloat(*s.PassAtK, .5)
			closeFloat(*s.PassHatK, 0)
		} else if s.KCases != 0 || s.PassAtK != nil || s.PassHatK != nil {
			t.Fatal(s)
		}
	}
}
