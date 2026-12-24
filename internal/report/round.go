package report

import (
	"slices"
	"strconv"

	"unnoise.dev/internal/compare"
)

// roundFloat uses decimal significant digits without overflowing a scale factor
// for very large or subnormal numbers. Both renderers share this boundary.
func roundFloat(x float64) float64 {
	y, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'g', 6, 64), 64)
	if y == 0 {
		return 0 // A zero delta should not suggest a direction.
	}
	return y
}

func roundPtr(x *float64) *float64 {
	if x == nil {
		return nil
	}
	return new(roundFloat(*x))
}

func rounded(r compare.Report) compare.Report {
	// Copy every changed slice and pointer so rendering cannot change analysis.
	r.Policy.Confidence = roundFloat(r.Policy.Confidence)
	r.Policy.MinEffect = roundFloat(r.Policy.MinEffect)
	r.Policy.PassThreshold = roundFloat(r.Policy.PassThreshold)
	r.Policy.Gate.MaxCostIncrease = roundPtr(r.Policy.Gate.MaxCostIncrease)
	r.BaseAgeSeconds = roundPtr(r.BaseAgeSeconds)
	r.Rows = slices.Clone(r.Rows)
	for i := range r.Rows {
		row := &r.Rows[i]
		row.Confidence = roundFloat(row.Confidence)
		row.Delta = roundFloat(row.Delta)
		row.Interval.Lo, row.Interval.Hi = roundPtr(row.Interval.Lo), roundPtr(row.Interval.Hi)
		row.CohenDz = roundPtr(row.CohenDz)
		row.CasesNeeded = roundPtr(row.CasesNeeded)
		row.DetectableEffect = roundPtr(row.DetectableEffect)
		row.McNemarP = roundPtr(row.McNemarP)
	}
	for _, means := range []*compare.ResourceMeans{&r.Means.Base, &r.Means.Head} {
		means.CostUSD = roundPtr(means.CostUSD)
		means.LatencyMS = roundPtr(means.LatencyMS)
		means.Tokens = roundPtr(means.Tokens)
	}
	return r
}
