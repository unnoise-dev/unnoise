// Package report renders comparisons without changing their statistical decisions.
package report

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/pair"
)

// JSONSchema publishes the versioned comparison output contract.
//
//go:embed compare.schema.json
var JSONSchema []byte

type document struct {
	Schema string `json:"schema"`
	compare.Report
}

// JSON preserves the report fields and adds an independent output version.
func JSON(w io.Writer, r compare.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(document{Schema: "unnoise/compare-v1", Report: rounded(r)})
}

// Text keeps the evidence and the policy result together for terminal readers.
func Text(w io.Writer, r compare.Report, explain bool) error {
	r = rounded(r)
	var b bytes.Buffer
	fmt.Fprintf(&b, "compare: base=%s head=%s seed=%d confidence=%g min_effect=%g\n", label(r.BaseRunID), label(r.HeadRunID), r.Seed, r.Policy.Confidence, r.Policy.MinEffect)
	for _, line := range metadataLines(r) {
		fmt.Fprintln(&b, line)
	}
	confidence := r.Policy.Confidence
	for _, row := range r.Rows {
		if row.Family {
			confidence = row.Confidence
			break
		}
	}
	fmt.Fprintf(&b, "gating family: size=%d members=[%s] adjusted confidence=%g\n", r.FamilySize, strings.Join(r.FamilyMemberIDs, ", "), confidence)
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "id\tn\tmethod\tdelta\tinterval\td_z\tverdict\tscope\tnotes")
	for _, row := range r.Rows {
		lo, hi := "-inf", "+inf"
		if row.Interval.Lo != nil {
			lo = signed(*row.Interval.Lo)
		}
		if row.Interval.Hi != nil {
			hi = signed(*row.Interval.Hi)
		}
		scope := "exploratory"
		if row.Family {
			scope = "family"
		}
		var notes []string
		if row.BelowMinEffect {
			notes = append(notes, "below min effect")
		}
		if row.TooFewForInterval {
			notes = append(notes, "too few for interval")
		}
		if row.CasesNeeded != nil {
			if *row.CasesNeeded > float64(row.N) {
				notes = append(notes, fmt.Sprintf("need about %g cases total; add cases and analyze together", *row.CasesNeeded))
			} else {
				// The planned size assumes a true change of 0 or min_effect; still
				// inconclusive past it, the change most likely lies in between.
				notes = append(notes, fmt.Sprintf("already past the planned %g cases; the change is likely between 0 and min_effect", *row.CasesNeeded))
			}
		}
		dz := "unbounded"
		if row.CohenDz != nil {
			dz = fixed(*row.CohenDz, 2)
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t[%s, %s]\t%s\t%s\t%s", row.ID, row.N, row.Method, signed(row.Delta), lo, hi, dz, row.Verdict, scope)
		if len(notes) > 0 {
			fmt.Fprintf(tw, "\t%s", strings.Join(notes, "; "))
		}
		fmt.Fprintln(tw)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if explain {
		writeExplanations(&b, r)
	}
	if len(r.Unpaired.BaseOnly)+len(r.Unpaired.HeadOnly) > 0 {
		fmt.Fprintln(&b, "\nunpaired cases:")
		for _, ref := range r.Unpaired.BaseOnly {
			fmt.Fprintf(&b, "  missing from head: suite=%s scorer=%s case=%s\n", label(ref.Suite), label(ref.Scorer), label(ref.ID))
		}
		for _, ref := range r.Unpaired.HeadOnly {
			fmt.Fprintf(&b, "  only in head: suite=%s scorer=%s case=%s\n", label(ref.Suite), label(ref.Scorer), label(ref.ID))
		}
	}
	errors := false
	for _, counts := range []struct {
		name   string
		values []pair.ErrorCount
	}{{"base", r.Errors.Base}, {"head", r.Errors.Head}} {
		for _, count := range counts.values {
			if count.Count == 0 {
				continue
			}
			if !errors {
				fmt.Fprintln(&b, "\nerror counts:")
				errors = true
			}
			fmt.Fprintf(&b, "  %s %s: %d\n", counts.name, label(count.Scorer), count.Count)
		}
	}
	resources := false
	for _, side := range []struct {
		name  string
		means compare.ResourceMeans
	}{{"base", r.Means.Base}, {"head", r.Means.Head}} {
		var values []string
		for _, metric := range []struct {
			name  string
			value *float64
		}{{"cost_usd", side.means.CostUSD}, {"latency_ms", side.means.LatencyMS}, {"tokens", side.means.Tokens}} {
			if metric.value != nil {
				values = append(values, fmt.Sprintf("%s=%g", metric.name, *metric.value))
			}
		}
		if len(values) != 0 {
			if !resources {
				fmt.Fprintln(&b, "\nresource means:")
				resources = true
			}
			fmt.Fprintf(&b, "  %s: %s\n", side.name, strings.Join(values, " "))
		}
	}
	if len(r.Exit.Reasons) > 0 {
		fmt.Fprintln(&b, "\nexit reasons:")
		for _, reason := range r.Exit.Reasons {
			fmt.Fprintf(&b, "  %s: %s", reason.Action, reason.Kind)
			if reason.RowID != "" {
				fmt.Fprintf(&b, " %s", reason.RowID)
			}
			if reason.Scorer != "" {
				fmt.Fprintf(&b, " scorer=%s", label(reason.Scorer))
			}
			fmt.Fprintln(&b)
		}
	}
	result := "pass"
	if r.Exit.Code != 0 {
		result = "fail"
	}
	var regressions, warnings, otherFailures int
	for _, reason := range r.Exit.Reasons {
		if reason.Action == "warn" {
			warnings++
		} else if reason.Action == "fail" {
			if reason.Kind == "regression" || reason.Kind == "small_regression" {
				regressions++
			} else {
				otherFailures++
			}
		}
	}
	var summary []string
	for _, count := range []struct {
		n    int
		word string
	}{{regressions, "regression"}, {otherFailures, "failure"}, {warnings, "warning"}} {
		if count.n > 0 {
			word := count.word
			if count.n != 1 {
				word += "s"
			}
			summary = append(summary, fmt.Sprintf("%d %s", count.n, word))
		}
	}
	fmt.Fprintf(&b, "\nresult: %s", result)
	if len(summary) > 0 {
		fmt.Fprintf(&b, " (%s)", strings.Join(summary, ", "))
	}
	fmt.Fprintln(&b)
	_, err := w.Write(b.Bytes())
	return err
}

// Text is for people: score-unit numbers get 3 decimals and d_z gets 2. JSON
// keeps 6 significant digits for machines.
func signed(x float64) string { return fixed(x, 3) }

func fixed(x float64, decimals int) string {
	s := strconv.FormatFloat(x, 'f', decimals, 64)
	if !strings.HasPrefix(s, "-") {
		s = "+" + s
	}
	if strings.Trim(s, "+-0.") == "" {
		return "+" + s[1:] // never print -0.000
	}
	return s
}

func label(s string) string {
	if strings.ContainsAny(s, "\t\r\n") {
		return strconv.Quote(s)
	}
	return s
}

func writeExplanations(w io.Writer, r compare.Report) {
	seen := make(map[string]bool)
	for _, row := range r.Rows {
		seen[row.Verdict] = true
		if row.BelowMinEffect {
			seen["below_min_effect"] = true
		}
		if row.TooFewForInterval {
			seen["too_few_for_interval"] = true
		}
	}
	for _, explanation := range []struct{ kind, text string }{
		{"regressed", "Regressed: the confidence interval is entirely below zero, so the head scores lower."},
		{"improved", "Improved: the confidence interval is entirely above zero, so the head scores higher."},
		{"no_meaningful_change", "No meaningful change: the confidence interval stays within the smallest change you care about in either direction."},
		{"inconclusive", "Inconclusive: these cases cannot yet tell a meaningful change from no meaningful change. Add cases and analyze them together with the existing cases."},
		{"below_min_effect", "Below min effect: the head scores lower, but the whole confidence interval is smaller than the change you care about."},
		{"too_few_for_interval", "Too few for interval: there are too few cases to bound the change at this confidence. Add cases and analyze them together with the existing cases."},
	} {
		if seen[explanation.kind] {
			fmt.Fprintf(w, "\n%s https://unnoise.dev/docs/explanation/#the-verdict-rule\n", explanation.text)
		}
	}
}
