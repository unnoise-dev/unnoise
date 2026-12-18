package schema

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
)

const validLine = `{"schema":"unnoise/v1","run_id":"run","suite":"suite","case_id":"case","scorer":"quality","score":0.75}`

func ptr[T any](v T) *T { return &v }

func validRecord() Record {
	return Record{Schema: "unnoise/v1", RunID: "run", Suite: "suite", CaseID: "case", Scorer: "quality", Score: ptr(0.75)}
}

func TestDecodeValidFile(t *testing.T) {
	t.Parallel()
	rs, err := Decode(strings.NewReader(validLine + "\r\n\n" + strings.Replace(validLine, `"case"`, `"other"`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].OutputID != "case/0" || rs[1].OutputID != "other/0" || *rs[0].Score != 0.75 || rs[0].Pass != nil {
		t.Fatalf("unexpected records: %+v", rs)
	}
}

func TestDecodeLineErrors(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, line, field string }{
		{"malformed", `{"score":`, "record"},
		{"wrong type", strings.Replace(validLine, `0.75`, `"high"`, 1), "score"},
		{"missing field", strings.Replace(validLine, `"suite":"suite",`, "", 1), "suite"},
		{"range", strings.Replace(validLine, `0.75`, `2`, 1), "score"},
		{"duplicate", validLine, "duplicate"},
		{"array", `[]`, "record"},
		{"null", `null`, "record"},
		{"two objects", validLine + validLine, "record"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Decode(strings.NewReader(validLine + "\n\n" + tt.line))
			if err == nil || !strings.Contains(err.Error(), "line 3") || !strings.Contains(err.Error(), tt.field) {
				t.Fatalf("got %v, want line 3 and %q", err, tt.field)
			}
		})
	}
}

func TestUnknownFieldsRoundTrip(t *testing.T) {
	t.Parallel()
	input := strings.TrimSuffix(validLine, "}") + `,"vendor":{"id":9007199254740993,"nested":[true,null,"x"]},"note":"custom"}`
	rs, err := Decode(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(rs[0])
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"vendor", "note"} {
		if string(got[field]) != string(rs[0].Extra[field]) {
			t.Errorf("%s changed: %s -> %s", field, rs[0].Extra[field], got[field])
		}
	}
	if _, ok := rs[0].Extra["score"]; ok {
		t.Fatal("known field retained as extra")
	}
	rs[0].Extra["score"] = json.RawMessage(`0.1`)
	rs[0].Extra["pass"] = json.RawMessage(`true`)
	encoded, err = json.Marshal(rs[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	if string(got["score"]) != "0.75" || got["pass"] != nil {
		t.Fatalf("extra fields overrode record fields: %s", encoded)
	}
}

func TestOptionalFieldsRoundTrip(t *testing.T) {
	t.Parallel()
	input := strings.TrimSuffix(validLine, "}") + `,"trial":2,"output_id":"output","pass":false,"tags":["category:tools"],"cost_usd":0,"latency_ms":1.5,"tokens":42,"model":"model","config_hash":"hash","commit":"abc","error":"timeout"}`
	rs, err := Decode(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := validRecord()
	want.Trial, want.OutputID, want.Pass = 2, "output", ptr(false)
	want.Tags = []string{"category:tools"}
	want.CostUSD, want.LatencyMS, want.Tokens = ptr(0.0), ptr(1.5), ptr(42.0)
	want.Model, want.ConfigHash, want.Commit, want.Error = "model", "hash", "abc", "timeout"
	want.Extra = rs[0].Extra
	if !reflect.DeepEqual(rs[0], want) {
		t.Fatalf("got %+v, want %+v", rs[0], want)
	}
	encoded, err := json.Marshal(rs[0])
	if err != nil {
		t.Fatal(err)
	}
	again, err := Decode(strings.NewReader(string(encoded)))
	if err != nil || !reflect.DeepEqual(rs, again) {
		t.Fatalf("round trip changed record: %+v, %v", again, err)
	}
}

func TestExtensionNamesAreCaseSensitive(t *testing.T) {
	t.Parallel()
	input := strings.TrimSuffix(validLine, "}") + `,"Score":0.1}`
	rs, err := Decode(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if *rs[0].Score != 0.75 || string(rs[0].Extra["Score"]) != "0.1" {
		t.Fatalf("case-sensitive extension changed score: %+v", rs[0])
	}
	input = strings.Replace(validLine, `"suite":`, `"Suite":`, 1)
	if _, err := Decode(strings.NewReader(input)); err == nil {
		t.Fatal("unknown field satisfied required suite")
	}
}

func TestNullTagRejected(t *testing.T) {
	t.Parallel()
	input := strings.TrimSuffix(validLine, "}") + `,"tags":["tools",null]}`
	_, err := Decode(strings.NewReader(input))
	if err == nil || !strings.Contains(err.Error(), "tags") {
		t.Fatalf("got %v, want tags type error", err)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		edit  func(*Record)
		field string
	}{
		{"valid", func(*Record) {}, ""},
		{"schema missing", func(r *Record) { r.Schema = "" }, "schema"},
		{"schema version", func(r *Record) { r.Schema = "unnoise/v2" }, "schema"},
		{"run missing", func(r *Record) { r.RunID = "" }, "run_id"},
		{"suite missing", func(r *Record) { r.Suite = "" }, "suite"},
		{"case missing", func(r *Record) { r.CaseID = "" }, "case_id"},
		{"scorer missing", func(r *Record) { r.Scorer = "" }, "scorer"},
		{"trial negative", func(r *Record) { r.Trial = -1 }, "trial"},
		{"cost NaN", func(r *Record) { r.CostUSD = ptr(math.NaN()) }, "cost_usd"},
		{"latency infinite", func(r *Record) { r.LatencyMS = ptr(math.Inf(1)) }, "latency_ms"},
		{"tokens infinite", func(r *Record) { r.Tokens = ptr(math.Inf(-1)) }, "tokens"},
		{"score missing", func(r *Record) { r.Score = nil }, "score"},
		{"empty error", func(r *Record) { r.Score, r.Error = nil, "" }, "score"},
		{"score low", func(r *Record) { r.Score = ptr(-0.01) }, "score"},
		{"score high", func(r *Record) { r.Score = ptr(1.01) }, "score"},
		{"score NaN", func(r *Record) { r.Score = ptr(math.NaN()) }, "score"},
		{"score infinite", func(r *Record) { r.Score = ptr(math.Inf(1)) }, "score"},
		{"score zero", func(r *Record) { r.Score = ptr(0.0) }, ""},
		{"score one", func(r *Record) { r.Score = ptr(1.0) }, ""},
		{"error only", func(r *Record) { r.Score, r.Error = nil, "timeout" }, ""},
		{"error and score", func(r *Record) { r.Error = "timeout" }, ""},
		{"error and bad score", func(r *Record) { r.Error, r.Score = "timeout", ptr(2.0) }, "score"},
		{"pass only", func(r *Record) { r.Score, r.Pass = nil, ptr(true) }, ""},
		{"fail only", func(r *Record) { r.Score, r.Pass = nil, ptr(false) }, ""},
		{"explicit output", func(r *Record) { r.OutputID = "custom" }, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := validRecord()
			tt.edit(&r)
			rs := []Record{r}
			err := Validate(rs)
			if tt.field != "" {
				if err == nil || !strings.Contains(err.Error(), tt.field) {
					t.Fatalf("got %v, want field %s", err, tt.field)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.name == "pass only" && (rs[0].Score == nil || *rs[0].Score != 1) {
				t.Fatal("pass did not normalize to 1")
			}
			if tt.name == "fail only" && (rs[0].Score == nil || *rs[0].Score != 0) {
				t.Fatal("fail did not normalize to 0")
			}
			if tt.name == "explicit output" && rs[0].OutputID != "custom" {
				t.Fatal("explicit output_id changed")
			}
			if tt.name != "explicit output" && rs[0].OutputID != "case/0" {
				t.Fatalf("unexpected default output_id %q", rs[0].OutputID)
			}
		})
	}
}

func TestDuplicateKey(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		edit      func(*Record)
		duplicate bool
	}{
		{"same", func(*Record) {}, true},
		{"explicit default", func(r *Record) { r.OutputID = "case/0" }, true},
		{"run", func(r *Record) { r.RunID = "other" }, false},
		{"suite", func(r *Record) { r.Suite = "other" }, false},
		{"case", func(r *Record) { r.CaseID = "other" }, false},
		{"trial", func(r *Record) { r.Trial = 1 }, false},
		{"output", func(r *Record) { r.OutputID = "other" }, false},
		{"scorer", func(r *Record) { r.Scorer = "other" }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			other := validRecord()
			tt.edit(&other)
			err := Validate([]Record{validRecord(), other})
			if (err != nil) != tt.duplicate {
				t.Fatalf("got %v, want duplicate=%v", err, tt.duplicate)
			}
		})
	}
	// A structured key avoids delimiter collisions between emitter-provided IDs.
	a, b := validRecord(), validRecord()
	a.RunID, a.Suite = "a/b", "c"
	b.RunID, b.Suite = "a", "b/c"
	if err := Validate([]Record{a, b}); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeLargeRecord(t *testing.T) {
	t.Parallel()
	input := strings.TrimSuffix(validLine, "}") + `,"large":"` + strings.Repeat("x", 100_000) + `"}`
	if _, err := Decode(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
}

type failingReader struct{}

var errRead = errors.New("read failed")

func (failingReader) Read([]byte) (int, error) { return 0, errRead }

func TestDecodeReadError(t *testing.T) {
	t.Parallel()
	_, err := Decode(io.MultiReader(strings.NewReader(validLine+"\n"), failingReader{}))
	if !errors.Is(err, errRead) || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("unexpected read error: %v", err)
	}
}

func TestEmptyRecords(t *testing.T) {
	t.Parallel()
	if err := Validate(nil); err != nil {
		t.Fatal(err)
	}
	rs, err := Decode(strings.NewReader("\n \n"))
	if err != nil || len(rs) != 0 {
		t.Fatalf("got %v, %v", rs, err)
	}
}

func TestIntegralTrialNumbers(t *testing.T) {
	t.Parallel()
	for _, trial := range []string{"1", "1.0", "1e0"} {
		rs, err := Decode(strings.NewReader(strings.TrimSuffix(validLine, "}") + `,"trial":` + trial + `}`))
		if err != nil || rs[0].Trial != 1 {
			t.Fatalf("trial %s: got %v, %v", trial, rs, err)
		}
	}
	if _, err := Decode(strings.NewReader(strings.TrimSuffix(validLine, "}") + `,"trial":1.5}`)); err == nil {
		t.Fatal("fractional trial accepted")
	}
}

func TestJudgmentParsedExactly(t *testing.T) {
	t.Parallel()
	line := func(j string) string {
		return `{"schema":"unnoise/v1","run_id":"r","suite":"s","case_id":"c","scorer":"q","score":1,"judgment":` + j + "}\n"
	}
	rs, err := Decode(strings.NewReader(line("9007199254740992") + line("9007199254740993") + line("2.0") + line("3e0")))
	if err != nil || rs[0].Judgment == rs[1].Judgment || rs[2].Judgment != 2 || rs[3].Judgment != 3 {
		t.Fatalf("%+v %v", rs, err)
	}
	for _, bad := range []string{"-1", "-1e-400", "1.00000000000000001", "0.5"} {
		if _, err := Decode(strings.NewReader(line(bad))); err == nil {
			t.Errorf("judgment %s accepted", bad)
		}
	}
}
