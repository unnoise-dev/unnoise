// Package policy defines the comparison defaults shared by compare and gate.
package policy

import (
	"fmt"
	"math"
)

// Policy keeps analysis and gating choices together for reproducible reports.
type Policy struct {
	Confidence    float64  `json:"confidence" yaml:"confidence"`
	MinEffect     float64  `json:"min_effect" yaml:"min_effect"`
	PassThreshold float64  `json:"pass_threshold" yaml:"pass_threshold"`
	Errors        string   `json:"errors" yaml:"errors"`
	Seed          uint64   `json:"seed" yaml:"seed"`
	Gate          Gate     `json:"gate" yaml:"gate"`
	ReportSlices  []string `json:"report_slices" yaml:"report_slices"`
}

// Gate declares the family and the actions attached to its findings.
type Gate struct {
	Scorers           []string `json:"scorers" yaml:"scorers"`
	Slices            []string `json:"slices" yaml:"slices"`
	OnRegression      string   `json:"on_regression" yaml:"on_regression"`
	OnSmallRegression string   `json:"on_small_regression" yaml:"on_small_regression"`
	OnInconclusive    string   `json:"on_inconclusive" yaml:"on_inconclusive"`
	OnMissingCases    string   `json:"on_missing_cases" yaml:"on_missing_cases"`
	MaxBaseAge        string   `json:"max_base_age" yaml:"max_base_age"`
	MaxCostIncrease   *float64 `json:"max_cost_increase,omitempty" yaml:"max_cost_increase"`
}

// Default supplies the provisional M1 effect threshold and PRD gate defaults.
func Default() Policy {
	return Policy{
		Confidence: 0.95, MinEffect: 0.03, PassThreshold: 0.5, Errors: "as_zero",
		// Empty, not nil, so JSON output always shows lists as [] rather than null.
		ReportSlices: []string{},
		Gate: Gate{
			Scorers: []string{}, Slices: []string{}, MaxBaseAge: "7d",
			OnRegression: "fail", OnSmallRegression: "warn",
			OnInconclusive: "warn", OnMissingCases: "fail",
		},
	}
}

// Validate rejects choices that would make statistics or gate actions undefined.
func (p Policy) Validate() error {
	if !(p.Confidence > 0 && p.Confidence < 1) {
		return fmt.Errorf("confidence: must be between 0 and 1 (exclusive)")
	}
	if !(p.MinEffect >= 0) || math.IsInf(p.MinEffect, 0) {
		return fmt.Errorf("min_effect: must be finite and nonnegative")
	}
	if !(p.PassThreshold >= 0 && p.PassThreshold <= 1) {
		return fmt.Errorf("pass_threshold: must be finite and in [0, 1]")
	}
	if p.Errors != "as_zero" && p.Errors != "exclude" {
		return fmt.Errorf("errors: must be as_zero or exclude")
	}
	for _, rule := range []struct {
		name, action string
		ignore       bool
	}{
		{"on_regression", p.Gate.OnRegression, false},
		{"on_small_regression", p.Gate.OnSmallRegression, true},
		{"on_inconclusive", p.Gate.OnInconclusive, true},
		{"on_missing_cases", p.Gate.OnMissingCases, true},
	} {
		if rule.action != "fail" && rule.action != "warn" && !(rule.ignore && rule.action == "ignore") {
			return fmt.Errorf("gate.%s: invalid action %q", rule.name, rule.action)
		}
	}
	if m := p.Gate.MaxCostIncrease; m != nil && (!(*m >= 0) || math.IsInf(*m, 0)) {
		return fmt.Errorf("gate.max_cost_increase: must be finite and nonnegative")
	}
	if _, err := ParseDuration(p.Gate.MaxBaseAge); err != nil {
		return fmt.Errorf("gate.max_base_age: %w", err)
	}
	return nil
}
