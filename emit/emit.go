// Package emit writes eval observations from Go tests when UNNOISE_OUT is set.
package emit

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"unnoise.dev/schema"
)

// Result keeps scores and optional run metadata together for an observation.
type Result struct {
	// Suite overrides the top-level test namespace.
	Suite string
	// CaseID overrides the subtest path used for pairing.
	CaseID string
	// Trial distinguishes fresh generations of a case.
	Trial int
	// OutputID groups repeated judgments of one generation.
	OutputID string
	// Scorer separates quality criteria for comparison.
	Scorer string
	// Score uses the higher-is-better [0, 1] scale.
	Score float64
	// Pass preserves an explicit binary outcome.
	Pass *bool
	// Tags put observations into reporting slices.
	Tags []string
	// CostUSD preserves an explicit zero cost.
	CostUSD *float64
	// LatencyMS preserves an explicit zero latency.
	LatencyMS *float64
	// Tokens preserves an explicit zero token count.
	Tokens *float64
	// Model makes model changes visible in reports.
	Model string
	// ConfigHash identifies the evaluated configuration.
	ConfigHash string
	// Commit identifies the evaluated code revision.
	Commit string
	// Error keeps failed observations visible and suppresses Score.
	Error string
}

type processOutput struct {
	sync.Mutex
	file *os.File
}

var output = &processOutput{}

// Record reports invalid observations through t so broken eval output fails tests.
// With UNNOISE_OUT unset it does nothing. The first enabled call opens the process
// file for its lifetime; set output environment variables before running tests.
func Record(t testing.TB, result Result) {
	t.Helper()
	dir := os.Getenv("UNNOISE_OUT")
	if dir == "" {
		return
	}
	suite, caseID, subtest := strings.Cut(t.Name(), "/")
	if !subtest {
		caseID = suite
	}
	if result.Suite != "" {
		suite = result.Suite
	}
	if result.CaseID != "" {
		caseID = result.CaseID
	}
	runID := os.Getenv("UNNOISE_RUN_ID")
	if runID == "" {
		runID = "go-test"
	}
	r := schema.Record{Schema: "unnoise/v1", RunID: runID, Suite: suite, CaseID: caseID,
		Trial: result.Trial, OutputID: result.OutputID, Scorer: result.Scorer, Pass: result.Pass,
		Tags: result.Tags, CostUSD: result.CostUSD, LatencyMS: result.LatencyMS, Tokens: result.Tokens,
		Model: result.Model, ConfigHash: result.ConfigHash, Commit: result.Commit, Error: result.Error}
	if r.Error == "" {
		r.Score = &result.Score
	}
	rs := []schema.Record{r}
	if err := schema.Validate(rs); err != nil {
		t.Errorf("emit: %v", err)
		return
	}
	r = rs[0]
	if r.Error != "" {
		r.Score = nil
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Errorf("emit: %v", err)
		return
	}
	data = append(data, '\n')
	output.write(t, dir, data)
}

func (o *processOutput) write(t testing.TB, dir string, data []byte) {
	t.Helper()
	o.Lock()
	defer o.Unlock()
	if o.file == nil {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Errorf("emit: %v", err)
			return
		}
		name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".test")
		name = strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
				return r
			}
			return '_'
		}, name)
		path := filepath.Join(dir, fmt.Sprintf("%s-%d.jsonl", name, os.Getpid()))
		var err error
		o.file, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			t.Errorf("emit: %v", err)
			return
		}
	}
	n, err := o.file.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		t.Errorf("emit: %v", err)
	}
}
