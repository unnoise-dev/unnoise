package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPromptfooCLI(t *testing.T) {
	t.Parallel()
	const dir = "../../testdata/promptfoo/"
	const policy = "../../examples/promptfoo/policy.yaml"
	for _, tc := range []struct {
		name           string
		args           []string
		code           int
		stdout, stderr string
		json           bool
	}{
		{name: "refunds regression fails", args: []string{"gate", "--policy", policy, dir + "base.json", dir + "head.json"}, code: 1, stdout: "category=refunds"},
		{name: "same run passes", args: []string{"gate", "--policy", policy, dir + "base.json", dir + "base.json"}, code: 0},
		{name: "two prompts in one file", args: []string{"compare", "--json", "--base-run", "fake#1", "--head-run", "fake#2", dir + "edges.json", dir + "edges.json"}, stderr: `warning: ../../testdata/promptfoo/edges.json: metric "count"`, json: true},
		{name: "flaky", args: []string{"flaky", "--json", "--run", "fake#1", dir + "edges.json"}, stderr: "warning: ", json: true},
		{name: "ingest", args: []string{"ingest", dir + "edges.jsonl"}, stdout: `"run_id":"fake#2"`, stderr: "warning: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			if code := run(tc.args, ".", &stdout, &stderr); code != tc.code {
				t.Fatalf("code=%d\n%s\n%s", code, &stdout, &stderr)
			}
			if !strings.Contains(stdout.String(), tc.stdout) || !strings.Contains(stderr.String(), tc.stderr) {
				t.Fatalf("stdout: %s\nstderr: %s", &stdout, &stderr)
			}
			// The same file on both sides warns once, not twice.
			if strings.Count(stderr.String(), "warning: ") > 1 {
				t.Fatalf("repeated warning: %s", &stderr)
			}
			if tc.json && !json.Valid(stdout.Bytes()) {
				t.Fatalf("warnings must stay out of stdout: %s", &stdout)
			}
		})
	}
}
