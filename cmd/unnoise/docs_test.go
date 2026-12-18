package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"unnoise.dev/internal/ingest"
)

// docBlock matches a one-line shell block running unnoise, then an output
// marker, then the text block holding exactly what that command prints.
var docBlock = regexp.MustCompile("(?s)```sh\n(unnoise [^\n]*)\n```\n<!-- output \\(exit (\\d)\\) -->\n```text\n(.*?)```")

// TestDocsOutput runs every documented command from examples/quickstart and
// checks the printed output and exit code, so the docs cannot drift from the
// tool. go test -update rewrites the blocks.
func TestDocsOutput(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	docs, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	docs = append(docs, filepath.Join(root, "README.md"))
	dir := filepath.Join(root, "examples", "quickstart")
	total := 0
	for _, doc := range docs {
		data, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		changed := false
		out := docBlock.ReplaceAllFunc(data, func(block []byte) []byte {
			m := docBlock.FindSubmatch(block)
			total++
			args := strings.Fields(string(m[1]))[1:]
			var stdout, stderr bytes.Buffer
			code := run(args, dir, &stdout, &stderr)
			got := stdout.String() + stderr.String()
			wantCode, _ := strconv.Atoi(string(m[2]))
			if code == wantCode && got == string(m[3]) {
				return block
			}
			if !*update {
				t.Errorf("%s: %s: exit %d, want %d; output:\n%s\nwant:\n%s", filepath.Base(doc), m[1], code, wantCode, got, m[3])
				return block
			}
			changed = true
			return fmt.Appendf(nil, "```sh\n%s\n```\n<!-- output (exit %d) -->\n```text\n%s```", m[1], code, got)
		})
		if changed {
			if err := os.WriteFile(doc, out, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if total == 0 {
		t.Fatal("no documented commands found")
	}
}

// TestQuickstartData keeps the shipped sample files identical to the demo data.
func TestQuickstartData(t *testing.T) {
	t.Parallel()
	for dir, scenario := range map[string]string{"noise": "scenario1", "regression": "scenario2"} {
		for _, side := range []string{"base.jsonl", "head.jsonl"} {
			a, errA := os.ReadFile(filepath.Join("..", "..", "examples", "quickstart", dir, side))
			b, errB := os.ReadFile(filepath.Join("..", "..", "testdata", "demo", scenario, side))
			if errA != nil || errB != nil || !bytes.Equal(a, b) {
				t.Errorf("examples/quickstart/%s/%s differs from testdata/demo/%s (%v %v)", dir, side, scenario, errA, errB)
			}
		}
	}
}

// TestReadmeFixedGateNumbers checks the averages the README quotes for the
// fixed-threshold gate against the sample data.
func TestReadmeFixedGateNumbers(t *testing.T) {
	t.Parallel()
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	mean := func(path, tag string) string {
		run, err := ingest.Read([]string{filepath.Join("..", "..", "examples", "quickstart", path)}, "")
		if err != nil {
			t.Fatal(err)
		}
		sums, counts := map[string]float64{}, map[string]float64{}
		for _, r := range run.Records {
			if tag != "" && !slices.Contains(r.Tags, tag) {
				continue
			}
			if r.Score != nil && r.Error == "" {
				sums[r.CaseID] += *r.Score
			}
			counts[r.CaseID]++
		}
		total := 0.0
		for id := range counts {
			total += sums[id] / counts[id]
		}
		return fmt.Sprintf("%.3f", total/float64(len(counts)))
	}
	for _, want := range []string{
		"from " + mean("noise/base.jsonl", "") + " to " + mean("noise/head.jsonl", ""),
		"from " + mean("regression/base.jsonl", "") + " to " + mean("regression/head.jsonl", ""),
		"from " + mean("regression/base.jsonl", "category:refunds") + " to " + mean("regression/head.jsonl", "category:refunds"),
	} {
		if !bytes.Contains(readme, []byte(want)) {
			t.Errorf("README does not say %q", want)
		}
	}
}

// TestNoCaseCollisions fails when two tracked paths differ only by case. On
// macOS and Windows they are the same file, so writing one silently replaces
// the other (docs/plan.md once overwrote docs/PLAN.md this way).
func TestNoCaseCollisions(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == ".cache" || d.Name() == "dist") {
			return filepath.SkipDir
		}
		key := strings.ToLower(path)
		if other, ok := seen[key]; ok && other != path {
			t.Errorf("%s and %s differ only by case", other, path)
		}
		seen[key] = path
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
