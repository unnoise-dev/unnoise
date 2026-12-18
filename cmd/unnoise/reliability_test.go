package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"unnoise.dev/internal/reliability"
	"unnoise.dev/schema"
)

func reliabilityDir() string { return filepath.Join("..", "..", "testdata", "reliability") }

func reliabilityData(t *testing.T, command string) []byte {
	t.Helper()
	var rs []schema.Record
	add := func(id, scorer, output string, trial, judgment int, x float64) {
		rs = append(rs, schema.Record{Schema: "unnoise/v1", RunID: command, Suite: "demo", CaseID: id, Scorer: scorer, OutputID: output, Trial: trial, Judgment: judgment, Score: new(x)})
	}
	if command == "flaky" {
		for c, scores := range [][]float64{{0.1, 0.9, 0.2}, {0.8, 0.81, 0.79}, {0.6, 0.9, 0.8}, {0.3, 0.4, 0.35}} {
			for trial, x := range scores {
				add(fmt.Sprintf("case-%d", c), "quality", "", trial, 0, x)
			}
		}
		add("single", "quality", "", 0, 0, 1)
		add("case-1", "quality", "", 3, 0, 1)
		rs[len(rs)-1].Error = "timeout"
	} else {
		for i := range 5 {
			for j := range 3 {
				id, output := fmt.Sprintf("case-%d", i), fmt.Sprintf("output-%d", i)
				add(id, "consistent", output, 0, j, float64(i)/5+float64(j)/100)
				add(id, "noisy", output, 0, j, float64((i+j)%3)/2)
				add(id, "constant", output, 0, j, 0.75)
			}
		}
		add("single", "noisy", "single", 0, 0, 1)
		add("case-0", "noisy", "output-0", 0, 3, 1)
		rs[len(rs)-1].Error = "timeout"
	}
	if err := schema.Validate(rs); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	for _, r := range rs {
		if err := enc.Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	return b.Bytes()
}

func reliabilityGolden(t *testing.T, path string, data []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, want) {
		t.Fatalf("%s differs; review with -update\n%s", path, data)
	}
}

func TestReliabilityGoldens(t *testing.T) {
	t.Parallel()
	if *update {
		if err := os.MkdirAll(reliabilityDir(), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, command := range []string{"flaky", "judge-check"} {
		input := filepath.Join(reliabilityDir(), command+".jsonl")
		reliabilityGolden(t, input, reliabilityData(t, command))
		args := []string{command, "--seed", "42", input}
		jsonOut := invoke(t, []string{command, "--seed", "42", "--json", input}, 0)
		if command == "flaky" {
			var r reliability.FlakyReport
			if err := json.Unmarshal(jsonOut, &r); err != nil {
				t.Fatal(err)
			}
			if len(r.Cases) != 4 || r.Cases[0].CaseID != "case-0" || r.Summaries[0].Flaky != 3 || r.Errors[0].Count != 1 {
				t.Fatalf("flaky story changed: %+v", r)
			}
		} else {
			var r reliability.JudgeReport
			if err := json.Unmarshal(jsonOut, &r); err != nil {
				t.Fatal(err)
			}
			if len(r.Rows) != 3 || r.Rows[0].Status != "reliable" || r.Rows[1].Status != "no_variation" || r.Rows[2].Status != "unreliable" || r.ExitCode != 0 {
				t.Fatalf("judge story changed: %+v", r)
			}
		}
		// Story assertions precede updates, so a golden cannot bless a broken
		// detector just because its output remains well-formed.
		reliabilityGolden(t, filepath.Join(reliabilityDir(), command+".txt"), invoke(t, args, 0))
		reliabilityGolden(t, filepath.Join(reliabilityDir(), command+".json"), jsonOut)
		if !bytes.Equal(jsonOut, invoke(t, []string{command, "--seed", "42", "--json", input}, 0)) {
			t.Fatal("non-deterministic CLI JSON")
		}
	}
}

func TestReliabilityExitTwo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	single := writeInput(t, dir, "single.jsonl", `{"schema":"unnoise/v1","run_id":"r","suite":"s","case_id":"c","scorer":"q","score":1}`+"\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"flaky", single}, "distinct trial"},
		{[]string{"judge-check", single}, "shared output_id"},
		{[]string{"flaky"}, "requires at least one"},
		{[]string{"judge-check"}, "requires at least one"},
		{[]string{"flaky", "--top", "0", single}, "top:"},
		{[]string{"flaky", "--min-sd", "NaN", single}, "min-sd:"},
		{[]string{"flaky", "--min-sd", "-1", single}, "min-sd:"},
		{[]string{"flaky", "--errors", "oops", single}, "errors:"},
		{[]string{"judge-check", "--errors", "exclude", single}, "flag provided"},
		{[]string{"judge-check", "--top", "2", single}, "flag provided"},
		{[]string{"judge-check", "--policy", filepath.Join(dir, "missing"), single}, "policy"},
		{[]string{"flaky", filepath.Join(dir, "missing")}, "missing"},
	} {
		var out, stderr bytes.Buffer
		if code := run(tc.args, ".", &out, &stderr); code != 2 || out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("%v: %d %s %s", tc.args, code, out.String(), stderr.String())
		}
	}
	for _, command := range []string{"flaky", "judge-check"} {
		help := invoke(t, []string{command, "-h"}, 0)
		if !bytes.Contains(help, []byte("--")) && !bytes.Contains(help, []byte("-run")) {
			t.Fatal("missing flags")
		}
	}
}

func TestReliabilityRunSelectionAndInputs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, command := range []string{"flaky", "judge-check"} {
		data := reliabilityData(t, command)
		multi := append(bytes.Clone(data), bytes.ReplaceAll(data, []byte(`"run_id":"`+command+`"`), []byte(`"run_id":"other"`))...)
		path := writeInput(t, dir, command+".jsonl", string(multi))
		var out, stderr bytes.Buffer
		if code := run([]string{command, path}, ".", &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "--run") || strings.Contains(stderr.String(), "--base-run") {
			t.Fatalf("%d %s", code, stderr.String())
		}
		selected := invoke(t, []string{command, "--run", command, "--json", path}, 0)
		one := writeInput(t, dir, command+"-one.jsonl", string(data))
		if !bytes.Equal(selected, invoke(t, []string{command, "--json", one}, 0)) {
			t.Fatal("run selection changed output")
		}
		out.Reset()
		stderr.Reset()
		if code := run([]string{command, "--run", "absent", path}, ".", &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "available run ids") {
			t.Fatal("missing unknown run explanation")
		}
		splitDir := filepath.Join(dir, command)
		if err := os.Mkdir(splitDir, 0755); err != nil {
			t.Fatal(err)
		}
		lines := bytes.SplitAfter(data, []byte("\n"))
		n := len(lines) / 2
		a := writeInput(t, splitDir, "a.jsonl", string(bytes.Join(lines[:n], nil)))
		b := writeInput(t, splitDir, "b.ndjson", string(bytes.Join(lines[n:], nil)))
		if !bytes.Equal(selected, invoke(t, []string{command, "--json", a, b}, 0)) || !bytes.Equal(selected, invoke(t, []string{command, "--json", splitDir}, 0)) {
			t.Fatal("split or directory changed output")
		}
		for _, jsonFlag := range []bool{false, true} {
			args := []string{command}
			if jsonFlag {
				args = append(args, "--json")
			}
			args = append(args, one)
			stderr.Reset()
			if code := run(args, ".", failingWriter{}, &stderr); code != 2 || !strings.Contains(stderr.String(), "write failed") {
				t.Fatalf("lost writer error: %d %s", code, stderr.String())
			}
		}
	}
}

func TestReliabilityPolicyAndFlags(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	flaky := filepath.Base(writeInput(t, dir, "flaky.jsonl", string(reliabilityData(t, "flaky"))))
	judge := filepath.Base(writeInput(t, dir, "judge.jsonl", string(reliabilityData(t, "judge-check"))))
	invokeIn(t, dir, []string{"judge-check", judge}, 0)
	writeInput(t, dir, ".unnoise.yaml", "seed: 9\nerrors: exclude\nconfidence: 0.8\npass_threshold: 0.95\ngate: {scorers: [noisy], on_regression: warn}\n")
	var j reliability.JudgeReport
	if err := json.Unmarshal(invokeIn(t, dir, []string{"judge-check", "--json", judge}, 1), &j); err != nil {
		t.Fatal(err)
	}
	if j.Seed != 9 || j.ErrorsMode != "exclude" || j.Confidence != 0.95 || !j.Rows[2].Gated || j.Rows[0].Gated {
		t.Fatalf("policy not applied: %+v", j)
	}
	var f reliability.FlakyReport
	if err := json.Unmarshal(invokeIn(t, dir, []string{"flaky", "--json", "--top", "1", "--min-sd", "1", flaky}, 0), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) != 1 || f.Seed != 9 || f.MinSD != 1 || f.ErrorsMode != "exclude" || f.Summaries[0].Cases != 4 || f.Summaries[0].Flaky != 0 || f.PassThreshold != 0.95 {
		t.Fatalf("flags or policy not applied: %+v", f)
	}
	if err := json.Unmarshal(invokeIn(t, dir, []string{"judge-check", "--json", "--seed", "0", judge}, 1), &j); err != nil {
		t.Fatal(err)
	}
	if j.Seed != 0 || j.ErrorsMode != "exclude" {
		t.Fatal("explicit defaults lost")
	}
	// A loaded policy with no named gating scorers never gates every scorer.
	other := writeInput(t, dir, "other.yaml", "{}")
	invokeIn(t, dir, []string{"judge-check", "--policy", other, judge}, 0)
	bad := writeInput(t, dir, "bad.yaml", "gate: {scorers: [typo]}")
	var out, stderr bytes.Buffer
	if code := run([]string{"judge-check", "--policy", bad, judge}, dir, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), "available") {
		t.Fatalf("unknown scorer: %d %s", code, stderr.String())
	}
}

// TestRealRun pins both commands on the committed Haiku run (examples/realrun).
func TestRealRun(t *testing.T) {
	t.Parallel()
	dir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "realrun"))
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "run.jsonl")
	for _, command := range []string{"flaky", "judge-check"} {
		reliabilityGolden(t, filepath.Join(dir, command+".txt"), invoke(t, []string{command, input}, 0))
	}
}
