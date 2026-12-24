package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"unnoise.dev/internal/ingest"
	"unnoise.dev/internal/policy"
	"unnoise.dev/internal/reliability"
	"unnoise.dev/internal/report"
)

func runReliability(command string, args []string, dir string, stdout, stderr io.Writer) int {
	fail := func(err error) int { fmt.Fprintf(stderr, "unnoise: %v\n", err); return 2 }
	p := policy.Default()
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var runID, policyPath string
	var asJSON bool
	top, minSD := 20, 0.1
	k := 0
	fs.StringVar(&runID, "run", "", "run ID when input contains multiple runs")
	fs.StringVar(&policyPath, "policy", "", "policy file (default ./.unnoise.yaml if present)")
	fs.Uint64Var(&p.Seed, "seed", p.Seed, "fixed sampling seed")
	fs.BoolVar(&asJSON, "json", false, "write versioned JSON")
	if command == "flaky" {
		// judge-check always leaves errored judgments out, so --errors is flaky-only.
		fs.StringVar(&p.Errors, "errors", p.Errors, "error treatment: as_zero or exclude")
		fs.IntVar(&k, "k", 0, "pass@k and pass^k trials (default smallest eligible trial count per scorer)")
		fs.IntVar(&top, "top", top, "maximum ranked cases to show")
		fs.Float64Var(&minSD, "min-sd", minSD, "minimum between-trial SD for a flaky case")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintf(stdout, "usage: unnoise %s [flags] RUN...\n", command)
			fs.SetOutput(stdout)
			fs.PrintDefaults()
			return 0
		}
		return fail(err)
	}
	if fs.NArg() == 0 {
		return fail(fmt.Errorf("%s requires at least one run file or directory; flags must go before arguments", command))
	}
	if command == "flaky" {
		invalidK := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "k" && k < 1 {
				invalidK = true
			}
		})
		if invalidK {
			return fail(fmt.Errorf("k: must be positive"))
		}
	}
	flags := p
	p, found, err := policy.Load(dir, policyPath)
	if err != nil {
		return fail(err)
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "errors":
			p.Errors = flags.Errors
		case "seed":
			p.Seed = flags.Seed
		}
	})
	if !found {
		p.Gate.Scorers = []string{}
	}
	if err := p.Validate(); err != nil {
		return fail(err)
	}
	var files []string
	for _, arg := range fs.Args() {
		paths, err := commaList(arg)
		if err != nil {
			return fail(fmt.Errorf("RUN: %w", err))
		}
		files = append(files, paths...)
	}
	run, err := ingest.Read(resolvePaths(dir, files), runID)
	if err != nil {
		return fail(fmt.Errorf("%s", strings.ReplaceAll(err.Error(), "--base-run or --head-run", "--run")))
	}
	warn(stderr, run.Warnings)
	if command == "flaky" {
		r, err := reliability.Flaky(run, p, top, minSD, k)
		if err != nil {
			return fail(err)
		}
		if asJSON {
			err = report.FlakyJSON(stdout, r)
		} else {
			err = report.FlakyText(stdout, r)
		}
		if err != nil {
			return fail(err)
		}
		return 0
	}
	r, err := reliability.JudgeCheck(run, p)
	if err != nil {
		return fail(err)
	}
	if asJSON {
		err = report.JudgeJSON(stdout, r)
	} else {
		err = report.JudgeText(stdout, r)
	}
	if err != nil {
		return fail(err)
	}
	return r.ExitCode
}
