package goeval

import (
	"encoding/json"
	"os"
	"testing"

	"unnoise.dev/internal/ingest"
)

func TestSharedRouter(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../tickets/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ ID, Category, Text string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 80 {
		t.Fatal(len(cases))
	}
	for _, variant := range []string{"base", "head"} {
		run, err := ingest.Read([]string{"../../testdata/intended/" + variant + ".ndjson"}, "")
		if err != nil {
			t.Fatal(err)
		}
		scores, costs := map[string]float64{}, map[string]float64{}
		for _, r := range run.Records {
			if r.Scorer == "correctness" {
				scores[r.CaseID], costs[r.CaseID] = *r.Score, *r.CostUSD
			}
		}
		counts, correct := map[string]int{}, map[string]int{}
		for _, c := range cases {
			counts[c.Category]++
			score := 0.0
			if route(c.Text, variant) == c.Category {
				score = 1
				correct[c.Category]++
			}
			id := "tickets.intent.ts::" + c.ID
			v, ok := scores[id]
			if !ok || v != score || costs[id] != cost(c.Text) {
				t.Fatalf("%s %s: Go %g/%g, Intended %g/%g", variant, id, score, cost(c.Text), v, costs[id])
			}
		}
		for _, category := range []string{"billing", "orders", "refunds", "support"} {
			want := 18
			if variant == "head" && category == "refunds" {
				want = 2
			}
			if counts[category] != 20 || correct[category] != want {
				t.Fatalf("%s %s: %d cases, %d correct, want %d", variant, category, counts[category], correct[category], want)
			}
		}
	}
}
