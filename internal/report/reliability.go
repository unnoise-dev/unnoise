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
	"unnoise.dev/internal/reliability"
)

// FlakyJSONSchema publishes the trial-instability output contract.
//
//go:embed flaky.schema.json
var FlakyJSONSchema []byte

// JudgeJSONSchema publishes the judge-consistency output contract.
//
//go:embed judge-check.schema.json
var JudgeJSONSchema []byte

type flakyDocument struct {
	Schema string `json:"schema"`
	reliability.FlakyReport
}

type judgeDocument struct {
	Schema string `json:"schema"`
	reliability.JudgeReport
}

// FlakyJSON rounds copies so serialization cannot alter a cutoff decision.
func FlakyJSON(w io.Writer, r reliability.FlakyReport) error {
	r.MinSD = roundFloat(r.MinSD)
	r.PassThreshold = roundFloat(r.PassThreshold)
	r.Cases = slices.Clone(r.Cases)
	r.Summaries = slices.Clone(r.Summaries)
	for i := range r.Cases {
		r.Cases[i].SD = roundFloat(r.Cases[i].SD)
		r.Cases[i].PassRate = roundFloat(r.Cases[i].PassRate)
	}
	for i := range r.Summaries {
		r.Summaries[i].MeanSD = roundFloat(r.Summaries[i].MeanSD)
		r.Summaries[i].PassAt1 = roundFloat(r.Summaries[i].PassAt1)
		r.Summaries[i].PassAtK = roundPtr(r.Summaries[i].PassAtK)
		r.Summaries[i].PassHatK = roundPtr(r.Summaries[i].PassHatK)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(flakyDocument{Schema: "unnoise/flaky-v1", FlakyReport: r})
}

// JudgeJSON keeps undefined alpha and intervals explicit as null.
func JudgeJSON(w io.Writer, r reliability.JudgeReport) error {
	r.Rows = slices.Clone(r.Rows)
	for i := range r.Rows {
		row := &r.Rows[i]
		row.Alpha = roundPtr(row.Alpha)
		row.Interval.Lo = roundPtr(row.Interval.Lo)
		row.Interval.Hi = roundPtr(row.Interval.Hi)
		row.Agreement = roundFloat(row.Agreement)
		row.MeanSD = roundFloat(row.MeanSD)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(judgeDocument{Schema: "unnoise/judge-check-v1", JudgeReport: r})
}

// FlakyText puts the ranking before the full per-scorer summaries.
func FlakyText(w io.Writer, r reliability.FlakyReport) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "flaky: run=%s seed=%d errors=%s min_sd=%.3f top=%d\n", label(r.RunID), r.Seed, r.ErrorsMode, r.MinSD, r.Top)
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "suite\tscorer\tcase\ttrials\tsd\tpass_rate\terrors\tflaky")
	for _, c := range r.Cases {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%.3f\t%.3f\t%d\t%t\n", label(c.Suite), label(c.Scorer), label(c.CaseID), c.Trials, c.SD, c.PassRate, c.Errors, c.Flaky)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(&b, "\nsummary:")
	fmt.Fprintln(tw, "suite\tscorer\tcases\tflaky\tmean_sd\tpass@1\tk\tk_cases\tpass@k\tpass^k")
	for _, s := range r.Summaries {
		number := func(x *float64) string {
			if x == nil {
				return "undefined"
			}
			return fmt.Sprintf("%.3f", *x)
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%.3f\t%.3f\t%d\t%d\t%s\t%s\n", label(s.Suite), label(s.Scorer), s.Cases, s.Flaky, s.MeanSD, s.PassAt1, s.K, s.KCases, number(s.PassAtK), number(s.PassHatK))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	reliabilityErrors(&b, r.Errors)
	_, err := w.Write(b.Bytes())
	return err
}

// JudgeText states the scope of consistency to avoid implying judge accuracy.
func JudgeText(w io.Writer, r reliability.JudgeReport) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "judge-check: run=%s seed=%d confidence=%.3f resamples=%d (errored judgments left out)\n", label(r.RunID), r.Seed, r.Confidence, r.Resamples)
	fmt.Fprintln(&b, "Measures consistency, not accuracy. Unreliable scorers are too noisy to gate on.")
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "suite\tscorer\toutputs\tjudgments\talpha\tinterval\tagreement\tmean_sd\tstatus\tgated")
	number := func(p *float64) string {
		if p == nil {
			return "undefined"
		}
		return strings.TrimPrefix(fixed(*p, 3), "+")
	}
	for _, row := range r.Rows {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%s\t[%s, %s]\t%.3f\t%.3f\t%s\t%t\n", label(row.Suite), label(row.Scorer), row.Outputs, row.Judgments, number(row.Alpha), number(row.Interval.Lo), number(row.Interval.Hi), row.Agreement, row.MeanSD, row.Status, row.Gated)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	reliabilityErrors(&b, r.Errors)
	result := "pass"
	if r.ExitCode != 0 {
		result = "fail"
	}
	fmt.Fprintf(&b, "result: %s\n", result)
	_, err := w.Write(b.Bytes())
	return err
}

func reliabilityErrors(w io.Writer, counts []pair.ErrorCount) {
	for _, count := range counts {
		if count.Count > 0 {
			fmt.Fprintf(w, "errors: scorer=%s count=%d\n", label(count.Scorer), count.Count)
		}
	}
}
