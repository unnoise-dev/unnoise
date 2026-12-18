package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"unnoise.dev/internal/compare"
	"unnoise.dev/schema"
)

func TestIntendedGoldenGate(t *testing.T) {
	t.Parallel()
	base := filepath.Join("..", "..", "testdata", "intended", "base.ndjson")
	head := filepath.Join("..", "..", "testdata", "intended", "head.ndjson")
	policy := filepath.Join("..", "..", "examples", "tickets", "policy.yaml")
	for _, tc := range []struct {
		head string
		code int
	}{{head, 1}, {base, 0}} {
		var r compare.Report
		if err := json.Unmarshal(invoke(t, []string{"gate", "--policy", policy, "--json", base, tc.head}, tc.code), &r); err != nil {
			t.Fatal(err)
		}
		if r.FamilySize != 5 || len(r.Unpaired.BaseOnly) != 0 || len(r.Unpaired.HeadOnly) != 0 {
			t.Fatalf("%+v", r)
		}
		found := false
		for _, row := range r.Rows {
			if row.Scorer != "correctness" || row.Slice == nil || row.Slice.Value != "refunds" {
				continue
			}
			found = true
			if row.N != 20 || !row.Family {
				t.Fatalf("%+v", row)
			}
			if tc.code == 1 && (row.Verdict != "regressed" || row.Delta != -.8 || row.Interval.Hi == nil || *row.Interval.Hi >= 0) {
				t.Fatalf("%+v", row)
			}
			if tc.code == 0 && row.Delta != 0 {
				t.Fatalf("%+v", row)
			}
		}
		if !found {
			t.Fatal("no refunds row")
		}
	}
	for _, path := range []string{base, head} {
		rs, err := schema.Decode(bytes.NewReader(invoke(t, []string{"ingest", path}, 0)))
		if err != nil || len(rs) != 160 {
			t.Fatalf("%d %v", len(rs), err)
		}
		for _, r := range rs {
			if r.CostUSD == nil || *r.CostUSD <= 0 || r.LatencyMS == nil || len(r.Tags) != 1 || (r.Scorer == "pass" && !*r.Pass) {
				t.Fatalf("%+v", r)
			}
		}
	}
}

func TestM3InputErrors(t *testing.T) {
	t.Parallel()
	bad := writeInput(t, t.TempDir(), "intended.ndjson", `{"v":1,"type":"run:start","runId":"r"}`+"\n"+`{"v":1,"type":"intent:end","id":"bad-intent","status":"passed","final":true,"metrics":{"score.correctness":2}}`+"\n"+`{"v":1,"type":"run:end","status":"passed"}`)
	for _, args := range [][]string{{"ingest", t.TempDir()}, {"ingest", bad}, {"compare", bad, bad}} {
		var out, err bytes.Buffer
		if code := run(args, ".", &out, &err); code != 2 || out.Len() != 0 {
			t.Fatalf("%d %s %s", code, &out, &err)
		}
		if args[1] == bad && (!strings.Contains(err.String(), bad) || !strings.Contains(err.String(), "bad-intent")) {
			t.Fatal(err.String())
		}
	}
}
