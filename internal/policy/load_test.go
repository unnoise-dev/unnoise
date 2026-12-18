package policy

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writePolicy(t *testing.T, name, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFullPolicy(t *testing.T) {
	t.Parallel()
	path := writePolicy(t, "policy.yaml", `confidence: 0.9
min_effect: 0.04
pass_threshold: 0.7
errors: exclude
seed: 42
gate:
  scorers: [correctness, tool_use]
  slices: [category]
  on_regression: warn
  on_small_regression: fail
  on_inconclusive: ignore
  on_missing_cases: warn
  max_cost_increase: 0.2
  max_base_age: 36h
report_slices: [difficulty]
`)
	p, found, err := Load(".", path)
	if err != nil || !found {
		t.Fatalf("Load: found=%v err=%v", found, err)
	}
	want := Policy{Confidence: .9, MinEffect: .04, PassThreshold: .7, Errors: "exclude", Seed: 42,
		ReportSlices: []string{"difficulty"}, Gate: Gate{Scorers: []string{"correctness", "tool_use"}, Slices: []string{"category"},
			OnRegression: "warn", OnSmallRegression: "fail", OnInconclusive: "ignore", OnMissingCases: "warn", MaxCostIncrease: new(.2), MaxBaseAge: "36h"}}
	if !reflect.DeepEqual(p, want) {
		t.Fatalf("policy = %+v; want %+v", p, want)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestStrictPolicy(t *testing.T) {
	t.Parallel()
	for _, data := range []string{
		"confidnce: 0.9", "gate: {on_regresion: fail}", "min_effect: [0.1]",
		"seed: -1", "confidence: 0.9\nconfidence: 0.8", "{}\n---\n{}", "[confidence]",
	} {
		t.Run(data, func(t *testing.T) {
			t.Parallel()
			path := writePolicy(t, "bad.yaml", data)
			if _, _, err := Load(".", path); err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("expected filename and strict decode error: %v", err)
			}
		})
	}
}

func TestDiscoveryAndDefaults(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p, found, err := Load(dir, "")
	if err != nil || found || !reflect.DeepEqual(p, Default()) {
		t.Fatalf("no local policy: %+v %v %v", p, found, err)
	}
	if _, _, err := Load(dir, "missing.yaml"); err == nil {
		t.Fatal("explicit missing policy accepted")
	}
	for _, data := range []string{"", "{}", "gate: {scorers: null, slices: null}\nreport_slices: null"} {
		if err := os.WriteFile(filepath.Join(dir, ".unnoise.yaml"), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
		p, found, err = Load(dir, "")
		if err != nil || !found || !reflect.DeepEqual(p, Default()) {
			t.Fatalf("defaults lost: %+v %v %v", p, found, err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".unnoise.yaml"), []byte("min_effect: 0.1\ngate: {on_regression: warn}"), 0644); err != nil {
		t.Fatal(err)
	}
	p, found, err = Load(dir, "")
	if err != nil || !found || p.MinEffect != .1 || p.Gate.OnRegression != "warn" || p.Gate.OnMissingCases != "fail" || p.Gate.MaxBaseAge != "7d" {
		t.Fatalf("partial discovery lost defaults: %+v %v %v", p, found, err)
	}
}

func TestBaseAgeDuration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text string
		want time.Duration
	}{{"7d", 7 * 24 * time.Hour}, {"36h", 36 * time.Hour}, {"1.5d", 36 * time.Hour}, {"1h30m", 90 * time.Minute}, {"0s", 0}} {
		got, err := ParseDuration(tc.text)
		if err != nil || got != tc.want {
			t.Errorf("ParseDuration(%q) = %v, %v; want %v", tc.text, got, err, tc.want)
		}
	}
	for _, text := range []string{"", "-1d", "-1h", "NaNd", "Infd", "1e100d", "106752d", "forever", "7days", "1d12h"} {
		p := Default()
		p.Gate.MaxBaseAge = text
		if err := p.Validate(); err == nil || !strings.Contains(err.Error(), "gate.max_base_age") {
			t.Errorf("invalid max age %q: %v", text, err)
		}
	}
}
