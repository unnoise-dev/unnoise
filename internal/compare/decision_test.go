package compare

import (
	"testing"

	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
	"unnoise.dev/stats"
)

func TestExitDecisionRules(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		set          func(*Report)
		code         int
		kind, action string
	}{
		{name: "clean", set: func(r *Report) { r.Rows = []Row{{Family: true, Verdict: stats.NoMeaningfulChange}} }},
		{name: "improvement", set: func(r *Report) { r.Rows = []Row{{Family: true, Verdict: stats.Improved}} }},
		{name: "regression", set: func(r *Report) { r.Rows = []Row{{Family: true, Verdict: stats.Regressed}} }, code: 1, kind: "regression", action: "fail"},
		{name: "small regression", set: func(r *Report) { r.Rows = []Row{{Family: true, Verdict: stats.Regressed, BelowMinEffect: true}} }, kind: "small_regression", action: "warn"},
		{name: "inconclusive", set: func(r *Report) { r.Rows = []Row{{Family: true, Verdict: stats.Inconclusive}} }, kind: "inconclusive", action: "warn"},
		{name: "exploratory regression", set: func(r *Report) { r.Rows = []Row{{Verdict: stats.Regressed}} }},
		{name: "exploratory inconclusive", set: func(r *Report) { r.Rows = []Row{{Verdict: stats.Inconclusive}} }},
		{name: "missing head case", set: func(r *Report) { r.Unpaired.BaseOnly = []pair.CaseRef{{Suite: "s", Scorer: "q", ID: "a"}} }, code: 1, kind: "missing_cases", action: "fail"},
		{name: "new head case", set: func(r *Report) { r.Unpaired.HeadOnly = []pair.CaseRef{{Suite: "s", Scorer: "q", ID: "a"}} }},
		{name: "regression warn", set: func(r *Report) {
			r.Rows = []Row{{Family: true, Verdict: stats.Regressed}}
			r.Policy.Gate.OnRegression = "warn"
		}, kind: "regression", action: "warn"},
		{name: "small regression fail", set: func(r *Report) {
			r.Rows = []Row{{Family: true, Verdict: stats.Regressed, BelowMinEffect: true}}
			r.Policy.Gate.OnSmallRegression = "fail"
		}, code: 1, kind: "small_regression", action: "fail"},
		{name: "small regression ignore", set: func(r *Report) {
			r.Rows = []Row{{Family: true, Verdict: stats.Regressed, BelowMinEffect: true}}
			r.Policy.Gate.OnSmallRegression = "ignore"
		}},
		{name: "inconclusive fail", set: func(r *Report) {
			r.Rows = []Row{{Family: true, Verdict: stats.Inconclusive}}
			r.Policy.Gate.OnInconclusive = "fail"
		}, code: 1, kind: "inconclusive", action: "fail"},
		{name: "inconclusive ignore", set: func(r *Report) {
			r.Rows = []Row{{Family: true, Verdict: stats.Inconclusive}}
			r.Policy.Gate.OnInconclusive = "ignore"
		}},
		{name: "missing warn", set: func(r *Report) {
			r.Unpaired.BaseOnly = []pair.CaseRef{{ID: "a"}}
			r.Policy.Gate.OnMissingCases = "warn"
		}, kind: "missing_cases", action: "warn"},
		{name: "missing ignore", set: func(r *Report) {
			r.Unpaired.BaseOnly = []pair.CaseRef{{ID: "a"}}
			r.Policy.Gate.OnMissingCases = "ignore"
		}},
		{name: "cost increase", set: func(r *Report) {
			r.Policy.Gate.MaxCostIncrease = new(.2)
			r.Means = Means{Base: ResourceMeans{CostUSD: new(10.0)}, Head: ResourceMeans{CostUSD: new(12.01)}}
		}, code: 1, kind: "cost_increase", action: "fail"},
		{name: "cost at limit", set: func(r *Report) {
			r.Policy.Gate.MaxCostIncrease = new(.2)
			r.Means = Means{Base: ResourceMeans{CostUSD: new(10.0)}, Head: ResourceMeans{CostUSD: new(12.0)}}
		}},
		{name: "cost at limit after rounding", set: func(r *Report) {
			r.Policy.Gate.MaxCostIncrease = new(.2)
			r.Means = Means{Base: ResourceMeans{CostUSD: new(0.009)}, Head: ResourceMeans{CostUSD: new(0.0108)}}
		}},
		{name: "cost zero base", set: func(r *Report) {
			r.Policy.Gate.MaxCostIncrease = new(.2)
			r.Means = Means{Base: ResourceMeans{CostUSD: new(0.0)}, Head: ResourceMeans{CostUSD: new(.01)}}
		}, code: 1, kind: "cost_increase", action: "fail"},
		{name: "cost zero both", set: func(r *Report) {
			r.Policy.Gate.MaxCostIncrease = new(.2)
			r.Means = Means{Base: ResourceMeans{CostUSD: new(0.0)}, Head: ResourceMeans{CostUSD: new(0.0)}}
		}},
		{name: "cost missing base", set: func(r *Report) {
			r.Policy.Gate.MaxCostIncrease = new(.2)
			r.Means.Head.CostUSD = new(1.0)
		}},
		{name: "cost rule absent", set: func(r *Report) {
			r.Means = Means{Base: ResourceMeans{CostUSD: new(10.0)}, Head: ResourceMeans{CostUSD: new(100.0)}}
		}},
		{name: "excluded error increase", set: func(r *Report) {
			r.Policy.Errors = "exclude"
			r.Errors = pair.ErrorCounts{Base: []pair.ErrorCount{{Scorer: "q", Count: 1}}, Head: []pair.ErrorCount{{Scorer: "q", Count: 2}}}
		}, kind: "errors_increased", action: "warn"},
		{name: "as zero errors use score verdict", set: func(r *Report) {
			r.Errors.Head = []pair.ErrorCount{{Scorer: "q", Count: 2}}
		}},
		{name: "excluded errors decrease", set: func(r *Report) {
			r.Policy.Errors = "exclude"
			r.Errors = pair.ErrorCounts{Base: []pair.ErrorCount{{Scorer: "q", Count: 2}}, Head: []pair.ErrorCount{{Scorer: "q", Count: 1}}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := Report{Policy: policy.Default()}
			tc.set(&r)
			d := decide(r)
			if d.Code != tc.code {
				t.Fatalf("exit = %+v, want code %d", d, tc.code)
			}
			if tc.kind == "" {
				if len(d.Reasons) != 0 {
					t.Fatalf("unexpected findings: %+v", d.Reasons)
				}
			} else if len(d.Reasons) != 1 || d.Reasons[0].Kind != tc.kind || d.Reasons[0].Action != tc.action {
				t.Fatalf("exit = %+v, want %s / %s", d, tc.kind, tc.action)
			}
		})
	}
}

func TestWarningCannotClearFailure(t *testing.T) {
	t.Parallel()
	r := Report{Policy: policy.Default(), Rows: []Row{
		{ID: "s/q/overall", Family: true, Verdict: stats.Regressed},
		{ID: "s/r/overall", Family: true, Verdict: stats.Inconclusive},
	}}
	d := decide(r)
	if d.Code != 1 || len(d.Reasons) != 2 || d.Reasons[0].RowID != "s/q/overall" || d.Reasons[1].RowID != "s/r/overall" {
		t.Fatalf("findings lost or failure cleared: %+v", d)
	}
}
