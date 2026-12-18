package policy

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Load applies a strict YAML file over defaults. An empty path discovers the
// policy in dir, allowing compare to work without a project configuration.
// Validate after flag overrides so they can replace invalid file values.
func Load(dir, path string) (p Policy, found bool, err error) {
	p = Default()
	explicit := path != ""
	if !explicit {
		path = ".unnoise.yaml"
	}
	if !filepath.IsAbs(path) && dir != "." {
		path = filepath.Join(dir, path)
	}
	f, err := os.Open(path)
	if !explicit && os.IsNotExist(err) {
		return p, false, nil
	}
	if err != nil {
		return p, false, fmt.Errorf("policy %s: %w", path, err)
	}
	defer f.Close()
	d := yaml.NewDecoder(f)
	d.KnownFields(true)
	if err := d.Decode(&p); err != nil && err != io.EOF {
		return p, true, fmt.Errorf("policy %s: %w", path, err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return p, true, fmt.Errorf("policy %s: expected a single YAML document", path)
	}
	// Explicit YAML null lists must retain the JSON contract's empty arrays.
	if p.ReportSlices == nil {
		p.ReportSlices = []string{}
	}
	if p.Gate.Scorers == nil {
		p.Gate.Scorers = []string{}
	}
	if p.Gate.Slices == nil {
		p.Gate.Slices = []string{}
	}
	return p, true, nil
}

// ParseDuration adds days to Go's duration syntax for cached-base policies.
func ParseDuration(s string) (time.Duration, error) {
	if strings.HasSuffix(s, "d") {
		days, err := strconv.ParseFloat(strings.TrimSuffix(s, "d"), 64)
		ns := days * float64(24*time.Hour)
		if err != nil || !(ns >= 0) || math.IsInf(ns, 0) || ns >= float64(math.MaxInt64) {
			return 0, fmt.Errorf("invalid nonnegative duration %q", s)
		}
		return time.Duration(ns), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid nonnegative duration %q", s)
	}
	return d, nil
}
