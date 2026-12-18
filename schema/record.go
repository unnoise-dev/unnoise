// Package schema defines the versioned records shared by eval runners and unnoise.
package schema

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"strconv"
)

// JSONSchema contains the published unnoise/v1 JSON Schema.
//
//go:embed schema.json
var JSONSchema []byte

// Record keeps one scored observation, including emitter-specific metadata.
type Record struct {
	// Schema identifies the wire format version.
	Schema string `json:"schema"`
	// RunID groups observations from the same execution.
	RunID string `json:"run_id"`
	// Suite separates case namespaces.
	Suite string `json:"suite"`
	// CaseID stays stable across runs to allow pairing.
	CaseID string `json:"case_id"`
	// Trial distinguishes fresh generations of a case.
	Trial int `json:"trial,omitempty"`
	// Judgment distinguishes repeated scorings of the same output by the same
	// scorer, so judges can be checked for self-consistency.
	Judgment int `json:"judgment,omitempty"`
	// OutputID groups repeated judgments of the same generation.
	OutputID string `json:"output_id,omitempty"`
	// Scorer separates scoring criteria for an output.
	Scorer string `json:"scorer"`
	// Score is nil when omitted, distinct from an explicit zero.
	Score *float64 `json:"score,omitempty"`
	// Pass is nil when omitted, so policy can derive it later.
	Pass *bool `json:"pass,omitempty"`
	// Tags identify slices for reporting.
	Tags []string `json:"tags,omitempty"`
	// CostUSD preserves an explicit zero cost.
	CostUSD *float64 `json:"cost_usd,omitempty"`
	// LatencyMS preserves an explicit zero latency.
	LatencyMS *float64 `json:"latency_ms,omitempty"`
	// Tokens preserves an explicit zero token count.
	Tokens *float64 `json:"tokens,omitempty"`
	// Model allows comparisons to identify model changes.
	Model string `json:"model,omitempty"`
	// ConfigHash identifies the evaluated configuration.
	ConfigHash string `json:"config_hash,omitempty"`
	// Commit identifies the evaluated code revision.
	Commit string `json:"commit,omitempty"`
	// Error keeps failed observations visible to downstream policy.
	Error string `json:"error,omitempty"`
	// Extra retains unknown fields without losing numeric precision.
	Extra map[string]json.RawMessage `json:"-"`
}

var recordFields = [...]string{
	"schema", "run_id", "suite", "case_id", "trial", "judgment", "output_id", "scorer",
	"score", "pass", "tags", "cost_usd", "latency_ms", "tokens", "model",
	"config_hash", "commit", "error",
}

// UnmarshalJSON preserves extensions for emitters that add their own metadata.
func (r *Record) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return fmt.Errorf("record: expected a JSON object")
	}
	// Filter exact names before decoding: encoding/json otherwise matches case
	// insensitively, allowing an extension such as Score to overwrite score.
	known := make(map[string]json.RawMessage, len(recordFields))
	for _, field := range recordFields {
		value, ok := fields[field]
		if !ok {
			continue
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("%s: null is not a valid field value", field)
		}
		known[field] = value
		delete(fields, field)
	}
	if tags, ok := known["tags"]; ok {
		var elements []json.RawMessage
		if err := json.Unmarshal(tags, &elements); err != nil {
			return fmt.Errorf("tags: %w", err)
		}
		for _, element := range elements {
			if bytes.Equal(bytes.TrimSpace(element), []byte("null")) {
				return fmt.Errorf("tags: elements must be strings")
			}
		}
	}
	// JSON Schema treats 1.0 and 1e0 as integers, and Python emitters write
	// floats that way, so accept any integral number for trial and judgment.
	// Parse exactly (big.Rat), not through float64, which would merge large
	// integers and round 1.00000000000000001 or -1e-400 into valid values.
	for _, name := range []string{"trial", "judgment"} {
		if v, ok := known[name]; ok {
			var num json.Number
			if json.Unmarshal(v, &num) != nil {
				continue
			}
			if r, ok := new(big.Rat).SetString(num.String()); ok && r.IsInt() && r.Num().IsInt64() {
				known[name] = json.RawMessage(strconv.FormatInt(r.Num().Int64(), 10))
			}
		}
	}
	data, err := json.Marshal(known)
	if err != nil {
		return err
	}
	type plain Record
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	decoded.Extra = fields
	*r = Record(decoded)
	return nil
}

// MarshalJSON carries extensions forward while keeping known fields authoritative.
func (r Record) MarshalJSON() ([]byte, error) {
	type plain Record
	data, err := json.Marshal(plain(r))
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	extra := make(map[string]json.RawMessage, len(r.Extra))
	for field, value := range r.Extra {
		extra[field] = value
	}
	for _, field := range recordFields {
		delete(extra, field)
	}
	for field, value := range extra {
		fields[field] = value
	}
	return json.Marshal(fields)
}

// Decode validates and normalizes JSONL, attaching physical line numbers to errors.
// Blank lines are ignored; records need not end with a newline.
func Decode(r io.Reader) ([]Record, error) {
	reader := bufio.NewReader(r)
	var records []Record
	var lines []int
	for line := 1; ; line++ {
		data, err := reader.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return nil, fmt.Errorf("line %d: record: %w", line, err)
		}
		if len(bytes.TrimSpace(data)) != 0 {
			var record Record
			if err := json.Unmarshal(data, &record); err != nil {
				return nil, fmt.Errorf("line %d: record: %w", line, err)
			}
			records = append(records, record)
			lines = append(lines, line)
		}
		if err == io.EOF {
			break
		}
	}
	if index, err := validate(records); err != nil {
		return nil, fmt.Errorf("line %d: %w", lines[index], err)
	}
	return records, nil
}

// Validate normalizes defaults in place and rejects invalid or duplicate records.
// Pass derivation and statistical treatment of errors belong to policy.
func Validate(rs []Record) error {
	if index, err := validate(rs); err != nil {
		return fmt.Errorf("record %d: %w", index+1, err)
	}
	return nil
}

func validate(rs []Record) (int, error) {
	type key struct {
		run, suite, caseID string
		trial, judgment    int
		output, scorer     string
	}
	seen := make(map[key]bool, len(rs))
	for i := range rs {
		r := &rs[i]
		for _, field := range []struct{ name, value string }{
			{"schema", r.Schema}, {"run_id", r.RunID}, {"suite", r.Suite},
			{"case_id", r.CaseID}, {"scorer", r.Scorer},
		} {
			if field.value == "" {
				return i, fmt.Errorf("%s: required nonempty string", field.name)
			}
		}
		if r.Schema != "unnoise/v1" {
			return i, fmt.Errorf("schema: expected unnoise/v1, got %q", r.Schema)
		}
		if r.Trial < 0 {
			return i, fmt.Errorf("trial: must be >= 0")
		}
		if r.Judgment < 0 {
			return i, fmt.Errorf("judgment: must be >= 0")
		}
		if r.Score == nil && r.Pass != nil {
			score := 0.0
			if *r.Pass {
				score = 1
			}
			r.Score = &score
		}
		if r.Score == nil && r.Error == "" {
			return i, fmt.Errorf("score: required unless error is set or pass is provided")
		}
		if r.Score != nil && (math.IsNaN(*r.Score) || *r.Score < 0 || *r.Score > 1) {
			return i, fmt.Errorf("score: must be finite and in [0, 1]")
		}
		for _, metric := range []struct {
			name  string
			value *float64
		}{{"cost_usd", r.CostUSD}, {"latency_ms", r.LatencyMS}, {"tokens", r.Tokens}} {
			if metric.value != nil && (math.IsNaN(*metric.value) || math.IsInf(*metric.value, 0)) {
				return i, fmt.Errorf("%s: must be finite", metric.name)
			}
		}
		if r.OutputID == "" {
			r.OutputID = r.CaseID + "/" + strconv.Itoa(r.Trial)
		}
		k := key{r.RunID, r.Suite, r.CaseID, r.Trial, r.Judgment, r.OutputID, r.Scorer}
		if seen[k] {
			return i, fmt.Errorf("run_id, suite, case_id, trial, judgment, output_id, scorer: duplicate record")
		}
		seen[k] = true
	}
	return 0, nil
}
