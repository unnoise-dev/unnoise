package compare

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"unnoise.dev/internal/ingest"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
	"unnoise.dev/schema"
	"unnoise.dev/stats"
)

func scored(id string, score float64) schema.Record {
	return schema.Record{Schema: "unnoise/v1", Suite: "s", CaseID: id, Scorer: "q", Score: &score}
}

func selected(t *testing.T, id string, rs []schema.Record) ingest.Run {
	t.Helper()
	for i := range rs {
		rs[i].RunID = id
	}
	if err := schema.Validate(rs); err != nil {
		t.Fatal(err)
	}
	return ingest.Run{ID: id, Records: rs}
}

func analyze(t *testing.T, base, head []schema.Record, p policy.Policy) Report {
	t.Helper()
	pairs := pair.Build(selected(t, "base", base), selected(t, "head", head), p.Errors)
	r, err := Analyze(pairs, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func sample() (base, head []schema.Record) {
	for _, suite := range []string{"z", "s"} {
		for _, scorer := range []string{"r", "q"} {
			for i := range 60 {
				b, h := scored(fmt.Sprint(i), .5), scored(fmt.Sprint(i), .4+float64(i%7)/30)
				b.Suite, h.Suite, b.Scorer, h.Scorer = suite, suite, scorer, scorer
				b.Tags = []string{"category:a", "tagged"}
				if i%2 == 0 {
					b.Tags[0] = "category:b"
				}
				base, head = append(base, b), append(head, h)
			}
		}
	}
	return
}

func TestFamilyAndExploratoryConfidence(t *testing.T) {
	t.Parallel()
	base, head := sample()
	p := policy.Default()
	p.Seed, p.Gate.Scorers, p.Gate.Slices = 42, []string{"q"}, []string{"category"}
	r := analyze(t, base, head, p)
	if r.FamilySize != 6 || len(r.Rows) != 16 || r.BaseRunID != "base" || r.HeadRunID != "head" || r.Seed != 42 || !reflect.DeepEqual(r.Policy, p) {
		t.Fatalf("unexpected report metadata: %+v", r)
	}
	wantMembers := []string{"s/q/overall", "s/q/category=a", "s/q/category=b", "z/q/overall", "z/q/category=a", "z/q/category=b"}
	if !slices.Equal(r.FamilyMemberIDs, wantMembers) {
		t.Fatalf("family = %v, want %v", r.FamilyMemberIDs, wantMembers)
	}
	wantOrder := []string{
		"s/q/overall", "s/q/category=a", "s/q/category=b", "s/q/tag=tagged",
		"s/r/overall", "s/r/category=a", "s/r/category=b", "s/r/tag=tagged",
		"z/q/overall", "z/q/category=a", "z/q/category=b", "z/q/tag=tagged",
		"z/r/overall", "z/r/category=a", "z/r/category=b", "z/r/tag=tagged",
	}
	for i, row := range r.Rows {
		want := .95
		if slices.Contains(wantMembers, row.ID) {
			want = 1 - .05/6
		}
		if row.ID != wantOrder[i] || row.Family != slices.Contains(wantMembers, row.ID) || math.Abs(row.Confidence-want) > 1e-15 {
			t.Fatalf("unexpected family/order/confidence: %+v", row)
		}
		if row.Method != "bootstrap" && row.N == 60 || row.Method != "sign_flip" && row.N == 30 {
			t.Fatalf("wrong method: %+v", row)
		}
	}
	// Check that the adjusted confidence is passed to stats, not just displayed.
	pairs := pair.Build(selected(t, "base", base), selected(t, "head", head), p.Errors)
	var cs []stats.PairedCase
	for _, c := range pairs.Groups[0].Cases {
		cs = append(cs, stats.PairedCase{Base: c.Base, Head: c.Head})
	}
	row := r.Rows[0]
	want := stats.Compare(cs, stats.Config{Confidence: row.Confidence, Seed: rowSeed(p.Seed, row.ID)})
	if row.Interval.Lo == nil || row.Interval.Hi == nil || *row.Interval.Lo != want.Interval.Lo || *row.Interval.Hi != want.Interval.Hi || row.Delta != want.Delta {
		t.Fatalf("analysis did not use displayed confidence: %+v vs %+v", row, want)
	}
}

func TestDeterminismAndIndependentRowSeeds(t *testing.T) {
	t.Parallel()
	base, head := sample()
	p := policy.Default()
	p.Seed = 817
	r := analyze(t, base, head, p)
	slices.Reverse(base)
	slices.Reverse(head)
	got := analyze(t, base, head, p)
	a, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(got)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("report changes with record order: %v", err)
	}
	for i := range head {
		head[i].Tags = []string{"extra:new"}
	}
	withSlice := analyze(t, base, head, p)
	for _, before := range r.Rows {
		found := false
		for _, after := range withSlice.Rows {
			if before.ID == after.ID {
				found = true
				if !reflect.DeepEqual(before, after) {
					t.Fatalf("adding an exploratory slice changed row %s", before.ID)
				}
			}
		}
		if !found {
			t.Fatalf("lost row %s", before.ID)
		}
	}
	if rowSeed(0, "s/q/overall") == rowSeed(1, "s/q/overall") || rowSeed(0, "s/q/overall") == rowSeed(0, "s/q/tag=a") {
		t.Fatal("row seeds do not depend on both policy seed and ID")
	}
}

func TestVerdictsAndDefaultExit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		head  float64
		kind  string
		small bool
		exit  int
	}{
		{"regression", .25, stats.Regressed, false, 1},
		{"small regression", .49, stats.Regressed, true, 0},
		{"improvement", .75, stats.Improved, false, 0},
		{"equivalence", .5, stats.NoMeaningfulChange, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var base, head []schema.Record
			for i := range 60 {
				base = append(base, scored(fmt.Sprint(i), .5))
				head = append(head, scored(fmt.Sprint(i), tc.head))
			}
			r := analyze(t, base, head, policy.Default())
			row := r.Rows[0]
			if row.Verdict != tc.kind || row.BelowMinEffect != tc.small || r.Exit.Code != tc.exit || row.CasesNeeded != nil || row.TooFewForInterval {
				t.Fatalf("unexpected verdict or exit: %+v / %+v", row, r.Exit)
			}
			if tc.head != .5 && row.CohenDz != nil {
				t.Fatal("infinite Cohen dz must use null")
			}
			if _, err := json.Marshal(r); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestResolutionHint(t *testing.T) {
	t.Parallel()
	z95 := 1.959963984540054
	// A 60-case pilot with SE=.04/z95 has variance n*SE^2.
	v := 60 * math.Pow(.04/z95, 2)
	if got := RequiredCases(v, 0, .95, .03); got == nil || *got != 292 {
		t.Fatalf("hint = %v, want 292", got)
	}
	if got := RequiredCases(v, 0, .99, .03); got == nil || *got <= 292 {
		t.Fatalf("family hint = %v", got)
	}
	if got := RequiredCases(v, 0, .95, 0); got != nil {
		t.Fatal("zero effect supplied finite hint")
	}
	var base, head []schema.Record
	for i := range 60 {
		base = append(base, scored(fmt.Sprint(i), .5))
		head = append(head, scored(fmt.Sprint(i), .2+float64(i%7)/10))
	}
	r := analyze(t, base, head, policy.Default())
	row := r.Rows[0]
	if row.Verdict != stats.Inconclusive || row.CasesNeeded == nil || row.TooFewForInterval || r.Exit.Code != 0 {
		t.Fatalf("finite inconclusive row lacks a hint: %+v", row)
	}
	pairs := pair.Build(selected(t, "base", base), selected(t, "head", head), r.Policy.Errors)
	want := RequiredCases(DeltaVariance(pairs.Groups[0].Cases), FlipNoise(pairs.Groups[0].Cases), row.Confidence, r.Policy.MinEffect)
	if *row.CasesNeeded != *want {
		t.Fatalf("hint = %g, want %g", *row.CasesNeeded, *want)
	}
}

func TestResolutionFloorUsesRowConfidence(t *testing.T) {
	t.Parallel()
	base := []schema.Record{scored("a", .5), scored("b", .5)}
	for i := range base {
		base[i].Tags = []string{"category:a", "x"}
	}
	p := policy.Default()
	p.Gate.Slices = []string{"category"}
	r := analyze(t, base, base, p)
	for _, row := range r.Rows {
		want := 6.0
		if row.Family {
			want = 7 // Two family members give confidence 0.975.
		}
		if row.CasesNeeded == nil || *row.CasesNeeded != want {
			t.Fatalf("%s: want floor %g, got %+v", row.ID, want, row)
		}
	}
	for _, tc := range []struct{ confidence, want float64 }{{.9, 5}, {.95, 6}, {.99, 8}, {.9375, 6}} { // 0.9375: 5 cases give 2^-4 = alpha exactly, still unbounded
		for _, v := range []float64{0, 1e-8} {
			if got := RequiredCases(v, 0, tc.confidence, .03); got == nil || *got != tc.want {
				t.Fatalf("variance=%g confidence=%g: want %g, got %v", v, tc.confidence, tc.want, got)
			}
		}
	}
}

func TestUnboundedIntervalsAreJSONSafe(t *testing.T) {
	t.Parallel()
	var base, head []schema.Record
	for i := range 4 {
		base = append(base, scored(fmt.Sprint(i), 0))
		head = append(head, scored(fmt.Sprint(i), 1))
	}
	r := analyze(t, base, head, policy.Default())
	row := r.Rows[0]
	if row.Verdict != stats.Inconclusive || !row.TooFewForInterval || row.Interval.Lo != nil || row.Interval.Hi != nil || row.CasesNeeded == nil || *row.CasesNeeded != 340 || row.CohenDz != nil || r.Exit.Code != 0 {
		t.Fatalf("unexpected small-sample report: %+v", row)
	}
	data, err := json.Marshal(r)
	if err != nil || !bytes.Contains(data, []byte(`"interval":{"lo":null,"hi":null}`)) || !bytes.Contains(data, []byte(`"cases_needed":340`)) {
		t.Fatalf("invalid nonfinite JSON convention: %s / %v", data, err)
	}
}

func TestBinaryMcNemar(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name              string
		multi, continuous bool
	}{
		{name: "single trial"}, {name: "multiple trials", multi: true}, {name: "continuous", continuous: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var base, head []schema.Record
			for i := range 8 {
				b, h := 1.0, 0.0
				if i == 6 {
					b, h = 0, 1
				} else if i == 7 {
					b, h = 1, 1
				}
				if tc.continuous && i == 0 {
					h = .5
				}
				base = append(base, scored(fmt.Sprint(i), b))
				head = append(head, scored(fmt.Sprint(i), h))
				if tc.multi {
					b2, h2 := scored(fmt.Sprint(i), b), scored(fmt.Sprint(i), h)
					b2.Trial, h2.Trial = 1, 1
					base, head = append(base, b2), append(head, h2)
				}
			}
			r := analyze(t, base, head, policy.Default())
			p := r.Rows[0].McNemarP
			if tc.multi || tc.continuous {
				if p != nil {
					t.Fatalf("ineligible row has McNemar p=%g", *p)
				}
			} else if p == nil {
				t.Fatal("single-trial binary row lacks McNemar p")
			} else if math.Abs(*p-.125) > 1e-12 {
				t.Fatalf("McNemar p = %.17g, want 0.125", *p)
			}
		})
	}
}

func TestIDsAndEmptyTagComponents(t *testing.T) {
	t.Parallel()
	b, h := scored("a", .5), scored("a", .6)
	b.Tags = []string{":", ":x", "a:b=c", "a=b:c", "a/b:c", "a%2Fb:c"}
	r := analyze(t, []schema.Record{b}, []schema.Record{h}, policy.Default())
	seen := make(map[string]bool)
	if len(r.Rows) != 7 || r.Rows[0].Slice != nil || r.FamilySize != 1 {
		t.Fatalf("empty dimension confused with overall: %+v", r)
	}
	for _, row := range r.Rows {
		if seen[row.ID] {
			t.Fatalf("colliding ID: %s", row.ID)
		}
		seen[row.ID] = true
	}
	if rowID("a/b", "c", nil) == rowID("a", "b/c", nil) {
		t.Fatal("suite/scorer components collide")
	}
}

func TestFilesToReport(t *testing.T) {
	t.Parallel()
	// Exercise the user's native-file path without implementing the T17 CLI.
	dir := t.TempDir()
	var runs []ingest.Run
	for _, id := range []string{"base", "head"} {
		path := filepath.Join(dir, id+".jsonl")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		enc := json.NewEncoder(f)
		for i := range 8 {
			score := .8
			if id == "head" {
				score = .4
			}
			r := scored(fmt.Sprint(i), score)
			r.RunID, r.Tags, r.CostUSD = id, []string{"category:refunds"}, new(.01)
			if err := enc.Encode(r); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		run, err := ingest.Read([]string{path}, "")
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, run)
	}
	p := policy.Default()
	p.Gate.Slices = []string{"category"}
	r, err := Analyze(pair.Build(runs[0], runs[1], p.Errors), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Exit.Code != 1 || r.FamilySize != 2 || len(r.Rows) != 2 || r.Rows[1].Verdict != stats.Regressed || r.Means.Head.CostUSD == nil || *r.Means.Head.CostUSD != .01 {
		t.Fatalf("native files did not produce a regression report: %+v", r)
	}
}

func TestInvalidPolicy(t *testing.T) {
	t.Parallel()
	p := policy.Default()
	p.Confidence = 1
	if _, err := Analyze(pair.Result{}, p, nil); err == nil {
		t.Fatal("invalid policy accepted")
	}
}

func TestRequiredCasesFloorMatchesSignFlip(t *testing.T) {
	t.Parallel()
	for conf, want := range map[float64]float64{0.75: 4, 0.95: 6, 0.99: 8} {
		if got := RequiredCases(0, 0, conf, 0.03); got == nil || *got != want {
			t.Errorf("confidence %g: floor %v, want %g", conf, got, want)
		}
	}
}

func TestDetectableEffect(t *testing.T) {
	t.Parallel()
	// Half the cases move by +step and half by -step, so the mean delta is 0.
	sample := func(n, trials int, step float64) []pair.Case {
		cs := make([]pair.Case, n)
		for i := range cs {
			lo, hi := make([]float64, trials), make([]float64, trials)
			for j := range hi {
				hi[j] = step
			}
			cs[i] = pair.Case{Base: lo, Head: hi}
			if i%2 == 1 {
				cs[i] = pair.Case{Base: hi, Head: lo}
			}
		}
		return cs
	}
	// At the size needed for an effect, about that effect is detectable.
	scores := sample(400, 1, .4)
	d := DetectableEffect(scores, .95)
	if d == nil {
		t.Fatal("400 cases: no detectable effect")
	}
	if n := *RequiredCases(DeltaVariance(scores), 0, .95, *d); math.Abs(n-400) > 5 {
		t.Fatalf("detects %g, which needs %g cases, want about 400", *d, n)
	}
	// The same holds for pass/fail scores, once flips are counted.
	passes := sample(400, 1, 1)
	d = DetectableEffect(passes, .95)
	if n := *RequiredCases(DeltaVariance(passes), FlipNoise(passes), .95, *d); math.Abs(n-400) > 5 {
		t.Fatalf("pass/fail detects %g, which needs %g cases, want about 400", *d, n)
	}
	// Flips add noise to pass/fail scores; repeated trials average it out.
	once, thrice := DetectableEffect(sample(60, 1, 1), .95), DetectableEffect(sample(60, 3, 1), .95)
	plain := DetectableEffect(sample(60, 1, .999), .95)
	if !(*plain < *thrice && *thrice < *once) {
		t.Fatalf("want scores < 3 trials < 1 trial, got %g, %g, %g", *plain, *thrice, *once)
	}
	constant := make([]pair.Case, 60)
	for i := range constant {
		constant[i] = pair.Case{Base: []float64{.5}, Head: []float64{.5}}
	}
	// Pass/fail cases that never change still say what a change would look like.
	if got := DetectableEffect(sample(60, 1, 0), .95); got == nil || math.Abs(*got-.1533) > .0005 {
		t.Errorf("60 unchanged pass/fail cases detect %v, want about 0.153", got)
	}
	for name, got := range map[string]*float64{
		"no cases":                DetectableEffect(nil, .95),
		"too few for an interval": DetectableEffect(sample(5, 1, .4), .95),
		"no variance":             DetectableEffect(constant, .95),
	} {
		if got != nil {
			t.Errorf("%s: got %g, want none", name, *got)
		}
	}
	if DetectableEffect(sample(6, 1, .4), .95) == nil {
		t.Error("6 cases bound the interval at 95% confidence")
	}
}

func TestPassFailAllClearNeedsEnoughCases(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name             string
		n                int
		score, minEffect float64
		want             string
	}{
		{"6 passing cases", 6, 1, .03, stats.Inconclusive},
		{"124 passing cases", 124, 1, .03, stats.Inconclusive},
		{"125 passing cases", 125, 1, .03, stats.NoMeaningfulChange},
		{"125 failing cases", 125, 0, .03, stats.NoMeaningfulChange},
		{"34 cases, larger effect", 34, 1, .1, stats.Inconclusive},
		{"35 cases, larger effect", 35, 1, .1, stats.NoMeaningfulChange},
		{"graded scores", 6, .5, .03, stats.NoMeaningfulChange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var records []schema.Record
			for i := range tc.n {
				records = append(records, scored(fmt.Sprint(i), tc.score))
			}
			p := policy.Default()
			p.MinEffect = tc.minEffect
			row := analyze(t, records, records, p).Rows[0]
			if row.Verdict != tc.want || (row.CasesNeeded != nil) != (tc.want == stats.Inconclusive) {
				t.Fatalf("got %+v, want %s", row, tc.want)
			}
		})
	}
}
