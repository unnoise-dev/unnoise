package ingest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"unnoise.dev/schema"
)

type intendedEvent struct {
	Version  int                `json:"v"`
	Type     string             `json:"type"`
	RunID    string             `json:"runId"`
	Repeat   int                `json:"repeat"` // on run:start; Intended 0.1.3 and older leave it out
	ID       string             `json:"id"`
	Kind     string             `json:"kind"` // of a step: given, when or then
	Status   string             `json:"status"`
	Final    bool               `json:"final"`
	Own      string             `json:"attemptStatus"` // on final events, when it differs from status
	Rerun    string             `json:"rerun"`         // on final failing or flaky intents
	Context  json.RawMessage    `json:"context"`       // absent when the attempt passed
	Duration *float64           `json:"durationMs"`
	Tags     []string           `json:"tags"`
	Metrics  map[string]float64 `json:"metrics"`
	Message  string             `json:"message"`
	Error    *struct {
		Message string `json:"message"`
	} `json:"error"`

	steps []intendedEvent // the attempt's step:end events
	trial int
}

// An attempt whose given or when step failed has no output to judge.
const (
	givenFailed = "given step failed"
	whenFailed  = "when step failed"
)

// The flags end the rerun command, after the quoted intent ID.
var repeatFlag = regexp.MustCompile(` --repeat \d+( --pass-rate \S+)?$`)

// showsRepeat reports whether an attempt could only come from a --repeat run,
// for streams that do not name the repeat count.
// --retries also emits non-final attempts, but only after a failure.
func (e intendedEvent) showsRepeat() bool {
	if e.Final {
		return repeatFlag.MatchString(e.Rerun)
	}
	return e.Status != "failed" && e.Status != "timeout" && e.Status != "crashed"
}

// ownStatus is the outcome of the last repeat alone. Its event reports all the
// repeats together: flaky, or failed when they miss --pass-rate. Without
// attemptStatus it is worked out from the steps.
func (e intendedEvent) ownStatus() string {
	if e.Own != "" {
		return e.Own
	}
	if e.Status != "flaky" && (e.Status != "failed" || !strings.Contains(repeatFlag.FindString(e.Rerun), "--pass-rate")) {
		return e.Status
	}
	for _, s := range e.steps {
		if s.Status == "failed" || s.Status == "timeout" || s.Status == "skipped" {
			return s.Status
		}
	}
	if e.Context != nil { // failed outside a step, such as in cleanup
		return "failed"
	}
	return "passed"
}

// intendedTrials picks the attempts to record: every one of a --repeat run,
// otherwise the final one, since a retry replaces the attempt before it.
func intendedTrials(attempts []intendedEvent, repeat bool) []intendedEvent {
	repeat = repeat || slices.ContainsFunc(attempts, intendedEvent.showsRepeat)
	var out []intendedEvent
	next := map[string]int{}
	for _, e := range attempts {
		if !repeat && !e.Final {
			continue
		}
		if repeat {
			// Count, because in 0.1.3 a killed worker's final event always says attempt 1.
			e.trial = next[e.ID]
			next[e.ID]++
			if e.Final {
				delete(next, e.ID) // a second final is a duplicate, not a trial
				if own := e.ownStatus(); own != e.Status {
					// The event's error is about all the repeats too.
					e.Status, e.Error = own, nil
					for _, s := range e.steps {
						if s.Error != nil {
							e.Error = s.Error
							break
						}
					}
				}
			}
		}
		if e.Status == "failed" {
			for _, s := range e.steps {
				if (s.Kind == "given" || s.Kind == "when") && s.Status == "failed" {
					e.Status, e.Error = s.Kind+" step failed", s.Error
					break
				}
			}
		}
		out = append(out, e)
	}
	return out
}

// decode detects the format; the strings are warnings about input left out.
func decode(r io.Reader, ids map[string]bool) ([]schema.Record, []string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}
	if rows, ok, err := promptfooResults(data); err != nil {
		return nil, nil, err
	} else if ok {
		return mapPromptfoo(rows)
	}
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var header struct {
			Schema  *string `json:"schema"`
			Version int     `json:"v"`
			Type    string  `json:"type"`
		}
		// A native record may carry v/type as extension fields; "schema" decides.
		if json.Unmarshal(line, &header) == nil && header.Schema == nil && header.Version == 1 && header.Type == "run:start" {
			records, err := decodeIntended(data, ids)
			return records, nil, err
		}
		break
	}
	records, err := schema.Decode(bytes.NewReader(data))
	return records, nil, err
}

func decodeIntended(data []byte, ids map[string]bool) ([]schema.Record, error) {
	var records []schema.Record
	var runID string
	var repeat bool
	var attempts []intendedEvent
	steps := map[string][]intendedEvent{} // of each intent's current attempt
	var open map[string]bool              // intents started or retried, not yet final
	ended := true
	type recordKey struct {
		run, caseID, scorer string
		trial               int
	}
	seen := make(map[recordKey]bool)
	flush := func() error {
		// A stream cut off mid-run would silently drop the unfinished intents.
		if !ended {
			return fmt.Errorf("run %q has no run:end (truncated stream?)", runID)
		}
		for id := range open {
			return fmt.Errorf("intent %q never finished in run %q (truncated stream?)", id, runID)
		}
		// Scorers may first appear after a crash, so map only once the run is known.
		scorers := map[string]bool{}
		trials := intendedTrials(attempts, repeat)
		for _, e := range trials {
			if e.Status == "skipped" || e.Status == "todo" || e.Status == "blocked" {
				continue
			}
			if _, ok := e.Metrics["score.pass"]; ok {
				return fmt.Errorf("intent %q: metric score.pass is reserved for the intent's status; use another name", e.ID)
			}
			for name := range e.Metrics {
				if strings.HasPrefix(name, "score.") {
					scorers[strings.TrimPrefix(name, "score.")] = true
				}
			}
		}
		names := make([]string, 0, len(scorers))
		for name := range scorers {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, e := range trials {
			if e.Status == "skipped" || e.Status == "todo" || e.Status == "blocked" {
				continue
			}
			base := schema.Record{Schema: "unnoise/v1", RunID: runID, Suite: "intended", CaseID: e.ID, Trial: e.trial, Tags: e.Tags, LatencyMS: e.Duration}
			if v, ok := e.Metrics["cost_usd"]; ok {
				base.CostUSD = &v
			}
			if v, ok := e.Metrics["tokens"]; ok {
				base.Tokens = &v
			}
			add := func(r schema.Record) error {
				rs := []schema.Record{r}
				if err := schema.Validate(rs); err != nil {
					return fmt.Errorf("intent %q: %w", e.ID, err)
				}
				key := recordKey{r.RunID, r.CaseID, r.Scorer, r.Trial}
				if seen[key] {
					return fmt.Errorf("intent %q: scorer %q: duplicate record", e.ID, r.Scorer)
				}
				seen[key] = true
				records = append(records, rs[0])
				return nil
			}
			base.Scorer = "pass"
			switch e.Status {
			case "timeout", "crashed", givenFailed, whenFailed:
				for _, name := range names {
					if v, ok := e.Metrics["score."+name]; ok {
						r := base
						r.Scorer, r.Score = name, &v
						if err := schema.Validate([]schema.Record{r}); err != nil {
							return fmt.Errorf("intent %q: %w", e.ID, err)
						}
					}
				}
				base.Error = e.Status
				if e.Error != nil && e.Error.Message != "" {
					base.Error += ": " + e.Error.Message
				}
				if err := add(base); err != nil {
					return err
				}
				for _, name := range names {
					base.Scorer = name
					if err := add(base); err != nil {
						return err
					}
				}
			case "passed", "flaky", "failed":
				base.Pass = new(e.Status != "failed")
				if err := add(base); err != nil {
					return err
				}
				base.Pass = nil
				for _, name := range names {
					if v, ok := e.Metrics["score."+name]; ok {
						base.Scorer, base.Score = name, &v
						if err := add(base); err != nil {
							return err
						}
					}
				}
			default:
				return fmt.Errorf("intent %q: unknown status %q", e.ID, e.Status)
			}
		}
		attempts = nil
		clear(steps)
		return nil
	}
	for i, line := range bytes.Split(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var e intendedEvent
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, fmt.Errorf("line %d: intent %q: %w", i+1, e.ID, err)
		}
		if e.Version != 1 {
			return nil, fmt.Errorf("line %d: intent %q: expected Intended v1", i+1, e.ID)
		}
		switch e.Type {
		case "run:start":
			if err := flush(); err != nil {
				return nil, err
			}
			if e.RunID == "" {
				return nil, fmt.Errorf("line %d: runId is required", i+1)
			}
			runID, repeat = e.RunID, e.Repeat > 1
			ids[runID] = true
			open, ended = map[string]bool{}, false
		case "run:end":
			ended = true
		case "step:end":
			steps[e.ID] = append(steps[e.ID], e)
		case "intent:start":
			delete(steps, e.ID)
			if open != nil {
				open[e.ID] = true
			}
		case "intent:end":
			if runID == "" {
				return nil, fmt.Errorf("line %d: intent %q: no run:start", i+1, e.ID)
			}
			e.steps = steps[e.ID]
			delete(steps, e.ID)
			attempts = append(attempts, e)
			if e.Final {
				delete(open, e.ID)
			} else {
				open[e.ID] = true
			}
		case "run:error":
			return nil, fmt.Errorf("line %d: intended run error: %s", i+1, e.Message)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	if err := schema.Validate(records); err != nil {
		return nil, fmt.Errorf("intended intents: %w", err)
	}
	return records, nil
}
