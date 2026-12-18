package stats

import "math"

// Verdict names follow the PRD so callers can use them directly in reports.
const (
	Regressed          = "regressed"
	Improved           = "improved"
	NoMeaningfulChange = "no_meaningful_change"
	Inconclusive       = "inconclusive"
)

// Verdict preserves small directional changes for the policy to act on.
type Verdict struct {
	Kind           string
	BelowMinEffect bool
}

// Classify gives directional evidence priority over equivalence. BelowMinEffect
// marks a regression whose entire interval is strictly above -minEffect.
// Invalid bounds or a negative/nonfinite minEffect panic.
func Classify(iv Interval, minEffect float64) Verdict {
	if !(iv.Lo <= iv.Hi) || !(minEffect >= 0) || math.IsInf(minEffect, 0) {
		panic("stats: invalid interval or minimum effect")
	}
	switch {
	case iv.Hi < 0:
		return Verdict{Kind: Regressed, BelowMinEffect: iv.Lo > -minEffect}
	case iv.Lo > 0:
		return Verdict{Kind: Improved}
	case -minEffect < iv.Lo && iv.Hi < minEffect:
		return Verdict{Kind: NoMeaningfulChange}
	default:
		return Verdict{Kind: Inconclusive}
	}
}
