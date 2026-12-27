// Command unnoise compares paired eval results and validates native JSONL.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/ingest"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/plan"
	"unnoise.dev/internal/policy"
	"unnoise.dev/internal/report"
)

func main() { os.Exit(run(os.Args[1:], ".", os.Stdout, os.Stderr)) }

// version is set by release builds (-X main.version=...).
var version = "dev"

// currentVersion falls back to the module version that go install records,
// because go install does not set the version variable.
func currentVersion(version string, info *debug.BuildInfo) string {
	if version != "dev" || info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return version
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}

const usage = `usage: unnoise compare [flags] BASE HEAD
       unnoise gate [flags] BASE HEAD
       unnoise plan [flags] BASE HEAD
       unnoise flaky [flags] RUN...
       unnoise judge-check [flags] RUN...
       unnoise ingest FILE...
       unnoise version
       unnoise help

BASE and HEAD accept directories or comma-separated files. Flags go before arguments.
Use "unnoise compare -h" for comparison flags.
Use "unnoise flaky -h" or "unnoise judge-check -h" for reliability flags.
`

func run(args []string, dir string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintf(stderr, "unnoise: %v\n", err)
		return 2
	}
	if len(args) == 0 {
		fail(fmt.Errorf("a command is required"))
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	case "version", "--version":
		info, _ := debug.ReadBuildInfo()
		fmt.Fprintf(stdout, "unnoise %s\n", currentVersion(version, info))
		return 0
	case "compare", "gate", "plan":
		return runCompare(args[0], args[1:], dir, stdout, stderr)
	case "flaky", "judge-check":
		return runReliability(args[0], args[1:], dir, stdout, stderr)
	case "ingest":
		fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		if err := fs.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				fmt.Fprintln(stdout, "usage: unnoise ingest FILE...")
				return 0
			}
			return fail(err)
		}
		if fs.NArg() == 0 {
			return fail(fmt.Errorf("ingest requires at least one file"))
		}
		if err := normalize(resolvePaths(dir, fs.Args()), stdout, stderr); err != nil {
			return fail(err)
		}
		return 0
	default:
		fail(fmt.Errorf("unknown command %q", args[0]))
		fmt.Fprint(stderr, usage)
		return 2
	}
}

func runCompare(command string, args []string, dir string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintf(stderr, "unnoise: %v\n", err)
		return 2
	}
	p := policy.Default()
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var baseID, headID, scorers, slices, policyPath, baseCreated, markdownOut string
	format := "text"
	if command == "gate" {
		format = "compact"
	}
	maxBaseAge := p.Gate.MaxBaseAge
	fs.StringVar(&policyPath, "policy", "", "policy file (default ./.unnoise.yaml if present)")
	if command != "plan" {
		fs.StringVar(&format, "format", format, "output format: text, json, compact, markdown")
		fs.StringVar(&baseCreated, "base-created", "", "base artifact creation time (RFC3339)")
		fs.StringVar(&maxBaseAge, "max-base-age", maxBaseAge, "maximum base age before warning (days or Go duration)")
	}
	if command == "gate" {
		fs.StringVar(&markdownOut, "markdown-out", "", "also write PR-comment markdown to this file")
	}
	var asJSON, explain bool
	fs.StringVar(&baseID, "base-run", "", "base run ID when input contains multiple runs")
	fs.StringVar(&headID, "head-run", "", "head run ID when input contains multiple runs")
	fs.Float64Var(&p.MinEffect, "min-effect", p.MinEffect, "smallest score change worth caring about")
	fs.Float64Var(&p.Confidence, "confidence", p.Confidence, "confidence level between 0 and 1")
	fs.Uint64Var(&p.Seed, "seed", p.Seed, "fixed sampling seed")
	fs.StringVar(&p.Errors, "errors", p.Errors, "error treatment: as_zero or exclude")
	fs.StringVar(&scorers, "scorers", "", "comma-separated gating scorers (default all)")
	fs.StringVar(&slices, "slices", "", "comma-separated gating slice dimensions")
	fs.BoolVar(&asJSON, "json", false, "write versioned JSON")
	if command != "plan" {
		fs.BoolVar(&explain, "explain", false, "explain verdicts in text and markdown output")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintf(stdout, "usage: unnoise %s [flags] BASE HEAD\n", command)
			fs.SetOutput(stdout)
			fs.PrintDefaults()
			return 0
		}
		return fail(err)
	}
	if fs.NArg() != 2 {
		return fail(fmt.Errorf("%s requires BASE and HEAD; flags must go before arguments", command))
	}
	flags := p
	var found bool
	var err error
	p, found, err = policy.Load(dir, policyPath)
	if err != nil {
		return fail(err)
	}
	if command == "gate" && !found {
		fmt.Fprintln(stderr, "unnoise: gate requires a policy file (--policy PATH or ./.unnoise.yaml).")
		fmt.Fprintln(stderr, "Create .unnoise.yaml, for example: {min_effect: 0.03, gate: {scorers: [correctness]}}")
		fmt.Fprintln(stderr, "Then run: unnoise gate BASE HEAD")
		return 2
	}
	// Parsing flags into defaults first lets Visit apply only explicit overrides.
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "min-effect":
			p.MinEffect = flags.MinEffect
		case "confidence":
			p.Confidence = flags.Confidence
		case "seed":
			p.Seed = flags.Seed
		case "errors":
			p.Errors = flags.Errors
		case "max-base-age":
			p.Gate.MaxBaseAge = maxBaseAge
		case "scorers", "slices":
			value, target := scorers, &p.Gate.Scorers
			if f.Name == "slices" {
				value, target = slices, &p.Gate.Slices
			}
			if value == "" {
				*target = []string{}
			} else if list, listErr := commaList(value); listErr != nil {
				err = fmt.Errorf("%s: %w", f.Name, listErr)
			} else {
				*target = list
			}
		}
	})
	if err != nil {
		return fail(err)
	}
	if asJSON {
		format = "json"
	}
	switch format {
	case "text", "json", "compact", "markdown":
	default:
		return fail(fmt.Errorf("format: must be text, json, compact or markdown"))
	}
	var baseAge *time.Duration
	if baseCreated != "" {
		created, err := time.Parse(time.RFC3339, baseCreated)
		if err != nil {
			return fail(fmt.Errorf("base-created: %w", err))
		}
		baseAge = new(max(0, time.Since(created)))
	}
	if err := p.Validate(); err != nil {
		return fail(err)
	}
	baseFiles, err := commaList(fs.Arg(0))
	if err != nil {
		return fail(fmt.Errorf("BASE: %w", err))
	}
	headFiles, err := commaList(fs.Arg(1))
	if err != nil {
		return fail(fmt.Errorf("HEAD: %w", err))
	}
	base, err := ingest.Read(resolvePaths(dir, baseFiles), baseID)
	if err != nil {
		return fail(err)
	}
	head, err := ingest.Read(resolvePaths(dir, headFiles), headID)
	if err != nil {
		return fail(err)
	}
	warn(stderr, append(base.Warnings, head.Warnings...))
	pairs := pair.Build(base, head, p.Errors)
	if command == "plan" {
		r, err := plan.Analyze(pairs, p)
		if err != nil {
			return fail(err)
		}
		if asJSON {
			err = report.PlanJSON(stdout, r)
		} else {
			err = report.PlanText(stdout, r)
		}
		if err != nil {
			return fail(err)
		}
		return 0
	}
	r, err := compare.Analyze(pairs, p, baseAge)
	if err != nil {
		return fail(err)
	}
	if markdownOut != "" {
		var markdown strings.Builder
		if err := report.Markdown(&markdown, r, explain); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(resolvePaths(dir, []string{markdownOut})[0], []byte(markdown.String()), 0644); err != nil {
			return fail(err)
		}
	}
	switch format {
	case "json":
		err = report.JSON(stdout, r)
	case "text":
		err = report.Text(stdout, r, explain)
	case "compact":
		err = report.Compact(stdout, r)
	case "markdown":
		err = report.Markdown(stdout, r, explain)
	}
	if err != nil {
		return fail(err)
	}
	return r.Exit.Code
}

func commaList(s string) ([]string, error) {
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" {
			return nil, fmt.Errorf("comma-separated list contains an empty entry")
		}
	}
	return parts, nil
}

// warn prints each distinct warning once: BASE and HEAD can be the same file.
func warn(w io.Writer, warnings []string) {
	for i, warning := range warnings {
		if !slices.Contains(warnings[:i], warning) {
			fmt.Fprintf(w, "unnoise: warning: %s\n", warning)
		}
	}
}

func normalize(files []string, w, stderr io.Writer) error {
	records, warnings, err := ingest.Load(files)
	if err != nil {
		return err
	}
	warn(stderr, warnings)
	enc := json.NewEncoder(w)
	for _, record := range records {
		if err := enc.Encode(record); err != nil {
			return err
		}
	}
	return nil
}

func resolvePaths(dir string, paths []string) []string {
	for i, path := range paths {
		if dir != "." && !filepath.IsAbs(path) {
			paths[i] = filepath.Join(dir, path)
		}
	}
	return paths
}
