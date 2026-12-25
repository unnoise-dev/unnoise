package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/plan"
)

func TestPlanningReviewRegressions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		base, head [][]float64
		labels     [][]int
		repeated   int
		within     float64
	}{
		{"single trial", [][]float64{{.5}, {.5}}, [][]float64{{.5}, {.5}}, [][]int{{0}, {0}}, 0, 0},
		{"one side repeated", [][]float64{{.5, .5}, {.5}}, [][]float64{{.5}, {.5}}, [][]int{{0}, {0}}, 0, 0},
		{"head repeated", [][]float64{{.5}, {.5}}, [][]float64{{.5, .5}, {.5}}, [][]int{{0, 1}, {0}}, 0, 0},
		{"different labels", [][]float64{{.4, .6}, {.4, .6}}, [][]float64{{.4, .6}, {.4, .6}}, [][]int{{1, 2}, {1, 2}}, 0, 0},
		{"partially matching labels", [][]float64{{.2, .4}, {0, 1}}, [][]float64{{.3, .7}, {0, 1}}, [][]int{{0, 1}, {1, 2}}, 1, .02},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			paths := make([]string, 2)
			for side, cases := range [][][]float64{tc.base, tc.head} {
				var data strings.Builder
				for c, scores := range cases {
					for trial, score := range scores {
						label := trial
						if side == 1 {
							label = tc.labels[c][trial]
						}
						fmt.Fprintf(&data, "{\"schema\":\"unnoise/v1\",\"run_id\":\"r\",\"suite\":\"s\",\"scorer\":\"q\",\"case_id\":\"%d\",\"trial\":%d,\"score\":%g}\n", c, label, score)
					}
				}
				paths[side] = writeInput(t, dir, fmt.Sprintf("%d.jsonl", side), data.String())
			}
			var pr plan.Report
			if err := json.Unmarshal(invoke(t, append([]string{"plan", "--json"}, paths...), 0), &pr); err != nil {
				t.Fatal(err)
			}
			row := pr.Rows[0]
			if row.RepeatedCases != tc.repeated {
				t.Fatalf("repeated cases = %d, want %d", row.RepeatedCases, tc.repeated)
			}
			if tc.repeated > 0 {
				if row.Sigma2W == nil || math.Abs(*row.Sigma2W-tc.within) > 1e-6 || row.Sigma2B == nil || math.Abs(*row.Sigma2B-.015) > 1e-6 {
					t.Fatalf("mismatched labels biased variance: %+v", row)
				}
				return
			}
			if len(row.Estimates) != 1 || row.Estimates[0].CasesNeeded == nil || *row.Estimates[0].CasesNeeded != 6 || row.Sigma2W != nil {
				t.Fatalf("expected pilot-only estimate of 6 cases: %+v", row)
			}
			if tc.name != "single trial" && row.Note != "trials differ between base and head or are not repeated on both sides; the estimate is for the pilot's own trial counts" {
				t.Fatalf("misleading note: %q", row.Note)
			}
			var cr compare.Report
			if err := json.Unmarshal(invoke(t, append([]string{"compare", "--json"}, paths...), 0), &cr); err != nil {
				t.Fatal(err)
			}
			if cr.Rows[0].CasesNeeded == nil || *cr.Rows[0].CasesNeeded != 6 {
				t.Fatalf("compare lacks finite-interval floor: %+v", cr.Rows[0])
			}
		})
	}
}

func TestReliabilityCommaInputs(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"flaky", "judge-check"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			lines := bytes.SplitAfter(reliabilityData(t, command), []byte("\n"))
			a := writeInput(t, dir, "a.jsonl", string(bytes.Join(lines[:len(lines)/2], nil)))
			b := writeInput(t, dir, "b.jsonl", string(bytes.Join(lines[len(lines)/2:], nil)))
			want := invoke(t, []string{command, "--json", a, b}, 0)
			got := invoke(t, []string{command, "--json", " " + a + ", " + b + " "}, 0)
			if !bytes.Equal(got, want) {
				t.Fatal("comma-separated files changed output")
			}
			for _, input := range []string{"", a + ",", "," + b} {
				var out, stderr bytes.Buffer
				if code := run([]string{command, input}, ".", &out, &stderr); code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), "empty entry") {
					t.Fatalf("invalid RUN %q: %d %s", input, code, stderr.String())
				}
			}
		})
	}
}
