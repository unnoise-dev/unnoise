package report

import (
	"bytes"
	"strings"
	"testing"

	"unnoise.dev/internal/compare"
	"unnoise.dev/internal/policy"
)

func TestCompactCleanAndFindings(t *testing.T) {
	t.Parallel()
	r := compare.Report{FamilySize: 1, Rows: make([]compare.Row, 3)}
	var out bytes.Buffer
	if err := Compact(&out, r); err != nil {
		t.Fatal(err)
	}
	if out.String() != "unnoise: pass (3 rows, family 1)\n" {
		t.Fatal(out.String())
	}
	for _, tc := range []struct {
		n      int
		needed float64
		want   string
	}{
		{60, 218, "60 cases can detect changes of about 0.057 or more; detecting 0.03 (min_effect) needs about 218 in total"},
		{200, 169, "already past the planned 169 cases"},
		{169, 169, "already past the planned 169 cases"},
	} {
		r = fixture()
		r.Rows[0].Verdict, r.Rows[0].N, r.Rows[0].CasesNeeded = "inconclusive", tc.n, new(tc.needed)
		r.Rows[0].DetectableEffect = new(.0573)
		r.Exit.Reasons = []compare.Reason{{Kind: "inconclusive", Action: "warn", RowID: r.Rows[0].ID}, {Kind: "missing_cases", Action: "fail"}}
		out.Reset()
		if err := Compact(&out, r); err != nil {
			t.Fatal(err)
		}
		if strings.Count(out.String(), "\n") != 3 || !strings.Contains(out.String(), "unnoise: fail (6 rows, family 1, 1 failure, 1 warning)") || !strings.Contains(out.String(), tc.want) || !strings.Contains(out.String(), "delta=-0.123 interval=[-0.235, +0.012]") {
			t.Fatal(out.String())
		}
		if strings.Contains(strings.ToLower(out.String()), "re-run") || strings.Contains(strings.ToLower(out.String()), "rerun") {
			t.Fatal("compact suggests rerunning")
		}
	}
}

func TestMarkdownSectionsAndEscaping(t *testing.T) {
	t.Parallel()
	r := fixture()
	r.BaseAgeSeconds = new(8 * 24 * 3600.0)
	r.BaseMetadata = compare.Metadata{Models: []string{"a|b\n<script>"}, Commits: []string{"abc"}, ConfigHashes: []string{"hash"}}
	r.HeadMetadata = compare.Metadata{Models: []string{"`head`"}, Commits: []string{"ping @someone see https://evil.example and www.evil.example"}}
	r.Rows[0].ID = "s/q/unsafe|<b>\nnext"
	r.Exit.Reasons = append(r.Exit.Reasons, compare.Reason{Kind: "model_changed", Action: "warn"}, compare.Reason{Kind: "stale_base", Action: "warn"}, compare.Reason{Kind: "missing_cases", Action: "fail"})
	var out bytes.Buffer
	if err := Markdown(&out, r, true); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		"<!-- unnoise -->\n", "## unnoise: fail", "| id | n | delta | interval | verdict | note |",
		"<details>\n<summary>Exploratory regressions", "</details>", "### Warnings", "### Failures",
		"s/q/unsafe\\|&lt;b&gt;<br>next", "a\\|b", "&lt;script&gt;", "\\`head\\`", "base age: 8.0 days", "abc", "hash", "https://unnoise.dev/docs/explanation/#the-verdict-rule",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	// The row regression is in the table, so the Failures list holds only the
	// finding without a row.
	if failures := text[strings.Index(text, "### Failures"):strings.Index(text, "### Warnings")]; strings.Contains(failures, "unsafe") || !strings.Contains(failures, "missing") {
		t.Fatalf("Failures section should list only row-less findings:\n%s", failures)
	}
	for _, bad := range []string{"@someone", "https://evil", "www.evil"} {
		if strings.Contains(text, bad) {
			t.Errorf("run data %q can notify or link in a PR comment", bad)
		}
	}
	if !strings.HasPrefix(text, "<!-- unnoise -->\n") || strings.Contains(text, "<script>") || strings.Contains(text, "s/q/improved") || strings.Contains(text, "s/q/no_meaningful_change") {
		t.Fatal("unsafe data or unwanted exploratory rows", text)
	}
	// There is no empty details block, warnings section, or metadata section.
	r = compare.Report{Policy: policy.Default()}
	out.Reset()
	if err := Markdown(&out, r, false); err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"<details>", "### Warnings", "### Failures", "### Run metadata", "https://"} {
		if strings.Contains(out.String(), unwanted) {
			t.Fatalf("empty section %s: %s", unwanted, out.String())
		}
	}
}

func TestCompactMetadataStaysOnOneLine(t *testing.T) {
	t.Parallel()
	r := compare.Report{Policy: policy.Default(), BaseAgeSeconds: new(3600.0), BaseMetadata: compare.Metadata{Models: []string{"a\nb"}, Commits: []string{"abc"}}}
	var out bytes.Buffer
	if err := Compact(&out, r); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "base age: 1h") || !strings.Contains(out.String(), `model=["a\nb"]`) || !strings.Contains(out.String(), "commit=[abc]") {
		t.Fatal(out.String())
	}
}

func TestNewRenderersReturnWriterErrors(t *testing.T) {
	t.Parallel()
	if err := Compact(brokenWriter{}, fixture()); err == nil {
		t.Fatal("lost compact write error")
	}
	if err := Markdown(brokenWriter{}, fixture(), false); err == nil {
		t.Fatal("lost markdown write error")
	}
}
