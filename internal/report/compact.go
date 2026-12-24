package report

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"unnoise.dev/internal/compare"
)

// Compact keeps a clean decision on one line and gives each finding its evidence.
func Compact(w io.Writer, r compare.Report) error {
	r = rounded(r)
	var b bytes.Buffer
	failures, warnings := 0, 0
	for _, reason := range r.Exit.Reasons {
		if reason.Action == "fail" {
			failures++
		} else if reason.Action == "warn" {
			warnings++
		}
	}
	fmt.Fprintf(&b, "unnoise: %s (%s, family %d", result(r), count(len(r.Rows), "row"), r.FamilySize)
	if failures+warnings > 0 {
		fmt.Fprintf(&b, ", %s", findingCounts(failures, warnings))
	}
	fmt.Fprint(&b, ")")
	for _, line := range metadataLines(r) {
		fmt.Fprintf(&b, "; %s", line)
	}
	fmt.Fprintln(&b)
	for _, reason := range r.Exit.Reasons {
		if reason.Action == "fail" || reason.Action == "warn" {
			fmt.Fprintf(&b, "%s: %s\n", reason.Action, finding(r, reason))
		}
	}
	_, err := w.Write(b.Bytes())
	return err
}

func result(r compare.Report) string {
	if r.Exit.Code != 0 {
		return "fail"
	}
	return "pass"
}

func interval(row compare.Row) string {
	lo, hi := "-inf", "+inf"
	if row.Interval.Lo != nil {
		lo = signed(*row.Interval.Lo)
	}
	if row.Interval.Hi != nil {
		hi = signed(*row.Interval.Hi)
	}
	return "[" + lo + ", " + hi + "]"
}

func notes(row compare.Row, minEffect float64) string {
	var parts []string
	if row.BelowMinEffect {
		parts = append(parts, "below min effect")
	}
	switch {
	case row.TooFewForInterval:
		parts = append(parts, "too few for interval; add cases and analyze together")
	case row.CasesNeeded == nil:
	case *row.CasesNeeded <= float64(row.N):
		// The planned size assumes a true change of 0 or min_effect; still
		// inconclusive past it, the change most likely lies in between.
		parts = append(parts, fmt.Sprintf("already past the planned %g cases; the change is likely between 0 and min_effect", *row.CasesNeeded))
	default:
		if d := row.DetectableEffect; d != nil && *d >= 1 { // scores lie in [0, 1]
			parts = append(parts, fmt.Sprintf("%d cases are too few to detect any change", row.N))
		} else if d != nil {
			parts = append(parts, fmt.Sprintf("%d cases can detect changes of about %.2g or more", row.N, *d))
		}
		parts = append(parts, fmt.Sprintf("detecting %g (min_effect) needs about %.0f in total", minEffect, *row.CasesNeeded))
	}
	return strings.Join(parts, "; ")
}

func finding(r compare.Report, reason compare.Reason) string {
	for _, row := range r.Rows {
		if reason.RowID != "" && row.ID == reason.RowID {
			s := fmt.Sprintf("%s %s n=%d delta=%s interval=%s", row.ID, reason.Kind, row.N, signed(row.Delta), interval(row))
			if note := notes(row, r.Policy.MinEffect); note != "" {
				s += "; " + note
			}
			return s
		}
	}
	s := reason.Kind
	if reason.Scorer != "" {
		s += " scorer=" + label(reason.Scorer)
	}
	switch reason.Kind {
	case "missing_cases":
		s += fmt.Sprintf(": %d missing from head", len(r.Unpaired.BaseOnly))
	case "stale_base":
		if r.BaseAgeSeconds != nil {
			s += fmt.Sprintf(": base age %s exceeds %s", age(*r.BaseAgeSeconds), r.Policy.Gate.MaxBaseAge)
		}
	case "model_changed":
		s += ": base=" + labels(r.BaseMetadata.Models) + " head=" + labels(r.HeadMetadata.Models)
	}
	return s
}

func labels(values []string) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = label(value)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func metadataLines(r compare.Report) []string {
	var lines []string
	if r.BaseAgeSeconds != nil {
		lines = append(lines, fmt.Sprintf("base age: %s (max %s)", age(*r.BaseAgeSeconds), r.Policy.Gate.MaxBaseAge))
	}
	for _, side := range []struct {
		name string
		data compare.Metadata
	}{{"base", r.BaseMetadata}, {"head", r.HeadMetadata}} {
		var values []string
		for _, field := range []struct {
			name string
			data []string
		}{{"model", side.data.Models}, {"commit", side.data.Commits}, {"config_hash", side.data.ConfigHashes}} {
			if len(field.data) > 0 {
				values = append(values, field.name+"="+labels(field.data))
			}
		}
		if len(values) > 0 {
			lines = append(lines, side.name+": "+strings.Join(values, " "))
		}
	}
	return lines
}

func count(n int, word string) string {
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

// age reads like a person would say it: hours up to two days, then days.
func age(seconds float64) string {
	if h := seconds / 3600; h < 48 {
		return fmt.Sprintf("%.0fh", h)
	}
	return fmt.Sprintf("%.1f days", seconds/86400)
}

// findingCounts leaves out zero counts: "1 failure", not "1 failure, 0 warnings".
func findingCounts(failures, warnings int) string {
	var parts []string
	if failures > 0 {
		parts = append(parts, count(failures, "failure"))
	}
	if warnings > 0 {
		parts = append(parts, count(warnings, "warning"))
	}
	return strings.Join(parts, ", ")
}
