package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"unnoise.dev/internal/compare"
)

func formatArgs(scenario int, format string) []string {
	args := demoArgs(scenario, false)
	return append([]string{args[0], "--format", format}, args[1:]...)
}

func decodeReport(t *testing.T, dir string, args []string, code int) compare.Report {
	t.Helper()
	var r compare.Report
	if err := json.Unmarshal(invokeIn(t, dir, args, code), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPolicyFilePrecedenceAndDiscovery(t *testing.T) {
	t.Parallel()
	base, err := filepath.Abs(filepath.Join(demoDir(2), "base.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	head, err := filepath.Abs(filepath.Join(demoDir(2), "head.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	// Compare needs no file. Gate must explain how to supply one in three lines.
	r := decodeReport(t, dir, []string{"compare", "--json", base, head}, 1)
	if r.Policy.Gate.MaxBaseAge != "7d" {
		t.Fatal("default max age missing")
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"gate", base, head}, dir, &out, &stderr); code != 2 || out.Len() != 0 || len(strings.Split(strings.TrimSpace(stderr.String()), "\n")) != 3 || !strings.Contains(stderr.String(), "min_effect: 0.03") || !strings.Contains(stderr.String(), "--policy") {
		t.Fatalf("missing gate how-to: %d %s %s", code, out.String(), stderr.String())
	}
	writeInput(t, dir, ".unnoise.yaml", `confidence: 0.9
min_effect: 0.1
pass_threshold: 0.6
seed: 42
errors: exclude
report_slices: [category]
gate:
  scorers: [correctness]
  slices: [category]
  on_regression: warn
  max_base_age: 36h
`)
	r = decodeReport(t, dir, []string{"compare", "--json", base, head}, 0)
	if r.Policy.Confidence != .9 || r.Policy.MinEffect != .1 || r.Policy.PassThreshold != .6 || r.Seed != 42 || r.Policy.Errors != "exclude" || r.Policy.Gate.OnRegression != "warn" || r.Policy.Gate.MaxBaseAge != "36h" || r.FamilySize != 5 {
		t.Fatalf("file did not override defaults: %+v", r.Policy)
	}
	// Values equal to defaults still override the file, including zero/empty.
	args := []string{"compare", "--json", "--confidence", ".95", "--min-effect", ".03", "--seed", "0", "--errors", "as_zero", "--slices", "", "--scorers", "", "--max-base-age", "7d", base, head}
	r = decodeReport(t, dir, args, 0)
	if r.Policy.Confidence != .95 || r.Policy.MinEffect != .03 || r.Seed != 0 || r.Policy.Errors != "as_zero" || len(r.Policy.Gate.Slices) != 0 || len(r.Policy.Gate.Scorers) != 0 || r.Policy.Gate.MaxBaseAge != "7d" || r.FamilySize != 1 || r.Policy.Gate.OnRegression != "warn" || r.Policy.PassThreshold != .6 {
		t.Fatalf("explicit flags not applied: %+v", r.Policy)
	}
	// Explicit path wins over discovery, and gate shares compare's flags.
	explicit := writeInput(t, dir, "strict.yaml", "gate: {slices: [category]}\n")
	args = []string{"gate", "--policy", filepath.Base(explicit), "--json", "--seed", "17", base, head}
	r = decodeReport(t, dir, args, 1)
	if r.Seed != 17 || r.Policy.Gate.OnRegression != "fail" {
		t.Fatalf("explicit policy not selected: %+v", r.Policy)
	}
}

func TestGateAndMarkdownOut(t *testing.T) {
	t.Parallel()
	for scenario := 1; scenario <= 2; scenario++ {
		dir := t.TempDir()
		data := "{}\n"
		if scenario == 2 {
			data = "gate: {slices: [category]}\n"
		}
		policy := writeInput(t, dir, "policy.yaml", data)
		markdown := filepath.Join(dir, "comment.md")
		args := demoArgs(scenario, false)
		// The policy supplies the slice choice for gate.
		args = append([]string{"gate", "--policy", policy, "--markdown-out", markdown}, args[len(args)-2:]...)
		got := invoke(t, args, scenario-1)
		want := invoke(t, formatArgs(scenario, "compact"), scenario-1)
		if !bytes.Equal(got, want) {
			t.Fatalf("gate did not default to compact: %s", got)
		}
		md, err := os.ReadFile(markdown)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(md, invoke(t, formatArgs(scenario, "markdown"), scenario-1)) || !bytes.HasPrefix(md, []byte("<!-- unnoise -->\n")) {
			t.Fatalf("markdown file incorrect: %s", md)
		}
	}
	// A clean pass is exactly one compact line.
	dir := t.TempDir()
	policy := writeInput(t, dir, "policy.yaml", "{}")
	base := filepath.Join(demoDir(1), "base.jsonl")
	out := invoke(t, []string{"gate", "--policy", policy, base, base}, 0)
	if string(out) != "unnoise: pass (1 row, family 1)\n" {
		t.Fatalf("clean gate: %s", out)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"gate", "--policy", policy, "--markdown-out", dir, base, base}, ".", &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
		t.Fatalf("markdown write failure lost: %d %s %s", code, stdout.String(), stderr.String())
	}
}

func TestFormatSelectionAndErrors(t *testing.T) {
	t.Parallel()
	for scenario := 1; scenario <= 2; scenario++ {
		for _, format := range []string{"text", "json", "compact", "markdown"} {
			args := formatArgs(scenario, format)
			first, second := invoke(t, args, scenario-1), invoke(t, args, scenario-1)
			if !bytes.Equal(first, second) {
				t.Fatalf("non-deterministic %s", format)
			}
			if format == "text" && !bytes.Equal(first, invoke(t, demoArgs(scenario, false), scenario-1)) || format == "json" && !bytes.Equal(first, invoke(t, demoArgs(scenario, true), scenario-1)) {
				t.Fatalf("format selection differs from shorthand/default: %s", format)
			}
			var stderr bytes.Buffer
			if code := run(args, ".", failingWriter{}, &stderr); code != 2 || !strings.Contains(stderr.String(), "write failed") {
				t.Fatalf("lost %s write failure: %d %s", format, code, stderr.String())
			}
		}
	}
	dir := t.TempDir()
	badPolicy := writeInput(t, dir, "bad.yaml", "gate: {on_regresion: fail}")
	unknownSlice := writeInput(t, dir, "slices.yaml", "report_slices: [categroy]")
	for _, tc := range []struct {
		flags []string
		want  string
	}{
		{[]string{"--format", "bad"}, "format:"},
		{[]string{"--base-created", "yesterday"}, "base-created:"},
		{[]string{"--max-base-age", "-7d"}, "gate.max_base_age:"},
		{[]string{"--policy", filepath.Join(dir, "missing.yaml")}, "missing.yaml"},
		{[]string{"--policy", badPolicy}, "on_regresion"},
		{[]string{"--policy", unknownSlice}, "report_slices:"},
	} {
		args := demoArgs(2, false)
		args = append(append([]string{"compare"}, tc.flags...), args[1:]...)
		var out, stderr bytes.Buffer
		if code := run(args, ".", &out, &stderr); code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("invalid flags %v: %d %s %s", tc.flags, code, out.String(), stderr.String())
		}
	}
}

func TestBaseCreatedAndMetadataEndToEnd(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join(demoDir(1), "base.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	base := writeInput(t, dir, "base.jsonl", strings.ReplaceAll(string(data), `"schema":`, `"model":"model-a","commit":"abc","config_hash":"config-a","schema":`))
	head := writeInput(t, dir, "head.jsonl", strings.ReplaceAll(string(data), `"schema":`, `"model":"model-b","commit":"def","config_hash":"config-b","schema":`))
	for _, tc := range []struct {
		created string
		stale   bool
	}{
		{"", false},
		{time.Now().Add(-time.Hour).Format(time.RFC3339), false},
		{time.Now().Add(-8 * 24 * time.Hour).Format(time.RFC3339), true},
		{time.Now().Add(time.Hour).Format(time.RFC3339), false},
	} {
		flags := []string{}
		if tc.created != "" {
			flags = append(flags, "--base-created", tc.created)
		}
		args := append(append([]string{"compare", "--json"}, flags...), base, head)
		r := decodeReport(t, dir, args, 0)
		if (r.BaseAgeSeconds != nil) != (tc.created != "") || !reflect.DeepEqual(r.BaseMetadata.Models, []string{"model-a"}) || !reflect.DeepEqual(r.HeadMetadata.Commits, []string{"def"}) {
			t.Fatalf("metadata missing: %+v", r)
		}
		for _, format := range []string{"text", "compact", "markdown"} {
			args = append(append([]string{"compare", "--format", format}, flags...), base, head)
			out := string(invoke(t, args, 0))
			if !strings.Contains(out, "model-a") || !strings.Contains(out, "model-b") || strings.Contains(out, "base age:") != (tc.created != "") {
				t.Fatalf("metadata missing in %s: %s", format, out)
			}
		}
		stale, model := false, false
		for _, reason := range r.Exit.Reasons {
			stale = stale || reason.Kind == "stale_base" && reason.Action == "warn"
			model = model || reason.Kind == "model_changed" && reason.Action == "warn"
		}
		if stale != tc.stale || !model {
			t.Fatalf("wrong metadata warnings: %+v", r.Exit)
		}
	}
}
