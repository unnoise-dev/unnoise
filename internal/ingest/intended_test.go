package ingest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const start = `{"v":1,"type":"run:start","runId":"r"}` + "\n"
const stop = `{"v":1,"type":"run:end","status":"passed"}` + "\n"

func end(id, status, metrics string) string {
	return fmt.Sprintf(`{"v":1,"type":"intent:end","id":%q,"status":%q,"final":true,"durationMs":12,"tags":["category:refunds"],"metrics":%s}`, id, status, metrics) + "\n"
}

func TestDirectory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, data := range map[string]string{"z.ndjson": strings.ReplaceAll(line, `"c"`, `"z"`), "a.jsonl": line, "ignored.txt": "bad"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.jsonl"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := Read([]string{dir}, "")
	if err != nil || len(r.Records) != 2 || r.Records[0].CaseID != "c" || r.Records[1].CaseID != "z" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := Read([]string{t.TempDir()}, ""); err == nil {
		t.Fatal("accepted empty directory")
	}
}

func TestIntendedMapping(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"passed", "flaky", "failed"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			stream := "\n  \n" + start + `{"v":1,"type":"step:end","status":"failed"}` + "\n" + end("case", status, `{"score.correctness":0.7,"score.safety":0,"cost_usd":0.01,"tokens":42,"latencyMs":999}`) + stop
			r, err := Read([]string{file(t, stream)}, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Records) != 3 {
				t.Fatalf("%+v", r)
			}
			for _, rec := range r.Records {
				if rec.RunID != "r" || rec.Suite != "intended" || rec.CaseID != "case" || rec.Trial != 0 || rec.OutputID != "case/0" || rec.Tags[0] != "category:refunds" || *rec.CostUSD != .01 || *rec.Tokens != 42 || *rec.LatencyMS != 12 {
					t.Fatalf("%+v", rec)
				}
			}
			if *r.Records[0].Pass != (status != "failed") || *r.Records[1].Score != .7 || r.Records[1].Scorer != "correctness" || *r.Records[2].Score != 0 {
				t.Fatalf("%+v", r.Records)
			}
		})
	}
}

func TestIntendedFinalAndSkipped(t *testing.T) {
	t.Parallel()
	stream := start + strings.Replace(end("retry", "failed", `{"score.old":9}`), `"final":true`, `"final":false`, 1)
	for _, status := range []string{"skipped", "todo", "blocked"} {
		stream += end(status, status, `{"score.unused":2}`)
	}
	stream += end("retry", "passed", `{}`) + stop
	r, err := Read([]string{file(t, stream)}, "")
	if err != nil || len(r.Records) != 1 || !*r.Records[0].Pass {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestIntendedCrashes(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"timeout", "crashed"} {
		stream := start + end("broken", status, `{}`) + end("healthy", "passed", `{"score.correctness":1,"score.safety":0.5}`) + stop
		r, err := Read([]string{file(t, stream)}, "")
		if err != nil || len(r.Records) != 6 {
			t.Fatalf("%+v %v", r, err)
		}
		for _, rec := range r.Records[:3] {
			if rec.Error != status || rec.Score != nil || rec.Pass != nil || rec.CaseID != "broken" {
				t.Fatalf("%+v", rec)
			}
		}
	}
}

func TestIntendedRunsAndErrors(t *testing.T) {
	t.Parallel()
	stream := start + end("a", "passed", `{"score.old":1}`) + stop + strings.ReplaceAll(start, `"r"`, `"s"`) + end("b", "crashed", `{}`) + stop
	path := file(t, stream)
	if _, err := Read([]string{path}, ""); err == nil || !strings.Contains(err.Error(), "r, s") {
		t.Fatal(err)
	}
	r, err := Read([]string{path}, "s")
	if err != nil || len(r.Records) != 1 || r.Records[0].Scorer != "pass" {
		t.Fatalf("%+v %v", r, err)
	}
	for _, body := range []string{
		end("bad", "passed", `{"score.correctness":1.1}`),
		end("bad", "passed", `{"score.correctness":-0.1}`),
		end("bad", "crashed", `{"score.correctness":1.1}`),
		end("bad", "passed", `{}`) + end("bad", "passed", `{}`),
		end("bad", "passed", `{"score.":0.5}`),
		end("bad", "unknown", `{}`),
		end("bad", "passed", `{"score.pass":0.5}`),
		strings.Replace(end("bad", "passed", `{}`), `"v":1`, `"v":2`, 1),
	} {
		p := file(t, start+body+stop)
		if _, err := Read([]string{p}, ""); err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "bad") {
			t.Fatalf("%v", err)
		}
	}
	if _, err := Read([]string{file(t, start+"{\n")}, ""); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatal(err)
	}
}

func TestIntendedEmptyRunBoundary(t *testing.T) {
	t.Parallel()
	stream := start + end("skipped", "skipped", `{}`) + stop + strings.ReplaceAll(start, `"r"`, `"s"`) + end("case", "passed", `{}`) + stop
	path := file(t, stream)
	if _, err := Read([]string{path}, ""); err == nil || !strings.Contains(err.Error(), "r, s") {
		t.Fatal(err)
	}
	r, err := Read([]string{path}, "r")
	if err != nil || r.ID != "r" || len(r.Records) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestIntendedTruncated(t *testing.T) {
	t.Parallel()
	retry := strings.Replace(end("b", "failed", `{}`), `"final":true`, `"final":false`, 1)
	for name, stream := range map[string]string{
		"no run:end":       start + end("a", "passed", `{}`),
		"unfinished retry": start + end("a", "passed", `{}`) + retry + stop,
		"unfinished start": start + `{"v":1,"type":"intent:start","id":"b","attempt":1}` + "\n" + stop,
	} {
		if _, err := Read([]string{file(t, stream)}, ""); err == nil || !strings.Contains(err.Error(), "truncated") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNativeRecordWithIntendedLikeFields(t *testing.T) {
	t.Parallel()
	native := `{"schema":"unnoise/v1","run_id":"native","suite":"s","case_id":"c","scorer":"q","score":1,"v":1,"type":"run:start","runId":"r"}` + "\n"
	r, err := Read([]string{file(t, native)}, "")
	if err != nil || len(r.Records) != 1 || r.Records[0].RunID != "native" {
		t.Fatalf("%+v %v", r, err)
	}
}
