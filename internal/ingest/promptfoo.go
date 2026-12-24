package ingest

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"unnoise.dev/schema"
)

type promptfooAssert struct {
	Metric string            `json:"metric"`
	Assert []promptfooAssert `json:"assert"` // members of an assert-set
}

type promptfooResult struct {
	PromptIdx     *int   `json:"promptIdx"`
	RepeatIndex   int    `json:"repeatIndex"`   // absent without --repeat
	FailureReason *int   `json:"failureReason"` // 0 none, 1 assertion, 2 error
	PromptID      string `json:"promptId"`
	Provider      struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"provider"`
	Vars     json.RawMessage `json:"vars"`
	TestCase struct {
		Description string                     `json:"description"`
		Metadata    map[string]json.RawMessage `json:"metadata"`
		Assert      []promptfooAssert          `json:"assert"`
	} `json:"testCase"`
	Success     bool                `json:"success"`
	NamedScores map[string]*float64 `json:"namedScores"` // NaN is written as null
	Error       string              `json:"error"`
	Cost        *float64            `json:"cost"`
	LatencyMS   *float64            `json:"latencyMs"`
	TokenUsage  struct {
		Total *float64 `json:"total"`
	} `json:"tokenUsage"`
}

// promptfooResults returns ok=false when data is not promptfoo output: a saved
// eval (results.results), the Node API's summary (results), or one result per line.
func promptfooResults(data []byte) (rows []promptfooResult, ok bool, err error) {
	var file struct {
		Schema  *string         `json:"schema"`
		Results json.RawMessage `json:"results"`
	}
	if json.Unmarshal(data, &file) == nil && file.Schema == nil && file.Results != nil {
		var saved struct {
			Results json.RawMessage `json:"results"`
		}
		var summary []map[string]json.RawMessage
		list := file.Results
		if json.Unmarshal(list, &saved) == nil && saved.Results != nil {
			list, ok = saved.Results, true
		} else if json.Unmarshal(list, &summary) == nil && len(summary) > 0 {
			ok = summary[0]["promptIdx"] != nil && summary[0]["testCase"] != nil
		}
		if ok {
			if err := json.Unmarshal(list, &rows); err != nil {
				return nil, true, fmt.Errorf("promptfoo results: %w", err)
			}
			return rows, true, nil
		}
	}
	for i, line := range bytes.Split(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if !ok {
			var header map[string]json.RawMessage
			if json.Unmarshal(line, &header) != nil || header["schema"] != nil || header["promptIdx"] == nil || header["testCase"] == nil {
				return nil, false, nil
			}
			ok = true
		}
		var row promptfooResult
		if err := json.Unmarshal(line, &row); err != nil {
			return nil, true, fmt.Errorf("line %d: promptfoo result: %w", i+1, err)
		}
		rows = append(rows, row)
	}
	return rows, ok, nil
}

func mapPromptfoo(rows []promptfooResult) (records []schema.Record, warnings []string, err error) {
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("no promptfoo results in file")
	}
	type caseKey struct{ run, id string }
	type trialKey struct {
		caseKey
		trial int
	}
	bases := make([]schema.Record, len(rows))
	seen := map[trialKey]bool{}
	produced := map[caseKey]map[string]bool{} // metrics any repeat of the case scored
	unusable := map[string]bool{}
	for i, row := range rows {
		id, err := promptfooCaseID(row)
		if err != nil {
			return nil, nil, fmt.Errorf("promptfoo result %d: %w", i+1, err)
		}
		if row.PromptIdx == nil || row.FailureReason == nil {
			return nil, nil, fmt.Errorf("test %q: promptIdx or failureReason is missing; use promptfoo 0.121 or newer", id)
		}
		model := cmp.Or(row.Provider.Label, row.Provider.ID)
		key := caseKey{fmt.Sprintf("%s#%d", model, *row.PromptIdx+1), id}
		if t := (trialKey{key, row.RepeatIndex}); seen[t] {
			return nil, nil, fmt.Errorf("two tests are both %q; give each test its own description (if these are repeats, use promptfoo 0.121 or newer)", id)
		} else {
			seen[t] = true
		}
		if produced[key] == nil {
			produced[key] = map[string]bool{}
		}
		for name, score := range row.NamedScores {
			if name == "pass" {
				return nil, nil, fmt.Errorf("test %q: metric \"pass\" is reserved for the test's result; use another name", id)
			}
			produced[key][name] = true
			if score == nil || *score < 0 || *score > 1 {
				unusable[name] = true
			}
		}
		bases[i] = schema.Record{
			Schema: "unnoise/v1", RunID: key.run, Suite: "promptfoo", CaseID: id, Trial: row.RepeatIndex,
			Tags: promptfooTags(row.TestCase.Metadata), Model: model, ConfigHash: row.PromptID[:min(12, len(row.PromptID))],
			CostUSD: row.Cost, LatencyMS: row.LatencyMS, Tokens: row.TokenUsage.Total,
		}
	}
	unusable[""] = true // an unnamed metric cannot be a scorer
	for i, row := range rows {
		r := bases[i]
		r.Scorer = "pass"
		if *row.FailureReason != 2 {
			r.Pass = &row.Success
			records = append(records, r)
			r.Pass = nil
			for _, name := range slices.Sorted(maps.Keys(row.NamedScores)) {
				if !unusable[name] {
					r.Scorer, r.Score = name, row.NamedScores[name]
					records = append(records, r)
				}
			}
			continue
		}
		r.Error = cmp.Or(row.Error, "promptfoo reported an error")
		records = append(records, r)
		names := maps.Clone(produced[caseKey{r.RunID, r.CaseID}])
		declaredMetrics(row.TestCase.Assert, names)
		for _, name := range slices.Sorted(maps.Keys(names)) {
			if !unusable[name] {
				r.Scorer = name
				records = append(records, r)
			}
		}
	}
	delete(unusable, "")
	for _, name := range slices.Sorted(maps.Keys(unusable)) {
		warnings = append(warnings, fmt.Sprintf("metric %q has values outside 0 to 1, so it is left out", name))
	}
	if err := schema.Validate(records); err != nil {
		return nil, nil, fmt.Errorf("promptfoo results: %w", err)
	}
	return records, warnings, nil
}

// declaredMetrics skips templated names: promptfoo resolves those while grading,
// which an errored test never reached. The error still counts under pass.
func declaredMetrics(asserts []promptfooAssert, names map[string]bool) {
	for _, a := range asserts {
		if a.Metric != "pass" && !strings.Contains(a.Metric, "{{") {
			names[a.Metric] = true
		}
		declaredMetrics(a.Assert, names)
	}
}

// promptfooCaseID uses the test's content, because testIdx is a position and
// would pair different tests once one is added or moved.
func promptfooCaseID(row promptfooResult) (string, error) {
	vars := map[string]any{}
	if len(row.Vars) > 0 {
		dec := json.NewDecoder(bytes.NewReader(row.Vars))
		dec.UseNumber() // float64 would merge large integer IDs
		if err := dec.Decode(&vars); err != nil {
			return "", fmt.Errorf("vars: %w", err)
		}
	}
	id := row.TestCase.Description
	if len(vars) > 0 {
		var b bytes.Buffer
		enc := json.NewEncoder(&b) // sorts keys
		enc.SetEscapeHTML(false)
		if err := enc.Encode(vars); err != nil {
			return "", err
		}
		id = strings.TrimSpace(id + " " + b.String())
	}
	if id == "" {
		id = "(no variables)" // fine for one test; a second one is reported as a duplicate
	}
	if runes := []rune(id); len(runes) > 100 {
		id = fmt.Sprintf("%s~%.6x", string(runes[:80]), sha256.Sum256([]byte(id)))
	}
	return id, nil
}

func promptfooTags(metadata map[string]json.RawMessage) []string {
	var tags []string
	for _, key := range slices.Sorted(maps.Keys(metadata)) {
		if strings.HasPrefix(key, "_") {
			continue
		}
		values := []json.RawMessage{metadata[key]}
		var list []json.RawMessage
		if json.Unmarshal(metadata[key], &list) == nil {
			values = list
		}
		for _, value := range values {
			var s string
			if json.Unmarshal(value, &s) != nil {
				s = string(value) // a number or boolean
			}
			if s != "" && s != "null" && s[0] != '{' && s[0] != '[' {
				tags = append(tags, key+":"+s)
			}
		}
	}
	return tags
}
