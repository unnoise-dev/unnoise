package ingest

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const line = `{"schema":"unnoise/v1","run_id":"a","suite":"s","case_id":"c","scorer":"q","score":0.5,"custom":42}`

func file(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "run.jsonl")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRead(t *testing.T) {
	t.Parallel()
	a := file(t, line)
	b := file(t, strings.ReplaceAll(line, `"a"`, `"b"`))
	for _, tc := range []struct {
		name     string
		files    []string
		selectID string
		wantID   string
		ids      []string
		count    int
		wantErr  []string
	}{
		{name: "single", files: []string{a}, wantID: "a", ids: []string{"a"}, count: 1},
		{name: "multiple", files: []string{b, a}, wantErr: []string{"multiple run ids", "a, b"}},
		{name: "selection", files: []string{b, a}, selectID: "b", wantID: "b", ids: []string{"a", "b"}, count: 1},
		{name: "unknown selection", files: []string{b, a}, selectID: "c", wantErr: []string{`"c" not found`, "a, b"}},
		{name: "empty list", wantErr: []string{"no run ids"}},
		{name: "empty file", files: []string{file(t, "\n  \n")}, wantErr: []string{"no run ids"}},
		{name: "missing file", files: []string{filepath.Join(t.TempDir(), "missing")}, wantErr: []string{"missing"}},
		{name: "duplicate across files", files: []string{a, a}, wantErr: []string{"merged files", "duplicate"}},
		{name: "merge same run", files: []string{a, file(t, strings.ReplaceAll(line, `"c"`, `"d"`))}, wantID: "a", ids: []string{"a"}, count: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, err := Read(tc.files, tc.selectID)
			if len(tc.wantErr) > 0 {
				for _, part := range tc.wantErr {
					if err == nil || !strings.Contains(err.Error(), part) {
						t.Fatalf("got %v, want error containing %q", err, part)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.ID != tc.wantID || !reflect.DeepEqual(r.RunIDs, tc.ids) || len(r.Records) != tc.count {
				t.Fatalf("unexpected run: %+v", r)
			}
			for _, record := range r.Records {
				if record.OutputID != record.CaseID+"/0" || string(record.Extra["custom"]) != "42" || record.RunID != r.ID {
					t.Fatalf("normalization or extensions lost: %+v", record)
				}
			}
		})
	}
}

func TestDecodeErrorsNameFileAndLine(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"{", strings.ReplaceAll(line, `0.5`, `2`)} {
		path := file(t, line+"\n\n"+bad)
		_, err := Read([]string{path}, "")
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "line 3") {
			t.Fatalf("got %v, want file and physical line", err)
		}
	}
}
