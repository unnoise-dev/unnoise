package ingest

import (
	"fmt"
	"maps"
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

// outcomes maps "title/trial/scorer" to pass, fail, a score, or the error.
func outcomes(t *testing.T, path string) map[string]string {
	t.Helper()
	r, err := Read([]string{path}, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, rec := range r.Records {
		_, title, _ := strings.Cut(rec.CaseID, "::")
		v := rec.Error
		switch {
		case rec.Pass != nil && *rec.Pass:
			v = "pass"
		case rec.Pass != nil:
			v = "fail"
		case rec.Score != nil:
			v = fmt.Sprint(*rec.Score)
		}
		got[fmt.Sprintf("%s/%d/%s", title, rec.Trial, rec.Scorer)] = v
	}
	return got
}

// The streams are real output of --repeat 3: "repeat-marked" and "repeat-skip"
// from an Intended that names the repeat count and each attempt's own status,
// the rest from 0.1.3, which does not. The final event's status covers all
// repeats, so each trial must get its own outcome.
func TestIntendedRepeats(t *testing.T) {
	t.Parallel()
	const apiErr = "when step failed: API 500"
	const timedOut = "timeout: intent timed out after 100ms"
	want := map[string]string{
		"mixed/0/pass": "pass", "mixed/1/pass": "fail", "mixed/2/pass": "pass",
		"mixed/0/q": "0.1", "mixed/1/q": "0.2", "mixed/2/q": "0.3",
		"api/0/pass": "pass", "api/1/pass": apiErr, "api/2/pass": "pass",
		"api/0/q": "1", "api/1/q": apiErr, "api/2/q": "1",
		"last fails/0/pass": "pass", "last fails/1/pass": "pass", "last fails/2/pass": "fail",
		"steady/0/pass": "pass", "steady/1/pass": "pass", "steady/2/pass": "pass",
	}
	for name, want := range map[string]map[string]string{
		"repeat":           want,
		"repeat-pass-rate": want,
		"repeat-marked": {
			"last passes/0/pass": "pass", "last passes/1/pass": "fail", "last passes/2/pass": "pass",
			"last passes/0/q": "0.1", "last passes/1/q": "0.2", "last passes/2/q": "0.3",
			"setup breaks/0/pass": "pass", "setup breaks/1/pass": "given step failed: no database", "setup breaks/2/pass": "pass",
			"setup breaks/1/q":        "given step failed: no database",
			"fails then skips/0/pass": "fail", "fails then skips/1/pass": "fail",
			"last times out/0/pass": "pass", "last times out/1/pass": "pass", "last times out/2/pass": timedOut,
			"last times out/2/q": timedOut,
		},
		"repeat-skip":  {"fails then skips/0/pass": "fail", "fails then skips/1/pass": "fail"},
		"repeat-crash": {"dies/0/pass": "pass", "dies/1/pass": "crashed: worker exited unexpectedly (code 3)"},
	} {
		if got := outcomes(t, filepath.Join("..", "..", "testdata", "intended", name+".ndjson")); !maps.Equal(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", name, got, want)
		}
	}
}

func TestIntendedWhenStep(t *testing.T) {
	t.Parallel()
	step := func(kind, status string) string {
		return fmt.Sprintf(`{"v":1,"type":"step:end","id":"f::c","kind":%q,"status":%q,"error":{"message":"boom"}}`, kind, status) + "\n"
	}
	begin := `{"v":1,"type":"intent:start","id":"f::c"}` + "\n"
	retry := func(s string) string { return strings.Replace(s, `"final":true`, `"final":false`, 1) }
	for name, tc := range map[string]struct{ body, want string }{
		"when":  {begin + step("when", "failed") + end("f::c", "failed", `{}`), "when step failed: boom"},
		"given": {begin + step("given", "failed") + end("f::c", "failed", `{}`), "given step failed: boom"},
		"then":  {begin + step("when", "passed") + step("then", "failed") + end("f::c", "failed", `{}`), "fail"},
		// A retry replaces the attempt before it: one trial, judged on its own steps.
		"retry passes": {begin + step("when", "failed") + retry(end("f::c", "failed", `{}`)) + begin + step("when", "passed") + end("f::c", "flaky", `{}`), "pass"},
		"retry fails":  {begin + step("then", "failed") + retry(end("f::c", "failed", `{}`)) + begin + step("when", "failed") + end("f::c", "failed", `{}`), "when step failed: boom"},
	} {
		if got := outcomes(t, file(t, start+tc.body+stop)); len(got) != 1 || got["c/0/pass"] != tc.want {
			t.Errorf("%s: %v, want %q", name, got, tc.want)
		}
	}
}
