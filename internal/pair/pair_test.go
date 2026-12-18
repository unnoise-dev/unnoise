package pair

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"unnoise.dev/internal/ingest"
	"unnoise.dev/schema"
)

func record(id string, score float64) schema.Record {
	return schema.Record{Schema: "unnoise/v1", Suite: "s", CaseID: id, Scorer: "q", Score: &score}
}

func run(t *testing.T, id string, records []schema.Record) ingest.Run {
	t.Helper()
	for i := range records {
		records[i].RunID = id
	}
	if err := schema.Validate(records); err != nil {
		t.Fatal(err)
	}
	return ingest.Run{ID: id, Records: records}
}

func TestBuildRules(t *testing.T) {
	t.Parallel()
	judgments := []schema.Record{record("a", 0), record("a", 1), record("a", 1), record("a", 0)}
	for i := range judgments {
		judgments[i].Trial = i
		judgments[i].OutputID = "one"
	}
	judgments[3].OutputID = "two"
	failed := record("a", 1)
	failed.Error = "timeout"
	onlyError := record("b", 1)
	onlyError.Error, onlyError.Score = "timeout", nil
	tagBase, tagHead := record("a", .2), record("a", .3)
	tagBase.Tags = []string{"category:refunds", "easy", "category:refunds", "key:a:b"}
	tagHead.Tags = []string{"category:billing", "easy", "difficulty:hard"}
	otherSuite, otherScorer := record("a", .4), record("a", .5)
	otherSuite.Suite, otherScorer.Scorer = "z", "r"
	for _, tc := range []struct {
		name                   string
		base, head             []schema.Record
		mode                   string
		groups                 []Group
		baseOnly, headOnly     []CaseRef
		baseErrors, headErrors []ErrorCount
	}{
		{
			name: "suite and scorer grouping", mode: "as_zero",
			base: []schema.Record{otherSuite, otherScorer, record("a", .2)}, head: []schema.Record{otherScorer, record("a", .3), otherSuite},
			groups: []Group{
				{Suite: "s", Scorer: "q", Cases: []Case{{ID: "a", Base: []float64{.2}, Head: []float64{.3}}}},
				{Suite: "s", Scorer: "r", Cases: []Case{{ID: "a", Base: []float64{.5}, Head: []float64{.5}}}},
				{Suite: "z", Scorer: "q", Cases: []Case{{ID: "a", Base: []float64{.4}, Head: []float64{.4}}}},
			}, baseErrors: []ErrorCount{{"q", 0}, {"r", 0}}, headErrors: []ErrorCount{{"q", 0}, {"r", 0}},
		},
		{
			name: "judgment then generation averaging", mode: "as_zero", base: judgments, head: []schema.Record{record("a", .5)},
			groups:     []Group{{Suite: "s", Scorer: "q", Cases: []Case{{ID: "a", Base: []float64{2.0 / 3, 0}, Head: []float64{.5}}}}},
			baseErrors: []ErrorCount{{"q", 0}}, headErrors: []ErrorCount{{"q", 0}},
		},
		{
			name: "errors as zero override scores", mode: "as_zero", base: []schema.Record{record("a", .5), record("b", .5)}, head: []schema.Record{failed, onlyError},
			groups: []Group{{Suite: "s", Scorer: "q", Cases: []Case{
				{ID: "a", Base: []float64{.5}, Head: []float64{0}}, {ID: "b", Base: []float64{.5}, Head: []float64{0}},
			}}}, baseErrors: []ErrorCount{{"q", 0}}, headErrors: []ErrorCount{{"q", 2}},
		},
		{
			// Errored is not missing: both cases exist on both sides, so they
			// leave the statistics without being reported as unpaired.
			name: "exclude drops errored cases without calling them unpaired", mode: "exclude", base: []schema.Record{record("a", .5), onlyError}, head: []schema.Record{failed, record("b", .5)},
			baseOnly: []CaseRef{}, headOnly: []CaseRef{},
			baseErrors: []ErrorCount{{"q", 1}}, headErrors: []ErrorCount{{"q", 1}},
		},
		{
			// A case that errored in base and never ran in head is still missing.
			name: "exclude keeps raw presence for missing cases", mode: "exclude", base: []schema.Record{onlyError}, head: []schema.Record{},
			baseOnly: []CaseRef{{"s", "q", "b"}}, headOnly: []CaseRef{},
			baseErrors: []ErrorCount{{"q", 1}}, headErrors: []ErrorCount{},
		},
		{
			name: "unpaired without errors", mode: "as_zero", base: []schema.Record{record("z", 1), record("a", 1)}, head: []schema.Record{record("d", 0), record("b", 0)},
			baseOnly: []CaseRef{{"s", "q", "a"}, {"s", "q", "z"}}, headOnly: []CaseRef{{"s", "q", "b"}, {"s", "q", "d"}},
			baseErrors: []ErrorCount{{"q", 0}}, headErrors: []ErrorCount{{"q", 0}},
		},
		{
			name: "tag parsing union and deduplication", mode: "as_zero", base: []schema.Record{tagBase}, head: []schema.Record{tagHead},
			groups: []Group{{Suite: "s", Scorer: "q", Cases: []Case{{ID: "a", Base: []float64{.2}, Head: []float64{.3}, Slices: []Slice{
				{"category", "billing"}, {"category", "refunds"}, {"difficulty", "hard"}, {"key", "a:b"}, {"tag", "easy"},
			}}}}}, baseErrors: []ErrorCount{{"q", 0}}, headErrors: []ErrorCount{{"q", 0}},
		},
		{
			name: "fully excluded counted", mode: "exclude", base: []schema.Record{onlyError}, head: []schema.Record{onlyError},
			baseErrors: []ErrorCount{{"q", 1}}, headErrors: []ErrorCount{{"q", 1}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			base := run(t, "base", slices.Clone(tc.base))
			head := run(t, "head", slices.Clone(tc.head))
			r := Build(base, head, tc.mode)
			// Empty lists are serialized as arrays, but are equivalent here.
			if len(r.Groups) != len(tc.groups) || len(r.BaseOnly) != len(tc.baseOnly) || len(r.HeadOnly) != len(tc.headOnly) {
				t.Fatalf("unexpected groups/unpaired: %+v", r)
			}
			for i := range tc.groups {
				want := tc.groups[i]
				for j := range want.Cases {
					if len(want.Cases[j].Base) == 1 {
						want.Cases[j].BaseTrials = []int{0}
					}
					if len(want.Cases[j].Head) == 1 {
						want.Cases[j].HeadTrials = []int{0}
					}
					if want.Cases[j].Slices == nil {
						want.Cases[j].Slices = []Slice{}
					}
				}
				if !reflect.DeepEqual(r.Groups[i], want) {
					t.Fatalf("group = %+v, want %+v", r.Groups[i], want)
				}
			}
			if !slices.Equal(r.BaseOnly, tc.baseOnly) || !slices.Equal(r.HeadOnly, tc.headOnly) ||
				!slices.Equal(r.Errors.Base, tc.baseErrors) || !slices.Equal(r.Errors.Head, tc.headErrors) {
				t.Fatalf("unexpected unpaired/error counts: %+v", r)
			}
			// Reverse the records to exercise map insertion order.
			slices.Reverse(base.Records)
			slices.Reverse(head.Records)
			reordered := Build(base, head, tc.mode)
			if !reflect.DeepEqual(r.Groups, reordered.Groups) || !reflect.DeepEqual(r.Errors, reordered.Errors) ||
				!slices.Equal(r.BaseOnly, reordered.BaseOnly) || !slices.Equal(r.HeadOnly, reordered.HeadOnly) {
				t.Fatal("pairing depends on record order")
			}
		})
	}
}

func TestSymmetryAndNoMutation(t *testing.T) {
	t.Parallel()
	a, b := record("a", .25), record("a", .75)
	a.Tags, b.Tags = []string{"z", "a:b"}, []string{"x:y"}
	base := run(t, "b", []schema.Record{a, record("missing", 1)})
	head := run(t, "h", []schema.Record{record("new", 1), b})
	before, err := json.Marshal([]ingest.Run{base, head})
	if err != nil {
		t.Fatal(err)
	}
	r, swapped := Build(base, head, "as_zero"), Build(head, base, "as_zero")
	after, err := json.Marshal([]ingest.Run{base, head})
	if err != nil || string(before) != string(after) {
		t.Fatalf("pairing mutated input: %v", err)
	}
	if !slices.Equal(r.BaseOnly, swapped.HeadOnly) || !slices.Equal(r.HeadOnly, swapped.BaseOnly) {
		t.Fatal("unpaired lists do not swap")
	}
	for i, g := range r.Groups {
		for j, c := range g.Cases {
			other := swapped.Groups[i].Cases[j]
			if c.ID != other.ID || !slices.Equal(c.Slices, other.Slices) || !slices.Equal(c.Base, other.Head) || !slices.Equal(c.Head, other.Base) {
				t.Fatal("case pairing is not symmetric")
			}
		}
	}
}

func TestExcludedJudgmentsDoNotDropScoredGeneration(t *testing.T) {
	t.Parallel()
	b := []schema.Record{record("a", 1), record("a", 1)}
	b[1].Trial, b[1].OutputID, b[1].Error = 1, "a/0", "timeout"
	b[1].Tags = []string{"source:failed"}
	base, head := run(t, "b", b), run(t, "h", []schema.Record{record("a", .5)})
	for _, tc := range []struct {
		mode string
		mean float64
	}{{"as_zero", .5}, {"exclude", 1}} {
		r := Build(base, head, tc.mode)
		if got := r.Groups[0].Cases[0]; len(got.Base) != 1 || got.Base[0] != tc.mean || !slices.Equal(got.Slices, []Slice{{"source", "failed"}}) {
			t.Fatalf("%s: unexpected generation or lost excluded tag: %+v", tc.mode, got)
		}
	}
}

func TestGenerationTrialLabels(t *testing.T) {
	t.Parallel()
	rs := []schema.Record{record("a", .2), record("a", .3), record("a", .4)}
	for i := range rs {
		rs[i].Trial = []int{10, 2, 3}[i]
	}
	base := run(t, "b", rs)
	// Output IDs sort lexically, so index order alone cannot pair trials.
	got := generationTrials(base.Records, "as_zero")
	if !slices.Equal(got, []int{10, 2, 3}) {
		t.Fatal(got)
	}
	base.Records[1].Error = "timeout"
	if got := generationTrials(base.Records, "exclude"); !slices.Equal(got, []int{10, 3}) {
		t.Fatal(got)
	}
	base.Records[1].OutputID = base.Records[0].OutputID
	if got := generationTrials(base.Records, "as_zero"); got != nil {
		t.Fatal("ambiguous output labels paired", got)
	}
	if got := generationTrials(base.Records, "exclude"); !slices.Equal(got, []int{10, 3}) {
		t.Fatal(got)
	}
	base.Records[1].Error = ""
	base.Records[1].OutputID = "different"
	base.Records[1].Trial = base.Records[0].Trial
	if got := generationTrials(base.Records, "as_zero"); got != nil {
		t.Fatal("ambiguous trial labels paired", got)
	}
}
