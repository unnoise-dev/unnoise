package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"

	"unnoise.dev/schema"
)

// seeds are the PCG seeds chosen so that each scenario's output matches the
// numbers quoted in prd.md section 10. The model below is the honest part:
// every case has its own difficulty, base and head draw independent noise
// around it, and head adds a fixed shift. Only the seed was searched.
var seeds = [3]uint64{0, 12, 1}

func generate(scenario int) ([]byte, []byte, error) {
	rng := rand.New(rand.NewPCG(seeds[scenario], uint64(scenario)))
	var base, head bytes.Buffer
	emit := func(side string, out *bytes.Buffer, i int, score float64, tags []string) error {
		score = math.Round(math.Min(1, math.Max(0, score))*100) / 100
		r := schema.Record{
			Schema: "unnoise/v1", RunID: fmt.Sprintf("scenario%d-%s", scenario, side),
			Suite: "demo", CaseID: fmt.Sprintf("case-%03d", i+1), Scorer: "correctness",
			Score: &score, Tags: tags,
		}
		return json.NewEncoder(out).Encode(r)
	}
	n, sigma := 60, 0.11
	if scenario == 2 {
		n, sigma = 200, 0.06
	}
	for i := range n {
		difficulty, shift := 0.82+0.08*rng.NormFloat64(), -0.03
		var tags []string
		if scenario == 2 {
			// 12 refunds cases collapse; the other categories do not change.
			category := []string{"billing", "orders", "support"}[i%3]
			difficulty, shift = 0.836+0.06*rng.NormFloat64(), 0
			if i < 12 {
				category = "refunds"
				difficulty, shift = 0.90+0.03*rng.NormFloat64(), -0.30
			}
			tags = []string{"category:" + category}
		}
		b := difficulty + sigma*rng.NormFloat64()
		h := difficulty + shift + sigma*rng.NormFloat64()
		if err := emit("base", &base, i, b, tags); err != nil {
			return nil, nil, err
		}
		if err := emit("head", &head, i, h, tags); err != nil {
			return nil, nil, err
		}
	}
	return base.Bytes(), head.Bytes(), nil
}
