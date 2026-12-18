package emit_test

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"unnoise.dev/emit"
	"unnoise.dev/schema"
)

func TestEmitterProcess(t *testing.T) {
	t.Parallel()
	mode := os.Getenv("UNNOISE_EMIT_TEST")
	if mode == "" {
		return
	}
	switch mode {
	case "noop":
		emit.Record(t, emit.Result{Score: math.NaN()})
	case "score":
		emit.Record(t, emit.Result{Scorer: "q", Score: 2})
	case "scorer":
		emit.Record(t, emit.Result{Score: 1})
	case "resource":
		emit.Record(t, emit.Result{Scorer: "q", Tokens: new(math.Inf(1))})
	case "trial":
		emit.Record(t, emit.Result{Scorer: "q", Trial: -1})
	case "retry":
		path := filepath.Join(os.Getenv("UNNOISE_OUT"), fmt.Sprintf("toy_eval-%d.jsonl", os.Getpid()))
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			emit.Record(t, emit.Result{CaseID: "retry", Scorer: "q", Score: .5})
			emit.Record(t, emit.Result{CaseID: "append", Scorer: "q", Score: 1})
		})
		emit.Record(t, emit.Result{Scorer: "q", Score: 0})
	case "defaults":
		t.Run("case/nested", func(t *testing.T) {
			t.Parallel()
			emit.Record(t, emit.Result{Scorer: "q", Score: .75})
		})
		emit.Record(t, emit.Result{Scorer: "top", Score: 1})
	case "fields":
		emit.Record(t, emit.Result{Suite: "s", CaseID: "c", Trial: 2, OutputID: "o", Scorer: "q", Score: .5, Pass: new(true), Tags: []string{"category:refunds"}, CostUSD: new(.01), LatencyMS: new(3.0), Tokens: new(42.0), Model: "m", ConfigHash: "cfg", Commit: "abc"})
		emit.Record(t, emit.Result{Suite: "s", CaseID: "err", Scorer: "q", Error: "crashed", Score: math.NaN()})
	case "parallel":
		for i := range 100 {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				emit.Record(t, emit.Result{Scorer: "q", Score: 1, Tags: []string{strings.Repeat("x", 10000)}})
			})
		}
	}
}

func process(t *testing.T, mode, runID string) ([]schema.Record, []string, string, error) {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestEmitterProcess$", "-test.count=1")
	cmd.Args[0] = "toy eval.test"
	cmd.Env = append(os.Environ(), "UNNOISE_EMIT_TEST="+mode, "UNNOISE_RUN_ID="+runID, "UNNOISE_OUT="+dir)
	if mode == "noop" {
		cmd.Env = append(cmd.Env, "UNNOISE_OUT=")
	}
	out, err := cmd.CombinedOutput()
	files, globErr := filepath.Glob(filepath.Join(dir, "*"))
	if globErr != nil {
		t.Fatal(globErr)
	}
	var records []schema.Record
	for _, path := range files {
		f, openErr := os.Open(path)
		if openErr != nil {
			t.Fatal(openErr)
		}
		rs, decodeErr := schema.Decode(f)
		f.Close()
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		records = append(records, rs...)
	}
	return records, files, string(out), err
}

func TestDefaults(t *testing.T) {
	t.Parallel()
	rs, files, out, err := process(t, "defaults", "")
	if err != nil || len(rs) != 2 || len(files) != 1 {
		t.Fatalf("%v %s: %v", err, out, files)
	}
	if !strings.HasPrefix(filepath.Base(files[0]), "toy_eval-") {
		t.Fatal(files)
	}
	slices.SortFunc(rs, func(a, b schema.Record) int { return strings.Compare(a.Scorer, b.Scorer) })
	if rs[0].RunID != "go-test" || rs[0].Suite != "TestEmitterProcess" || rs[0].CaseID != "case/nested" || rs[0].Trial != 0 || rs[0].OutputID != "case/nested/0" || *rs[0].Score != .75 || rs[1].CaseID != "TestEmitterProcess" {
		t.Fatalf("%+v", rs)
	}
}

func TestFields(t *testing.T) {
	t.Parallel()
	rs, _, out, err := process(t, "fields", "custom")
	if err != nil || len(rs) != 2 {
		t.Fatalf("%v %s", err, out)
	}
	r := rs[0]
	if r.RunID != "custom" || r.Suite != "s" || r.CaseID != "c" || r.Trial != 2 || r.OutputID != "o" || *r.Score != .5 || !*r.Pass || *r.CostUSD != .01 || *r.LatencyMS != 3 || *r.Tokens != 42 || r.Model != "m" || r.ConfigHash != "cfg" || r.Commit != "abc" || r.Tags[0] != "category:refunds" {
		t.Fatalf("%+v", r)
	}
	if rs[1].Score != nil || rs[1].Error != "crashed" {
		t.Fatalf("%+v", rs[1])
	}
}

func TestNoopAndInvalid(t *testing.T) {
	t.Parallel()
	rs, files, out, err := process(t, "noop", "")
	if err != nil || len(rs) != 0 || len(files) != 0 {
		t.Fatalf("%v %s %v", err, out, files)
	}
	for _, field := range []string{"score", "scorer", "resource", "trial"} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			_, files, out, err := process(t, field, "")
			if err == nil || !strings.Contains(out, "emit:") || len(files) != 0 {
				t.Fatalf("%v %s %v", err, out, files)
			}
		})
	}
}

func TestParallel(t *testing.T) {
	t.Parallel()
	rs, files, out, err := process(t, "parallel", "parallel")
	if err != nil || len(rs) != 100 || len(files) != 1 {
		t.Fatalf("%v %s: %d records %v", err, out, len(rs), files)
	}
	if err := schema.Validate(rs); err != nil {
		t.Fatal(err)
	}
}

func TestRetryOpenAndAppend(t *testing.T) {
	t.Parallel()
	rs, files, out, err := process(t, "retry", "")
	if err == nil || !strings.Contains(out, "emit:") || len(rs) != 2 || len(files) != 1 {
		t.Fatalf("%v %s: %v, records: %+v", err, out, files, rs)
	}
	if rs[0].CaseID != "retry" || *rs[0].Score != .5 || rs[1].CaseID != "append" || *rs[1].Score != 1 {
		t.Fatalf("retry or append lost: %+v", rs)
	}
}
