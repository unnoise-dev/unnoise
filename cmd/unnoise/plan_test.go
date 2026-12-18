package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"unnoise.dev/internal/plan"
)

func TestPlanGoldens(t *testing.T) {
	t.Parallel()
	for scenario := 1; scenario <= 2; scenario++ {
		for _, asJSON := range []bool{false, true} {
			args := demoArgs(scenario, asJSON)
			args[0] = "plan"
			out := invoke(t, args, 0)
			if asJSON {
				var r plan.Report
				if err := json.Unmarshal(out, &r); err != nil {
					t.Fatal(err)
				}
				if len(r.Rows) == 0 || r.Rows[0].N != []int{60, 200}[scenario-1] || len(r.Rows[0].Estimates) != 1 || r.Rows[0].Note == "" {
					t.Fatal(r)
				}
				if bytes.Contains(out, []byte(`"verdict"`)) || bytes.Contains(out, []byte(`"exit"`)) {
					t.Fatal("planning emitted a gating decision")
				}
			}
			if !bytes.Equal(out, invoke(t, args, 0)) {
				t.Fatal("planning is not deterministic")
			}
			ext := "txt"
			if asJSON {
				ext = "json"
			}
			reliabilityGolden(t, filepath.Join(demoDir(scenario), "plan."+ext), out)
		}
	}
}

func TestPlanUsageAndErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"plan"}, "requires BASE and HEAD"},
		{[]string{"plan", "--confidence", "1", "a", "b"}, "confidence:"},
		{[]string{"plan", "--min-effect", "-1", "a", "b"}, "min_effect:"},
		{[]string{"plan", "--errors", "bad", "a", "b"}, "errors:"},
		{[]string{"plan", "--scorers", "q,", "a", "b"}, "scorers:"},
		{[]string{"plan", "--slices", ",x", "a", "b"}, "slices:"},
		{[]string{"plan", "a,", "b"}, "BASE:"},
		{[]string{"plan", "a", ",b"}, "HEAD:"},
		{[]string{"plan", "a", "b", "--json"}, "flags must go before arguments"},
		{[]string{"plan", "absent", "absent"}, "absent"},
		{[]string{"plan", "--explain"}, "flag provided"},
		{[]string{"plan", "--markdown-out", "out"}, "flag provided"},
	} {
		var out, stderr bytes.Buffer
		if code := run(tc.args, ".", &out, &stderr); code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("%v: %d %s %s", tc.args, code, out.String(), stderr.String())
		}
	}
	help := invoke(t, []string{"plan", "-h"}, 0)
	if !bytes.Contains(help, []byte("-base-run")) || bytes.Contains(help, []byte("-explain")) {
		t.Fatal(string(help))
	}
	for _, asJSON := range []bool{false, true} {
		args := demoArgs(1, asJSON)
		args[0] = "plan"
		var stderr bytes.Buffer
		if code := run(args, ".", failingWriter{}, &stderr); code != 2 || !strings.Contains(stderr.String(), "write failed") {
			t.Fatal(code, stderr.String())
		}
	}
}

func TestPlanRunSelectionPolicyAndRepeatedTrials(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var data strings.Builder
	for _, run := range []string{"base", "head"} {
		for c := range 3 {
			for trial := range 3 {
				x := .3 + float64(c+trial)/20
				if run == "head" {
					x += float64(c*trial) / 30
				}
				fmt.Fprintf(&data, "{\"schema\":\"unnoise/v1\",\"run_id\":%q,\"suite\":\"s\",\"scorer\":\"q\",\"case_id\":%q,\"trial\":%d,\"score\":%g,\"tags\":[\"category:a\"]}\n", run, fmt.Sprint(c), trial, x)
			}
		}
	}
	path := writeInput(t, dir, "pilot.jsonl", data.String())
	var out, stderr bytes.Buffer
	if code := run([]string{"plan", path, path}, ".", &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "multiple run ids") {
		t.Fatal(code, stderr.String())
	}
	p := writeInput(t, dir, "policy.yaml", "confidence: 0.9\nmin_effect: 0.1\nerrors: exclude\ngate: {scorers: [q], slices: [category]}\n")
	args := []string{"plan", "--base-run", "base", "--head-run", "head", "--policy", p, "--confidence", "0.95", "--min-effect", "0.03", "--errors", "as_zero", "--json", path, path}
	var r plan.Report
	if err := json.Unmarshal(invoke(t, args, 0), &r); err != nil {
		t.Fatal(err)
	}
	if r.BaseRunID != "base" || r.HeadRunID != "head" || r.Confidence != .95 || r.MinEffect != .03 || r.ErrorsMode != "as_zero" || len(r.FamilyMemberIDs) != 2 || r.Rows[0].RepeatedCases != 3 || len(r.Rows[0].Estimates) != 4 {
		t.Fatal(r)
	}
	// Explicit empty lists override file selections, as they do in compare.
	args = append(args[:len(args)-2], "--scorers", "", "--slices", "", path, path)
	if err := json.Unmarshal(invoke(t, args, 0), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.FamilyMemberIDs) != 1 || r.Rows[1].Family {
		t.Fatal(r)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
}

func TestFlakyKFlag(t *testing.T) {
	t.Parallel()
	path := filepath.Join(reliabilityDir(), "flaky.jsonl")
	for _, k := range []string{"0", "-1"} {
		var out, stderr bytes.Buffer
		if code := run([]string{"flaky", "--k", k, path}, ".", &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "k: must be positive") {
			t.Fatal(code, stderr.String())
		}
	}
	out := invoke(t, []string{"flaky", "--k", "5", "--json", path}, 0)
	if !bytes.Contains(out, []byte(`"k_cases": 0`)) || !bytes.Contains(out, []byte(`"pass_at_k": null`)) {
		t.Fatal(string(out))
	}
}
