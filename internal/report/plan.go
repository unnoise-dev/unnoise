package report

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/plan"
)

// PlanJSONSchema publishes the pilot-planning output contract.
//
//go:embed plan.schema.json
var PlanJSONSchema []byte

type planDocument struct {
	Schema string `json:"schema"`
	plan.Report
}

// PlanJSON rounds a copy, preserving unrounded sample-size calculations.
func PlanJSON(w io.Writer, r plan.Report) error {
	r.MinEffect = roundFloat(r.MinEffect)
	r.Confidence = roundFloat(r.Confidence)
	r.Rows = slices.Clone(r.Rows)
	for i := range r.Rows {
		row := &r.Rows[i]
		row.Confidence = roundFloat(row.Confidence)
		row.DetectableEffect = roundPtr(row.DetectableEffect)
		row.Sigma2B = roundPtr(row.Sigma2B)
		row.Sigma2W = roundPtr(row.Sigma2W)
		row.Estimates = slices.Clone(row.Estimates)
		for j := range row.Estimates {
			row.Estimates[j].CasesNeeded = roundPtr(row.Estimates[j].CasesNeeded)
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(planDocument{Schema: "unnoise/plan-v1", Report: r})
}

// PlanText puts trial budgets side by side for each analysis row.
func PlanText(w io.Writer, r plan.Report) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "plan: base=%s head=%s errors=%s min_effect=%g confidence=%g\n", label(r.BaseRunID), label(r.HeadRunID), r.ErrorsMode, roundFloat(r.MinEffect), roundFloat(r.Confidence))
	fmt.Fprintf(&b, "family: size=%d members=[%s]\n", len(r.FamilyMemberIDs), strings.Join(r.FamilyMemberIDs, ", "))
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "id\tn\ttrials/case\trepeated_cases\tconfidence\tscope\tdetects\tcases@T=1\tcases@T=2\tcases@T=3\tcases@T=5")
	for _, row := range r.Rows {
		counts := map[int]string{}
		for _, t := range []int{1, 2, 3, 5} {
			counts[t] = "-"
		}
		for _, e := range row.Estimates {
			if e.CasesNeeded == nil {
				counts[e.Trials] = "unknown"
			} else {
				counts[e.Trials] = fmt.Sprintf("%.0f", *e.CasesNeeded)
			}
		}
		scope := "exploratory"
		if row.Family {
			scope = "family"
		}
		detects := "-"
		if d := row.DetectableEffect; d != nil && *d >= 1 {
			detects = "none" // scores lie in [0, 1], so no change is this large
		} else if d != nil {
			detects = fmt.Sprintf("%.2g", *d)
		}
		// Mean trials per case, base/head; JSON keeps the totals.
		perCase := func(total int) string {
			if row.N == 0 {
				return "0"
			}
			return fmt.Sprintf("%.3g", float64(total)/float64(row.N))
		}
		fmt.Fprintf(tw, "%s\t%d\t%s/%s\t%d\t%g\t%s\t%s\t%s\t%s\t%s\t%s\n", row.ID, row.N, perCase(row.BaseTrials), perCase(row.HeadTrials), row.RepeatedCases, roundFloat(row.Confidence), scope, detects, counts[1], counts[2], counts[3], counts[5])
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, row := range r.Rows {
		if row.Note != "" {
			fmt.Fprintf(&b, "%s: %s\n", row.ID, row.Note)
		}
	}
	for _, c := range r.Unpaired.BaseOnly {
		fmt.Fprintf(&b, "unpaired: missing from head suite=%s scorer=%s case=%s\n", label(c.Suite), label(c.Scorer), label(c.ID))
	}
	for _, c := range r.Unpaired.HeadOnly {
		fmt.Fprintf(&b, "unpaired: only in head suite=%s scorer=%s case=%s\n", label(c.Suite), label(c.Scorer), label(c.ID))
	}
	for _, side := range []struct {
		name   string
		counts []pair.ErrorCount
	}{{"base", r.Errors.Base}, {"head", r.Errors.Head}} {
		for _, c := range side.counts {
			if c.Count > 0 {
				fmt.Fprintf(&b, "errors: %s scorer=%s count=%d\n", side.name, label(c.Scorer), c.Count)
			}
		}
	}
	_, err := w.Write(b.Bytes())
	return err
}
