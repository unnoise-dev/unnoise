package goeval

import (
	"encoding/json"
	"os"
	"testing"

	"unnoise.dev/emit"
)

func TestTickets(t *testing.T) {
	t.Parallel()
	if os.Getenv("UNNOISE_OUT") == "" {
		return
	}
	data, err := os.ReadFile("../tickets/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ ID, Category, Text string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, ticket := range cases {
		t.Run(ticket.ID, func(t *testing.T) {
			t.Parallel()
			score := 0.0
			if route(ticket.Text, os.Getenv("VARIANT")) == ticket.Category {
				score = 1
			}
			emit.Record(t, emit.Result{Scorer: "correctness", Score: score, CostUSD: new(cost(ticket.Text)), Tags: []string{"category:" + ticket.Category}})
		})
	}
}
