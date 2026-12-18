package compare

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"unnoise.dev/internal/policy"
	"unnoise.dev/schema"
)

func TestResourceMeans(t *testing.T) {
	t.Parallel()
	a1, a2, a3, a4, b := scored("a", .5), scored("a", .5), scored("a", .5), scored("a", .5), scored("b", .5)
	a1.OutputID, a2.OutputID, a3.OutputID, a4.OutputID = "one", "one", "one", "two"
	a2.Trial, a3.Scorer, a4.Trial = 1, "r", 2
	for _, r := range []*schema.Record{&a1, &a2, &a3} {
		r.CostUSD, r.LatencyMS, r.Tokens = new(2.0), new(20.0), new(20.0)
	}
	a4.CostUSD, a4.LatencyMS = new(6.0), new(60.0)
	b.CostUSD, b.Tokens, b.Error = new(0.0), new(0.0), "timeout"
	base := []schema.Record{a1, a2, a3, a4, b}
	head := []schema.Record{scored("a", .6)}
	head[0].CostUSD = new(3.0)
	p := policy.Default()
	p.Errors = "exclude"
	r := analyze(t, base, head, p)
	for _, tc := range []struct {
		name string
		got  *float64
		want float64
	}{
		{"base cost", r.Means.Base.CostUSD, 2},
		{"base latency", r.Means.Base.LatencyMS, 40},
		{"base tokens", r.Means.Base.Tokens, 10},
		{"head cost", r.Means.Head.CostUSD, 3},
	} {
		if tc.got == nil || math.Abs(*tc.got-tc.want) > 1e-12 {
			t.Errorf("%s = %v, want %g", tc.name, tc.got, tc.want)
		}
	}
	if r.Means.Head.LatencyMS != nil || r.Means.Head.Tokens != nil {
		t.Fatal("missing measurements became zero")
	}
	slices.Reverse(base)
	other := analyze(t, base, head, p)
	x, err := json.Marshal(r.Means)
	if err != nil {
		t.Fatal(err)
	}
	y, err := json.Marshal(other.Means)
	if err != nil || string(x) != string(y) {
		t.Fatalf("resource means depend on record order: %s vs %s, %v", x, y, err)
	}
	data, err := json.Marshal(r.Means.Head)
	if err != nil || strings.Contains(string(data), "latency_ms") || strings.Contains(string(data), "tokens") {
		t.Fatalf("absent resource metrics not omitted: %s / %v", data, err)
	}
}

func TestMissingAndExcludedCasesAreReported(t *testing.T) {
	t.Parallel()
	b, h := scored("ok", .5), scored("ok", .5)
	failed := scored("failed", 1)
	failed.Error = "timeout"
	p := policy.Default()
	p.Errors = "exclude"
	r := analyze(t, []schema.Record{b, scored("failed", .5)}, []schema.Record{h, failed, scored("new", 1)}, p)
	// "failed" errored in head but exists there, so it is excluded, not missing.
	if len(r.Unpaired.BaseOnly) != 0 || len(r.Unpaired.HeadOnly) != 1 || r.Unpaired.HeadOnly[0].ID != "new" ||
		r.Errors.Base[0].Count != 0 || r.Errors.Head[0].Count != 1 || r.Rows[0].N != 1 || r.Exit.Code != 0 {
		t.Fatalf("missing cases or errors lost: %+v", r)
	}
	found := false
	for _, reason := range r.Exit.Reasons {
		if reason.Kind == "errors_increased" && reason.Scorer == "q" {
			found = true
		}
	}
	if !found {
		t.Fatal("excluded error increase not reported as its own finding")
	}
}
