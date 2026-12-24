package report

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"strings"

	"unnoise.dev/internal/compare"
	"unnoise.dev/stats"
)

// Markdown starts with the Action's stable marker so comments can be updated.
func Markdown(w io.Writer, r compare.Report, explain bool) error {
	r = rounded(r)
	var b bytes.Buffer
	failures, warnings := 0, 0
	for _, reason := range r.Exit.Reasons {
		switch reason.Action {
		case "fail":
			failures++
		case "warn":
			warnings++
		}
	}
	fmt.Fprintf(&b, "<!-- unnoise -->\n## unnoise: %s", result(r))
	if failures+warnings > 0 {
		fmt.Fprintf(&b, " (%s)", findingCounts(failures, warnings))
	}
	fmt.Fprint(&b, "\n\n")
	confidence := r.Policy.Confidence
	for _, row := range r.Rows {
		if row.Family {
			confidence = row.Confidence
			break
		}
	}
	fmt.Fprintf(&b, "Gating family: %s. Adjusted confidence: %g. Min effect: %.3f.\n\n", count(r.FamilySize, "member"), confidence, r.Policy.MinEffect)
	if r.FamilySize > 0 {
		markdownTable(&b, r, true)
	}
	var exploratory bool
	for _, row := range r.Rows {
		if !row.Family && row.Verdict == stats.Regressed {
			exploratory = true
		}
	}
	if exploratory {
		fmt.Fprint(&b, "\n<details>\n<summary>Exploratory regressions (unadjusted confidence)</summary>\n\n")
		markdownTable(&b, r, false)
		fmt.Fprintln(&b, "\n</details>")
	}
	for _, action := range []string{"fail", "warn"} {
		started := false
		for _, reason := range r.Exit.Reasons {
			// Row findings are already in the family table; list only the
			// findings that have no row, such as missing cases or a stale base.
			if reason.Action != action || reason.RowID != "" {
				continue
			}
			if !started {
				heading := "Failures"
				if action == "warn" {
					heading = "Warnings"
				}
				fmt.Fprintf(&b, "\n### %s\n\n", heading)
				started = true
			}
			fmt.Fprintf(&b, "- %s\n", markdownEscape(finding(r, reason)))
		}
	}
	if lines := metadataLines(r); len(lines) > 0 {
		fmt.Fprint(&b, "\n### Run metadata\n\n")
		for _, line := range lines {
			fmt.Fprintf(&b, "- %s\n", markdownEscape(line))
		}
	}
	if explain {
		writeExplanations(&b, r)
	}
	_, err := w.Write(b.Bytes())
	return err
}

func markdownTable(w io.Writer, r compare.Report, family bool) {
	fmt.Fprintln(w, "| id | n | delta | interval | verdict | note |")
	fmt.Fprintln(w, "| --- | ---: | ---: | --- | --- | --- |")
	for _, row := range r.Rows {
		if row.Family != family || (!family && row.Verdict != stats.Regressed) {
			continue
		}
		note := notes(row, r.Policy.MinEffect)
		if row.Method == "sign_flip" {
			if note != "" {
				note += "; "
			}
			note += "small sample: exact sign-flip test"
		}
		fmt.Fprintf(w, "| %s | %d | %s | %s | %s | %s |\n", markdownEscape(row.ID), row.N, signed(row.Delta), interval(row), markdownEscape(row.Verdict), markdownEscape(note))
	}
}

func markdownEscape(s string) string {
	// A word joiner (U+2060) after "@" and inside "://" and "www." keeps text
	// from run data from notifying people or becoming links in a PR comment.
	return strings.NewReplacer("@", "@\u2060", "://", ":\u2060//", "www.", "www\u2060.", "\\", "\\\\", "|", "\\|", "`", "\\`", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "\r", " ", "\n", "<br>", "\t", " ").Replace(html.EscapeString(s))
}
