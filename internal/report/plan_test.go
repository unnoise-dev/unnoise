package report

import (
	"bytes"
	"encoding/json"
	"testing"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/plan"
)

func TestPlanRendering(t *testing.T) {
	t.Parallel()
	x := .123456789
	r := plan.Report{MinEffect: x, Confidence: x, FamilyMemberIDs: []string{}, Rows: []plan.Row{{ID: "s/q/overall", Confidence: x, DetectableEffect: new(x), Sigma2B: new(x), Sigma2W: new(x), Estimates: []plan.Estimate{{Trials: 1, CasesNeeded: new(123456789.0)}, {Trials: 2}}, Note: "Limited pilot."}}, Unpaired: compare.Unpaired{BaseOnly: []pair.CaseRef{{Suite: "s", Scorer: "q", ID: "missing"}}, HeadOnly: []pair.CaseRef{{Suite: "s", Scorer: "q", ID: "new"}}}, Errors: pair.ErrorCounts{Base: []pair.ErrorCount{{Scorer: "q", Count: 1}}}}
	before, _ := json.Marshal(r)
	var out bytes.Buffer
	if err := PlanJSON(&out, r); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte("0.123456789")) || !bytes.Contains(out.Bytes(), []byte("0.123457")) || !bytes.Contains(out.Bytes(), []byte(`"cases_needed": null`)) {
		t.Fatal(out.String())
	}
	after, _ := json.Marshal(r)
	if !bytes.Equal(before, after) {
		t.Fatal("rendering mutated report")
	}
	out.Reset()
	if err := PlanText(&out, r); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"detects", "0.12", "unknown", "Limited pilot.", "missing from head", "only in head", "count=1"} {
		if !bytes.Contains(out.Bytes(), []byte(want)) {
			t.Fatal(out.String())
		}
	}
	for _, render := range []func() error{func() error { return PlanJSON(brokenWriter{}, r) }, func() error { return PlanText(brokenWriter{}, r) }} {
		if err := render(); err == nil {
			t.Fatal("writer failure lost")
		}
	}
}
