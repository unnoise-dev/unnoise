package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/ingest"
	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
	"unnoise.dev/schema"
)

var update = flag.Bool("update", false, "rewrite demo golden files")

func demoDir(scenario int) string {
	return filepath.Join("..", "..", "testdata", "demo", fmt.Sprintf("scenario%d", scenario))
}

func demoArgs(scenario int, asJSON bool) []string {
	args := []string{"compare"}
	if scenario == 2 {
		args = append(args, "--slices", "category")
	}
	if asJSON {
		args = append(args, "--json")
	}
	return append(args, filepath.Join(demoDir(scenario), "base.jsonl"), filepath.Join(demoDir(scenario), "head.jsonl"))
}

func invoke(t *testing.T, args []string, wantCode int) []byte {
	t.Helper()
	return invokeIn(t, ".", args, wantCode)
}

func invokeIn(t *testing.T, dir string, args []string, wantCode int) []byte {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(args, dir, &stdout, &stderr); code != wantCode || stderr.Len() != 0 {
		t.Fatalf("run(%v) = %d, want %d; stderr: %s", args, code, wantCode, stderr.String())
	}
	return stdout.Bytes()
}

func TestDemoGoldensAndStory(t *testing.T) {
	t.Parallel()
	for scenario := 1; scenario <= 2; scenario++ {
		t.Run(fmt.Sprint(scenario), func(t *testing.T) {
			t.Parallel()
			wantCode := scenario - 1
			p := policy.Default()
			if scenario == 2 {
				p.Gate.Slices = []string{"category"}
			}
			base, err := ingest.Read([]string{filepath.Join(demoDir(scenario), "base.jsonl")}, "")
			if err != nil {
				t.Fatal(err)
			}
			head, err := ingest.Read([]string{filepath.Join(demoDir(scenario), "head.jsonl")}, "")
			if err != nil {
				t.Fatal(err)
			}
			r, err := compare.Analyze(pair.Build(base, head, p.Errors), p, nil)
			if err != nil {
				t.Fatal(err)
			}
			assertStory(t, scenario, r)
			jsonOut := invoke(t, demoArgs(scenario, true), wantCode)
			var rendered compare.Report
			if err := json.Unmarshal(jsonOut, &rendered); err != nil {
				t.Fatal(err)
			}
			// Assert the story before updating any goldens: golden updates must
			// never bless a dataset that no longer demonstrates the product.
			assertStory(t, scenario, rendered)
			textOut := invoke(t, demoArgs(scenario, false), wantCode)
			for _, file := range []struct {
				name string
				data []byte
			}{{"compare.json", jsonOut}, {"compare.txt", textOut},
				{"compact.txt", invoke(t, formatArgs(scenario, "compact"), wantCode)},
				{"compare.md", invoke(t, formatArgs(scenario, "markdown"), wantCode)}} {
				path := filepath.Join(demoDir(scenario), file.name)
				if *update {
					if err := os.WriteFile(path, file.data, 0644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(file.data, want) {
					t.Fatalf("%s differs; review with -update\n%s", path, file.data)
				}
			}
		})
	}
}

func assertStory(t *testing.T, scenario int, r compare.Report) {
	t.Helper()
	var overall, refunds *compare.Row
	for i := range r.Rows {
		row := &r.Rows[i]
		if row.ID == "demo/correctness/overall" {
			overall = row
		}
		if row.ID == "demo/correctness/category=refunds" {
			refunds = row
		}
	}
	if overall == nil {
		t.Fatal("missing overall row")
	}
	base, baseRefunds := scoreMeans(t, filepath.Join(demoDir(scenario), "base.jsonl"))
	head, headRefunds := scoreMeans(t, filepath.Join(demoDir(scenario), "head.jsonl"))
	if scenario == 1 {
		if overall.N != 60 || overall.Verdict != "inconclusive" || math.Round(overall.Delta*100)/100 != -.03 ||
			overall.Interval.Lo == nil || overall.Interval.Hi == nil || math.Abs(*overall.Interval.Lo+.07) > .01 || math.Abs(*overall.Interval.Hi-.01) > .01 ||
			overall.CasesNeeded == nil || *overall.CasesNeeded < 290 || *overall.CasesNeeded > 330 || r.Exit.Code != 0 {
			t.Fatalf("scenario 1 story changed: %+v / %+v", *overall, r.Exit)
		}
		if math.Abs(base-.82) > .005 || math.Abs(head-.79) > .005 || base < .80 || head >= .80 {
			t.Fatalf("scenario 1 fixed gate story changed: base=%g head=%g", base, head)
		}
	} else {
		if overall.N != 200 || overall.Verdict != "inconclusive" || refunds == nil || refunds.N != 12 || !refunds.Family || refunds.Verdict != "regressed" || refunds.BelowMinEffect || r.Exit.Code != 1 {
			t.Fatalf("scenario 2 story changed: overall=%+v refunds=%+v exit=%+v", overall, refunds, r.Exit)
		}
		if base < .80 || head < .80 || math.Abs(base-.84) > .01 || math.Abs(head-.82) > .01 || math.Abs(baseRefunds-.90) > .02 || math.Abs(headRefunds-.60) > .02 {
			t.Fatalf("scenario 2 fixed gate story changed: base=%g head=%g refunds=%g -> %g", base, head, baseRefunds, headRefunds)
		}
	}
}

func scoreMeans(t *testing.T, path string) (overall, refunds float64) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rs, err := schema.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range rs {
		overall += *r.Score / float64(len(rs))
		for _, tag := range r.Tags {
			if tag == "category:refunds" {
				refunds += *r.Score
				n++
			}
		}
	}
	if n > 0 {
		refunds /= float64(n)
	}
	return
}

func TestCompareDeterminism(t *testing.T) {
	t.Parallel()
	for scenario := 1; scenario <= 2; scenario++ {
		for _, asJSON := range []bool{false, true} {
			args := demoArgs(scenario, asJSON)
			first := invoke(t, args, scenario-1)
			second := invoke(t, args, scenario-1)
			if !bytes.Equal(first, second) {
				t.Fatalf("non-deterministic output: %v", args)
			}
		}
	}
}

func TestUsageAndErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args    []string
		code    int
		message string
	}{
		{nil, 2, "usage:"}, {[]string{"unknown"}, 2, "usage:"},
		{[]string{"help"}, 0, "usage:"}, {[]string{"-h"}, 0, "usage:"}, {[]string{"--help"}, 0, "usage:"},
		{[]string{"compare", "-h"}, 0, "-confidence"}, {[]string{"ingest", "-h"}, 0, "usage:"},
		{[]string{"compare"}, 2, "requires BASE and HEAD"}, {[]string{"compare", "--bad"}, 2, "flag provided but not defined"},
		{[]string{"compare", "--min-effect", "oops"}, 2, "invalid value"},
		{[]string{"compare", "--confidence", "1", "base", "head"}, 2, "confidence:"},
		{[]string{"compare", "--min-effect", "-1", "base", "head"}, 2, "min_effect:"},
		{[]string{"compare", "--errors", "other", "base", "head"}, 2, "errors:"},
		{[]string{"compare", "--seed", "-1", "base", "head"}, 2, "invalid value"},
		{[]string{"compare", "--scorers", "q,", "base", "head"}, 2, "scorers:"},
		{[]string{"compare", "--slices", ",tag", "base", "head"}, 2, "slices:"},
		{[]string{"compare", "base,", "head"}, 2, "BASE:"},
		{[]string{"compare", "base", ",head"}, 2, "HEAD:"},
		{[]string{"compare", "base", "head", "--json"}, 2, "flags must go before arguments"},
		{[]string{"compare", "absent.jsonl", "absent-head.jsonl"}, 2, "absent.jsonl"},
		{[]string{"ingest"}, 2, "requires at least one file"},
		{[]string{"ingest", "--bad"}, 2, "flag provided but not defined"},
		{[]string{"ingest", "absent.jsonl"}, 2, "absent.jsonl"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			if got := run(tc.args, ".", &stdout, &stderr); got != tc.code {
				t.Fatalf("code=%d, want %d; %s", got, tc.code, stderr.String())
			}
			out := stdout.String()
			if tc.code == 2 {
				out = stderr.String()
				if stdout.Len() != 0 || !strings.HasPrefix(out, "unnoise: ") {
					t.Fatalf("incorrect error streams: stdout=%s stderr=%s", stdout.String(), out)
				}
			} else if stderr.Len() != 0 {
				t.Fatal(stderr.String())
			}
			if !strings.Contains(out, tc.message) {
				t.Fatalf("output %q lacks %q", out, tc.message)
			}
		})
	}
}

func writeInput(t *testing.T, dir, name, input string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(input), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestIngestAndRunSelection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	line := `{"schema":"unnoise/v1","run_id":"base","suite":"s","case_id":"a","scorer":"q","pass":true,"tags":["x"],"extension":{"x":7}}` + "\n"
	base := writeInput(t, dir, "base.jsonl", line)
	head := writeInput(t, dir, "head.jsonl", strings.ReplaceAll(line, `"base"`, `"head"`))
	joined := writeInput(t, dir, "joined.jsonl", line+strings.ReplaceAll(line, `"base"`, `"head"`))
	out := invoke(t, []string{"ingest", base, head}, 0)
	rs, err := schema.Decode(bytes.NewReader(out))
	if err != nil || len(rs) != 2 {
		t.Fatalf("normalized input: %s / %v", out, err)
	}
	if rs[0].Score == nil || *rs[0].Score != 1 || rs[0].OutputID != "a/0" || string(rs[0].Extra["extension"]) != `{"x":7}` {
		t.Fatalf("normalization lost defaults or metadata: %+v", rs[0])
	}
	args := []string{"compare", "--base-run", "base", "--head-run", "head", "--min-effect", ".04", "--confidence", ".9", "--seed", "42", "--errors", "exclude", "--scorers", "q", "--slices", "tag", "--json", joined, joined}
	var r compare.Report
	if err := json.Unmarshal(invoke(t, args, 0), &r); err != nil {
		t.Fatal(err)
	}
	if r.BaseRunID != "base" || r.HeadRunID != "head" || r.Policy.MinEffect != .04 || r.Policy.Confidence != .9 || r.Seed != 42 || r.Policy.Errors != "exclude" || r.Policy.Gate.Scorers[0] != "q" || r.Policy.Gate.Slices[0] != "tag" {
		t.Fatalf("flags not applied: %+v", r)
	}
	for _, tc := range []struct {
		args    []string
		message string
	}{
		{[]string{"ingest", base, base}, "duplicate record"},
		{[]string{"compare", joined, head}, "multiple run ids (base, head)"},
		{[]string{"compare", "--base-run", "other", joined, head}, "not found"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(tc.args, ".", &stdout, &stderr); code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.message) {
			t.Fatalf("unexpected input error: %d %s %s", code, stdout.String(), stderr.String())
		}
	}
	bad := writeInput(t, dir, "bad.jsonl", line+"{bad}\n")
	for _, args := range [][]string{{"ingest", bad}, {"compare", bad, head}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, ".", &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), bad+": line 2:") {
			t.Fatalf("lost file/line error: %d %s", code, stderr.String())
		}
	}
}

func TestCommaSeparatedFilesAndExplain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(demoDir(1), "base.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	first := writeInput(t, dir, "first.jsonl", string(bytes.Join(lines[:30], nil)))
	second := writeInput(t, dir, "second.jsonl", string(bytes.Join(lines[30:], nil)))
	args := demoArgs(1, false)
	args[len(args)-2] = first + "," + second
	if !bytes.Equal(invoke(t, args, 0), invoke(t, demoArgs(1, false), 0)) {
		t.Fatal("split files changed output")
	}
	explained := invoke(t, append([]string{"compare", "--explain"}, args[1:]...), 0)
	if !bytes.Contains(explained, []byte("Inconclusive: ")) {
		t.Fatal("missing explanation")
	}
	if strings.Contains(string(explained), "#regressed") {
		t.Fatal("explained absent verdict")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestOutputFailure(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{demoArgs(1, false), demoArgs(1, true), {"ingest", filepath.Join(demoDir(1), "base.jsonl")}} {
		var stderr bytes.Buffer
		if code := run(args, ".", failingWriter{}, &stderr); code != 2 || !strings.Contains(stderr.String(), "unnoise: write failed") {
			t.Fatalf("lost write error: %d %s", code, stderr.String())
		}
	}
}

func TestCompareSpeed(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("speed check skipped under -short")
	}
	dir := t.TempDir()
	paths := make([]string, 2)
	for side := range 2 {
		var data bytes.Buffer
		enc := json.NewEncoder(&data)
		for c := range 1000 {
			for s := range 5 {
				score := .5 + float64((c+s+side)%11)/30
				r := schema.Record{Schema: "unnoise/v1", RunID: fmt.Sprint(side), Suite: "speed", CaseID: fmt.Sprintf("case-%04d", c), Scorer: fmt.Sprint(s), Score: &score, Tags: []string{fmt.Sprintf("category:%d", c%3)}}
				if err := enc.Encode(r); err != nil {
					t.Fatal(err)
				}
			}
		}
		paths[side] = writeInput(t, dir, fmt.Sprintf("%d.jsonl", side), data.String())
	}
	// A stalled runner can slow one attempt; slow code slows all three.
	for range 3 {
		start := time.Now()
		var stderr bytes.Buffer
		code := run([]string{"compare", paths[0], paths[1]}, ".", io.Discard, &stderr)
		elapsed := time.Since(start)
		if code == 2 {
			t.Fatal(stderr.String())
		}
		t.Logf("5,000 records per run, including ingest, pairing, analysis and text: %s", elapsed)
		if elapsed < 2*time.Second || raceEnabled {
			return
		}
	}
	t.Fatal("compare took 2s or more in all 3 attempts")
}

func TestUnknownGateNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	line := `{"schema":"unnoise/v1","run_id":"r","suite":"s","case_id":"a","scorer":"correctness","score":1,"tags":["category:x"]}` + "\n"
	f := writeInput(t, dir, "in.jsonl", line)
	for _, args := range [][]string{
		{"compare", "--scorers", "correctnes", f, f},
		{"compare", "--slices", "categroy", f, f},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, ".", &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "available:") {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
		}
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"version", "--version"} {
		if out := string(invoke(t, []string{arg}, 0)); out != "unnoise dev\n" {
			t.Errorf("%s: %q", arg, out)
		}
	}
}

func TestWorkingDirectoryPaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := writeInput(t, dir, "run.jsonl", string(reliabilityData(t, "flaky")))
	if got := invokeIn(t, dir, []string{"ingest", "run.jsonl"}, 0); !bytes.Equal(got, invoke(t, []string{"ingest", path}, 0)) {
		t.Fatal("relative ingest input changed records")
	}
	policyPath := writeInput(t, dir, "policy.yaml", "{}")
	args := []string{"gate", "--policy", "policy.yaml", "--markdown-out", "comment.md", "run.jsonl", "run.jsonl"}
	got := invokeIn(t, dir, args, 0)
	if !bytes.Equal(got, invoke(t, []string{"gate", "--policy", policyPath, path, path}, 0)) {
		t.Fatal("relative gate paths changed output")
	}
	md, err := os.ReadFile(filepath.Join(dir, "comment.md"))
	if err != nil || !bytes.Equal(md, invoke(t, []string{"compare", "--policy", policyPath, "--format", "markdown", path, path}, 0)) {
		t.Fatalf("relative markdown output: %s (%v)", md, err)
	}
}

func TestCurrentVersion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, set, module, want string }{
		{"release build", "0.2.0", "v9.9.9", "0.2.0"},
		{"go install", "dev", "v0.2.0", "0.2.0"},
		{"go run or test", "dev", "(devel)", "dev"},
		{"no module version", "dev", "", "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			info := &debug.BuildInfo{Main: debug.Module{Version: tc.module}}
			if got := currentVersion(tc.set, info); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	if got := currentVersion("dev", nil); got != "dev" {
		t.Errorf("without build info: got %q, want dev", got)
	}
}
