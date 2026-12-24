package ingest

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"unnoise.dev/schema"
)

const promptfooDir = "../../testdata/promptfoo/"

func find(t *testing.T, rs []schema.Record, caseID, scorer string, trial int) schema.Record {
	t.Helper()
	for _, r := range rs {
		if strings.Contains(r.CaseID, caseID) && r.Scorer == scorer && r.Trial == trial {
			return r
		}
	}
	t.Fatalf("no record for %s/%s/%d in %+v", caseID, scorer, trial, rs)
	return schema.Record{}
}

// edges is real promptfoo output: 2 prompts, 3 tests, 2 repeats, an API error,
// and a metric worth 7.
func TestPromptfooRealOutput(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"edges.json", "edges.jsonl"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := Read([]string{promptfooDir + name}, "")
			if err == nil || !strings.Contains(err.Error(), "fake#1, fake#2") {
				t.Fatalf("want both columns listed, got %v", err)
			}
			run, err := Read([]string{promptfooDir + name}, "fake#2")
			if err != nil {
				t.Fatal(err)
			}
			// capital: pass, correctness, tone; Rome and boom: pass, correctness. Two trials each.
			if len(run.Records) != 14 {
				t.Fatalf("got %d records: %+v", len(run.Records), run.Records)
			}
			tone := find(t, run.Records, "capital", "tone", 1)
			if tone.CaseID != `capital {"q":"Paris?"}` || *tone.Score != .7 || tone.Model != "fake" || tone.Suite != "promptfoo" {
				t.Fatalf("unexpected record: %+v", tone)
			}
			if !slices.Equal(tone.Tags, []string{"category:geo", "category:eu", "n:3"}) {
				t.Fatalf("tags: %q", tone.Tags)
			}
			if *tone.CostUSD != .001 || *tone.Tokens != 12 || tone.LatencyMS == nil || tone.ConfigHash == "" {
				t.Fatalf("resources: %+v", tone)
			}
			if r := find(t, run.Records, "Rome?", "pass", 0); r.CaseID != `{"q":"Rome?"}` || *r.Score != 0 || r.Error != "" {
				t.Fatalf("a failed assertion is a zero, not an error: %+v", r)
			}
			// The nested assertion declares correctness, though the errored rows never scored it.
			for _, scorer := range []string{"pass", "correctness"} {
				if r := find(t, run.Records, "boom", scorer, 0); r.Score != nil || !strings.Contains(r.Error, "simulated API error") {
					t.Fatalf("want an error record: %+v", r)
				}
			}
			if len(run.Warnings) != 1 || !strings.Contains(run.Warnings[0], `"count"`) || !strings.Contains(run.Warnings[0], name) {
				t.Fatalf("warnings: %q", run.Warnings)
			}
		})
	}
}

func TestPromptfooPairsAcrossRuns(t *testing.T) {
	t.Parallel()
	ids := func(name string) []string {
		run, err := Read([]string{promptfooDir + name}, "")
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, r := range run.Records {
			ids = append(ids, r.CaseID+"/"+r.Scorer)
		}
		slices.Sort(ids)
		return ids
	}
	base, head := ids("base.json"), ids("head.json")
	if len(base) != 72 || !slices.Equal(base, head) {
		t.Fatalf("%d base and %d head records do not pair", len(base), len(head))
	}
}

// row builds one JSONL result; extra replaces or adds top-level fields.
func row(description, vars string, repeat int, extra string) string {
	if extra != "" {
		extra = "," + extra
	}
	return fmt.Sprintf(`{"promptIdx":0,"testIdx":0,"repeatIndex":%d,"failureReason":0,"success":true,"provider":{"id":"p"},"vars":%s,"testCase":{"description":%q}%s}`, repeat, vars, description, extra)
}

func TestPromptfooRules(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", 300)
	for _, tc := range []struct {
		name, input, wantErr string
		check                func(*testing.T, Run)
	}{
		{name: "same test twice", input: row("d", `{"q":1}`, 0, "") + "\n" + row("d", `{"q":1}`, 0, ""), wantErr: "give each test its own description"},
		{name: "description tells them apart", input: row("a", `{"q":1}`, 0, "") + "\n" + row("b", `{"q":1}`, 0, ""), check: func(t *testing.T, r Run) {
			if len(r.Records) != 2 {
				t.Fatalf("%+v", r.Records)
			}
		}},
		{name: "variable order is irrelevant", input: row("", `{"b":1,"a":2}`, 0, "") + "\n" + row("", `{"a":2,"b":1}`, 1, ""), check: func(t *testing.T, r Run) {
			if r.Records[0].CaseID != r.Records[1].CaseID {
				t.Fatalf("%+v", r.Records)
			}
		}},
		{name: "big numbers stay distinct", input: row("", `{"id":9007199254740993}`, 0, "") + "\n" + row("", `{"id":9007199254740992}`, 0, ""), check: func(t *testing.T, r Run) {
			if r.Records[0].CaseID == r.Records[1].CaseID {
				t.Fatalf("%+v", r.Records)
			}
		}},
		{name: "long variables are shortened but distinct", input: row("", `{"q":"`+long+`1"}`, 0, "") + "\n" + row("", `{"q":"`+long+`2"}`, 0, ""), check: func(t *testing.T, r Run) {
			a, b := r.Records[0].CaseID, r.Records[1].CaseID
			if a == b || len([]rune(a)) > 100 || strings.ContainsRune(a, '\uFFFD') {
				t.Fatalf("%q %q", a, b)
			}
		}},
		{name: "one test without identity", input: row("", `{}`, 0, ""), check: func(t *testing.T, r Run) {
			if r.Records[0].CaseID != "(no variables)" {
				t.Fatalf("%+v", r.Records)
			}
		}},
		{name: "two tests without identity", input: row("", `{}`, 0, "") + "\n" + row("", `{}`, 0, ""), wantErr: "give each test its own description"},
		// JSON.stringify of what promptfoo's Node API returns.
		{name: "Node API summary", input: `{"version":3,"results":[` + row("d", `{}`, 0, "") + `],"stats":{}}`, check: func(t *testing.T, r Run) {
			if len(r.Records) != 1 || r.ID != "p#1" {
				t.Fatalf("%+v", r)
			}
		}},
		{name: "another tool's results array", input: `{"results":[{"name":"x"}]}`, wantErr: "schema"},
		{name: "reserved metric", input: row("d", `{}`, 0, `"namedScores":{"pass":1}`), wantErr: `metric "pass" is reserved`},
		{name: "null metric", input: row("d", `{}`, 0, `"namedScores":{"m":null}`), check: func(t *testing.T, r Run) {
			if len(r.Records) != 1 || len(r.Warnings) != 1 {
				t.Fatalf("%+v", r)
			}
		}},
		{name: "old output", input: strings.ReplaceAll(row("d", `{}`, 0, ""), `"failureReason":0,`, ""), wantErr: "promptfoo 0.121 or newer"},
		{name: "no --repeat", input: strings.ReplaceAll(row("d", `{}`, 0, ""), `"repeatIndex":0,`, ""), check: func(t *testing.T, r Run) {
			if r.Records[0].Trial != 0 {
				t.Fatalf("%+v", r.Records)
			}
		}},
		{name: "error without a message", input: row("d", `{}`, 0, `"failureReason":2`), check: func(t *testing.T, r Run) {
			if r.Records[0].Error == "" || r.Records[0].Pass != nil {
				t.Fatalf("%+v", r.Records)
			}
		}},
		{name: "cut off line", input: row("d", `{}`, 0, "") + "\n" + `{"promptIdx":0,`, wantErr: "line 2"},
		{name: "no results", input: `{"results":{"results":[]}}`, wantErr: "no promptfoo results"},
		{name: "native record with a results field", input: strings.Replace(line, `"custom"`, `"results":{"results":[]},"custom"`, 1), check: func(t *testing.T, r Run) {
			if r.ID != "a" {
				t.Fatalf("%+v", r)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, err := Read([]string{file(t, tc.input)}, "")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tc.check(t, r)
		})
	}
}

func TestPromptfooTruncatedJSON(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(promptfooDir + "edges.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Read([]string{file(t, string(data[:len(data)/2]))}, ""); err == nil {
		t.Fatal("a truncated file must not load")
	}
}
