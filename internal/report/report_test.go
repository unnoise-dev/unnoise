package report

import (
	"bytes"
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
)

var update = flag.Bool("update", false, "rewrite renderer golden files")

func fixture() compare.Report {
	r := compare.Report{
		BaseRunID: "base", HeadRunID: "head", Seed: 42, Policy: policy.Default(),
		FamilySize: 1, FamilyMemberIDs: []string{"s/q/overall"},
		Unpaired: compare.Unpaired{BaseOnly: []pair.CaseRef{{Suite: "s", Scorer: "q", ID: "missing"}}, HeadOnly: []pair.CaseRef{{Suite: "s", Scorer: "q", ID: "new"}}},
		Errors:   pair.ErrorCounts{Base: []pair.ErrorCount{{Scorer: "q", Count: 1}}, Head: []pair.ErrorCount{{Scorer: "q", Count: 2}}},
		Means:    compare.Means{Base: compare.ResourceMeans{CostUSD: new(.0123456789), Tokens: new(0.0)}, Head: compare.ResourceMeans{LatencyMS: new(123.456789)}},
		Exit:     compare.Decision{Code: 1, Reasons: []compare.Reason{{Kind: "regression", Action: "fail", RowID: "s/q/overall"}, {Kind: "errors_increased", Action: "warn", Scorer: "q"}}},
	}
	r.Policy.Seed = r.Seed
	for i, kind := range []string{"regressed", "improved", "no_meaningful_change", "inconclusive", "regressed", "inconclusive"} {
		row := compare.Row{ID: "s/q/" + kind, Suite: "s", Scorer: "q", Slice: &pair.Slice{Dimension: "tag", Value: kind}, Confidence: .95, N: 60, Method: "bootstrap", Delta: -.123456789, Interval: compare.Interval{Lo: new(-.23456789), Hi: new(.0123456789)}, CohenDz: new(-.123456789), Verdict: kind}
		if i == 0 {
			row.ID, row.Slice, row.Family = "s/q/overall", nil, true
		}
		if i == 3 {
			row.CasesNeeded = new(218.0)
		}
		if i == 4 {
			row.BelowMinEffect, row.McNemarP = true, new(.0123456789)
		}
		if i == 5 {
			row.N, row.Method, row.Interval, row.CohenDz, row.TooFewForInterval = 4, "sign_flip", compare.Interval{}, nil, true
		}
		r.Rows = append(r.Rows, row)
	}
	return r
}

func TestRenderGoldens(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"txt", "json"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			var err error
			if format == "txt" {
				err = Text(&out, fixture(), true)
			} else {
				err = JSON(&out, fixture())
			}
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", "compare."+format)
			if *update {
				if err := os.WriteFile(path, out.Bytes(), 0644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(out.Bytes(), want) {
				t.Fatalf("output differs from %s; use -update to review and rewrite\n%s", path, out.String())
			}
		})
	}
}

func TestRoundFloat(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ x, want float64 }{
		{1.23456789, 1.23457}, {-1.23456789, -1.23457}, {1234567.89, 1234570},
		{.00000123456789, .00000123457}, {9.999999, 10}, {0, 0}, {math.Copysign(0, -1), 0},
		{math.MaxFloat64, 1.79769e308}, {math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64},
		{1e-300, 1e-300}, {-1e300, -1e300},
	} {
		if got := roundFloat(tc.x); got != tc.want || got == 0 && math.Signbit(got) {
			t.Errorf("roundFloat(%g) = %g, want %g", tc.x, got, tc.want)
		}
		if got := roundFloat(roundFloat(tc.x)); got != tc.want {
			t.Errorf("rounding is not idempotent for %g", tc.x)
		}
	}
}

func TestAllFloatsRoundedWithoutMutation(t *testing.T) {
	t.Parallel()
	r := fixture()
	r.Policy.Confidence, r.Policy.MinEffect, r.Policy.PassThreshold = .95123456789, .03123456789, .5123456789
	r.Policy.Gate.MaxCostIncrease = new(.123456789)
	r.Rows[0].Confidence = .987654321
	before, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := rounded(r)
	var visit func(reflect.Value, reflect.Value)
	visit = func(a, b reflect.Value) {
		switch a.Kind() {
		case reflect.Struct:
			for i := range a.NumField() {
				visit(a.Field(i), b.Field(i))
			}
		case reflect.Slice:
			for i := range a.Len() {
				visit(a.Index(i), b.Index(i))
			}
		case reflect.Pointer:
			if !a.IsNil() {
				visit(a.Elem(), b.Elem())
			}
		case reflect.Float64:
			if b.Float() != roundFloat(a.Float()) {
				t.Errorf("unrounded float %g", b.Float())
			}
		}
	}
	visit(reflect.ValueOf(r), reflect.ValueOf(got))
	var textOut, jsonOut bytes.Buffer
	if err := Text(&textOut, r, true); err != nil {
		t.Fatal(err)
	}
	if err := JSON(&jsonOut, r); err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(r)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("rendering mutated report", err)
	}
}

func TestOptionalSectionsAndExplanations(t *testing.T) {
	t.Parallel()
	r := fixture()
	r.Unpaired, r.Means, r.Exit = compare.Unpaired{}, compare.Means{}, compare.Decision{}
	r.Errors = pair.ErrorCounts{Base: []pair.ErrorCount{{Scorer: "q"}}}
	var out bytes.Buffer
	if err := Text(&out, r, false); err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"unpaired cases:", "error counts:", "resource means:", "exit reasons:", "https://"} {
		if strings.Contains(out.String(), unwanted) {
			t.Errorf("unexpected section %s", unwanted)
		}
	}
	if !strings.HasSuffix(out.String(), "result: pass\n") {
		t.Fatal(out.String())
	}
	r.Rows = append(r.Rows, r.Rows...)
	out.Reset()
	if err := Text(&out, r, true); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"Regressed", "Improved", "No meaningful change", "Inconclusive", "Below min effect", "Too few for interval"} {
		if strings.Count(out.String(), "\n"+kind+": ") != 1 {
			t.Errorf("expected exactly one %s explanation", kind)
		}
	}
	// The explanations link to this heading.
	if doc, err := os.ReadFile("../../docs/explanation.md"); err != nil || !strings.Contains(string(doc), "\n## The verdict rule\n") {
		t.Errorf("docs/explanation.md must keep the heading that --explain links to: %v", err)
	}
	r.Rows = r.Rows[:1]
	out.Reset()
	if err := Text(&out, r, true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "#inconclusive") {
		t.Fatal("explains a verdict that did not appear")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, os.ErrPermission }

func TestWriterErrors(t *testing.T) {
	t.Parallel()
	if err := Text(brokenWriter{}, fixture(), true); err == nil {
		t.Fatal("lost text write error")
	}
	if err := JSON(brokenWriter{}, fixture()); err == nil {
		t.Fatal("lost JSON write error")
	}
}

func TestCasesNeededHint(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		n, needed  float64
		detectable *float64
		want       string
	}{
		{60, 218, new(.0573), "60 cases can detect changes of about 0.057 or more; detecting 0.03 (min_effect) needs about 218 in total"},
		{9, 9000, new(1.08), "9 cases are too few to detect any change; detecting 0.03 (min_effect) needs about 9000 in total"},
		{200, 169, new(.0276), "already past the planned 169 cases"},
	} {
		r := fixture()
		for i := range r.Rows {
			if r.Rows[i].CasesNeeded != nil {
				r.Rows[i].N, r.Rows[i].CasesNeeded, r.Rows[i].DetectableEffect = int(tc.n), new(tc.needed), tc.detectable
			}
		}
		var b bytes.Buffer
		if err := Text(&b, r, false); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), tc.want) {
			t.Fatalf("n=%g needed=%g: missing %q in\n%s", tc.n, tc.needed, tc.want, b.String())
		}
	}
}
