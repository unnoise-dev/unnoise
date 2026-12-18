package compare

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/policy"
	"unnoise.dev/schema"
)

func TestRunMetadataAndModelWarnings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		base, head []string
		warn       bool
	}{
		{"changed", []string{"a"}, []string{"b"}, true},
		{"sets differ", []string{"a", "b"}, []string{"b"}, true},
		{"same sets", []string{"b", "a", "a"}, []string{"a", "b", "b"}, false},
		{"base unset", nil, []string{"b"}, false},
		{"head unset", []string{"a"}, nil, false},
		{"both unset", nil, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var base, head []schema.Record
			for i := range 3 {
				b, h := scored(string(rune('a'+i)), .5), scored(string(rune('a'+i)), .5)
				if len(tc.base) > 0 {
					b.Model = tc.base[i%len(tc.base)]
				}
				if len(tc.head) > 0 {
					h.Model = tc.head[i%len(tc.head)]
				}
				b.Commit, b.ConfigHash, h.Commit, h.ConfigHash = "base-commit", "base-config", "head-commit", "head-config"
				base, head = append(base, b), append(head, h)
			}
			r := analyze(t, base, head, policy.Default())
			if hasWarning(r, "model_changed") != tc.warn || hasWarning(r, "stale_base") || r.BaseAgeSeconds != nil {
				t.Fatalf("unexpected warnings: %+v", r.Exit)
			}
			for side, m := range []Metadata{r.BaseMetadata, r.HeadMetadata} {
				if !slices.IsSorted(m.Models) || !slices.Equal(m.Models, slices.Compact(slices.Clone(m.Models))) || m.Models == nil {
					t.Fatalf("model set not sorted/distinct: %+v", m)
				}
				prefix := []string{"base", "head"}[side]
				if !slices.Equal(m.Commits, []string{prefix + "-commit"}) || !slices.Equal(m.ConfigHashes, []string{prefix + "-config"}) {
					t.Fatalf("metadata missing: %+v", m)
				}
			}
			slices.Reverse(base)
			slices.Reverse(head)
			if got := analyze(t, base, head, policy.Default()); !reflect.DeepEqual(got, r) {
				t.Fatal("metadata depends on record order")
			}
		})
	}
}

func hasWarning(r Report, kind string) bool {
	for _, reason := range r.Exit.Reasons {
		if reason.Kind == kind && reason.Action == "warn" {
			return true
		}
	}
	return false
}

func TestBaseAgeWarnings(t *testing.T) {
	t.Parallel()
	pairs := pair.Build(selected(t, "base", []schema.Record{scored("a", .5)}), selected(t, "head", []schema.Record{scored("a", .5)}), "as_zero")
	for _, tc := range []struct {
		limit string
		age   *time.Duration
		warn  bool
	}{
		{"7d", nil, false}, {"7d", new(6 * 24 * time.Hour), false},
		{"7d", new(7 * 24 * time.Hour), false}, {"7d", new(7*24*time.Hour + time.Second), true},
		{"36h", new(37 * time.Hour), true}, {"0s", new(time.Second), true},
		{"7d", new(-time.Hour), false},
	} {
		p := policy.Default()
		p.Gate.MaxBaseAge = tc.limit
		r, err := Analyze(pairs, p, tc.age)
		if err != nil {
			t.Fatal(err)
		}
		if hasWarning(r, "stale_base") != tc.warn || r.Exit.Code != 0 {
			t.Fatalf("limit=%s age=%v: %+v", tc.limit, tc.age, r.Exit)
		}
		if tc.age == nil {
			if r.BaseAgeSeconds != nil {
				t.Fatal("age invented without --base-created")
			}
		} else if r.BaseAgeSeconds == nil || *r.BaseAgeSeconds != max(0, tc.age.Seconds()) {
			t.Fatal("incorrect base age")
		}
	}
}

func TestReportSlices(t *testing.T) {
	t.Parallel()
	base, head := sample()
	for i := range base {
		base[i].Tags = append(base[i].Tags, "difficulty:hard")
	}
	p := policy.Default()
	p.Gate.Slices = []string{"category"}
	all := analyze(t, base, head, p)
	p.ReportSlices = []string{"difficulty"}
	filtered := analyze(t, base, head, p)
	if len(filtered.Rows) != len(all.Rows)-4 || !slices.Equal(filtered.FamilyMemberIDs, all.FamilyMemberIDs) {
		t.Fatalf("filter removed family or kept unwanted slices: all=%d filtered=%d", len(all.Rows), len(filtered.Rows))
	}
	for _, row := range filtered.Rows {
		if row.Slice != nil && row.Slice.Dimension != "category" && row.Slice.Dimension != "difficulty" {
			t.Fatalf("unexpected slice: %+v", row)
		}
		if !slices.ContainsFunc(all.Rows, func(other Row) bool { return reflect.DeepEqual(row, other) }) {
			t.Fatalf("filter changed analysis: %+v", row)
		}
	}
	p.ReportSlices = []string{"typo"}
	pairs := pair.Build(selected(t, "base", base), selected(t, "head", head), p.Errors)
	if _, err := Analyze(pairs, p, nil); err == nil || !strings.Contains(err.Error(), "report_slices") || !strings.Contains(err.Error(), "category, difficulty, tag") {
		t.Fatalf("unknown report dimension accepted or available names missing: %v", err)
	}
}
