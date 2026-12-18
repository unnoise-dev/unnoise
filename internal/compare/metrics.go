package compare

import (
	"cmp"
	"slices"

	"unnoise.dev/schema"
)

// ResourceMeans omit unavailable metrics, preserving explicitly measured zeros.
type ResourceMeans struct {
	CostUSD   *float64 `json:"cost_usd,omitempty"`
	LatencyMS *float64 `json:"latency_ms,omitempty"`
	Tokens    *float64 `json:"tokens,omitempty"`
}

// Means keeps per-run resource summaries separate from the paired quality sample.
type Means struct {
	Base ResourceMeans `json:"base"`
	Head ResourceMeans `json:"head"`
}

func resourceMeans(rs []schema.Record) ResourceMeans {
	return ResourceMeans{
		CostUSD:   metricMean(rs, func(r schema.Record) *float64 { return r.CostUSD }),
		LatencyMS: metricMean(rs, func(r schema.Record) *float64 { return r.LatencyMS }),
		Tokens:    metricMean(rs, func(r schema.Record) *float64 { return r.Tokens }),
	}
}

func metricMean(rs []schema.Record, metric func(schema.Record) *float64) *float64 {
	type key struct{ suite, caseID, output string }
	outputs := make(map[key][]float64)
	for _, r := range rs {
		if x := metric(r); x != nil {
			k := key{r.Suite, r.CaseID, r.OutputID}
			outputs[k] = append(outputs[k], *x)
		}
	}
	if len(outputs) == 0 {
		return nil
	}
	keys := make([]key, 0, len(outputs))
	for k := range outputs {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b key) int {
		if c := cmp.Compare(a.suite, b.suite); c != 0 {
			return c
		}
		if c := cmp.Compare(a.caseID, b.caseID); c != 0 {
			return c
		}
		return cmp.Compare(a.output, b.output)
	})
	// Resource metadata may repeat for each scorer or judgment. Average it per
	// output, then per case, so neither repetition nor trial count weights a case.
	caseMeans := []float64{}
	var perCase []float64
	for i, k := range keys {
		perCase = append(perCase, average(outputs[k]))
		if i == len(keys)-1 || k.suite != keys[i+1].suite || k.caseID != keys[i+1].caseID {
			caseMeans = append(caseMeans, average(perCase))
			perCase = nil
		}
	}
	return finite(average(caseMeans))
}

func average(xs []float64) float64 {
	slices.Sort(xs)
	// Divide before summing to avoid overflow for finite resource measurements.
	sum := 0.0
	for _, x := range xs {
		sum += x / float64(len(xs))
	}
	return sum
}
