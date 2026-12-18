// Command unnoise compares paired eval results and validates native JSONL.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/ingest"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
	"unnoise.dev/internal/report"
	"unnoise.dev/schema"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

const usage = `usage: unnoise compare [flags] BASE HEAD
       unnoise ingest FILE...
       unnoise help

BASE and HEAD accept comma-separated files. Flags go before arguments.
Use "unnoise compare -h" for comparison flags.
`

func run(args []string, stdout, stderr io.Writer) int {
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
	case "compare":
		return runCompare(args[1:], stdout, stderr)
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
		if err := normalize(fs.Args(), stdout); err != nil {
			return fail(err)
		}
		return 0
	default:
		fail(fmt.Errorf("unknown command %q", args[0]))
		fmt.Fprint(stderr, usage)
		return 2
	}
}

func runCompare(args []string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintf(stderr, "unnoise: %v\n", err)
		return 2
	}
	p := policy.Default()
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var baseID, headID, scorers, slices string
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
	fs.BoolVar(&explain, "explain", false, "explain verdicts in text output")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, "usage: unnoise compare [flags] BASE HEAD")
			fs.SetOutput(stdout)
			fs.PrintDefaults()
			return 0
		}
		return fail(err)
	}
	if fs.NArg() != 2 {
		return fail(fmt.Errorf("compare requires BASE and HEAD; flags must go before arguments"))
	}
	var err error
	if scorers != "" {
		p.Gate.Scorers, err = commaList(scorers)
		if err != nil {
			return fail(fmt.Errorf("scorers: %w", err))
		}
	}
	if slices != "" {
		p.Gate.Slices, err = commaList(slices)
		if err != nil {
			return fail(fmt.Errorf("slices: %w", err))
		}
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
	base, err := ingest.Read(baseFiles, baseID)
	if err != nil {
		return fail(err)
	}
	head, err := ingest.Read(headFiles, headID)
	if err != nil {
		return fail(err)
	}
	r, err := compare.Analyze(pair.Build(base, head, p.Errors), p)
	if err != nil {
		return fail(err)
	}
	if asJSON {
		err = report.JSON(stdout, r)
	} else {
		err = report.Text(stdout, r, explain)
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

func normalize(files []string, w io.Writer) error {
	var records []schema.Record
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		rs, decodeErr := schema.Decode(f)
		closeErr := f.Close()
		if decodeErr != nil {
			return fmt.Errorf("%s: %w", path, decodeErr)
		}
		if closeErr != nil {
			return fmt.Errorf("%s: %w", path, closeErr)
		}
		records = append(records, rs...)
	}
	if err := schema.Validate(records); err != nil {
		return fmt.Errorf("merged files: %w", err)
	}
	enc := json.NewEncoder(w)
	for _, record := range records {
		if err := enc.Encode(record); err != nil {
			return err
		}
	}
	return nil
}
