package policy

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	t.Parallel()
	p := Default()
	want := Policy{Confidence: .95, MinEffect: .03, PassThreshold: .5, Errors: "as_zero", ReportSlices: []string{},
		Gate: Gate{Scorers: []string{}, Slices: []string{}, MaxBaseAge: "7d", OnRegression: "fail", OnSmallRegression: "warn", OnInconclusive: "warn", OnMissingCases: "fail"}}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("defaults = %+v, want %+v", p, want)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, field string
		set         func(*Policy)
	}{
		{"zero confidence", "confidence", func(p *Policy) { p.Confidence = 0 }},
		{"unit confidence", "confidence", func(p *Policy) { p.Confidence = 1 }},
		{"negative confidence", "confidence", func(p *Policy) { p.Confidence = -.1 }},
		{"nan confidence", "confidence", func(p *Policy) { p.Confidence = math.NaN() }},
		{"infinite confidence", "confidence", func(p *Policy) { p.Confidence = math.Inf(1) }},
		{"negative effect", "min_effect", func(p *Policy) { p.MinEffect = -.1 }},
		{"nan effect", "min_effect", func(p *Policy) { p.MinEffect = math.NaN() }},
		{"infinite effect", "min_effect", func(p *Policy) { p.MinEffect = math.Inf(1) }},
		{"invalid errors", "errors", func(p *Policy) { p.Errors = "drop" }},
		{"negative threshold", "pass_threshold", func(p *Policy) { p.PassThreshold = -.1 }},
		{"large threshold", "pass_threshold", func(p *Policy) { p.PassThreshold = 1.1 }},
		{"nan threshold", "pass_threshold", func(p *Policy) { p.PassThreshold = math.NaN() }},
		{"invalid regression", "gate.on_regression", func(p *Policy) { p.Gate.OnRegression = "ignore" }},
		{"invalid small regression", "gate.on_small_regression", func(p *Policy) { p.Gate.OnSmallRegression = "" }},
		{"invalid inconclusive", "gate.on_inconclusive", func(p *Policy) { p.Gate.OnInconclusive = "stop" }},
		{"invalid missing", "gate.on_missing_cases", func(p *Policy) { p.Gate.OnMissingCases = "stop" }},
		{"negative cost", "gate.max_cost_increase", func(p *Policy) { p.Gate.MaxCostIncrease = new(-.1) }},
		{"nan cost", "gate.max_cost_increase", func(p *Policy) { p.Gate.MaxCostIncrease = new(math.NaN()) }},
		{"infinite cost", "gate.max_cost_increase", func(p *Policy) { p.Gate.MaxCostIncrease = new(math.Inf(1)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := Default()
			tc.set(&p)
			if err := p.Validate(); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("got %v, want error naming %s", err, tc.field)
			}
		})
	}
	p := Default()
	p.MinEffect, p.PassThreshold, p.Errors = 0, 1, "exclude"
	p.Gate.OnRegression = "warn"
	p.Gate.OnSmallRegression, p.Gate.OnInconclusive, p.Gate.OnMissingCases = "ignore", "ignore", "ignore"
	p.Gate.MaxCostIncrease = new(0.0)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}
