// Package pair keeps cases, rather than judgments or trials, as independent units.
package pair

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"unnoise.dev/internal/ingest"
	"unnoise.dev/schema"
)

// Slice identifies a tag dimension and value without conflating bare tags.
type Slice struct {
	Dimension string `json:"dimension"`
	Value     string `json:"value"`
}

// Case keeps each generation's judgment mean for case-level statistics.
// Output IDs identify generations even when repeated judgments use different
// trial labels; one output must never gain weight from additional judgments.
type Case struct {
	ID         string
	Slices     []Slice
	Base, Head []float64
	// Trial labels align generations across runs; nil means labels are ambiguous.
	BaseTrials, HeadTrials []int
}

// Group separates suite and scorer namespaces before statistical analysis.
type Group struct {
	Suite, Scorer string
	Cases         []Case
}

// CaseRef identifies an unpaired case in its full comparison namespace.
type CaseRef struct {
	Suite  string `json:"suite"`
	Scorer string `json:"scorer"`
	ID     string `json:"case_id"`
}

// ErrorCount includes zero counts so both sides remain directly comparable.
type ErrorCount struct {
	Scorer string `json:"scorer"`
	Count  int    `json:"count"`
}

// ErrorCounts preserves the side when both inputs have the same run ID.
type ErrorCounts struct {
	Base []ErrorCount `json:"base"`
	Head []ErrorCount `json:"head"`
}

// Result retains raw records for resource summaries independent of error policy.
type Result struct {
	Base, Head         ingest.Run
	Groups             []Group
	BaseOnly, HeadOnly []CaseRef
	Errors             ErrorCounts
}

type caseKey struct{ suite, scorer, id string }

type observations struct {
	base, head []schema.Record
	slices     map[Slice]bool
}

// Build expects validated, single-run inputs and a validated error mode. It
// never mutates the inputs, and sorts all reductions to ignore record order.
func Build(base, head ingest.Run, errorMode string) Result {
	if errorMode != "as_zero" && errorMode != "exclude" {
		panic("pair: invalid error mode")
	}
	r := Result{Base: base, Head: head, Groups: []Group{}, BaseOnly: []CaseRef{}, HeadOnly: []CaseRef{}}
	all := make(map[caseKey]*observations)
	for side, run := range []ingest.Run{base, head} {
		counts := make(map[string]int)
		for _, record := range run.Records {
			counts[record.Scorer] += 0
			if record.Error != "" {
				counts[record.Scorer]++
			}
			k := caseKey{record.Suite, record.Scorer, record.CaseID}
			o := all[k]
			if o == nil {
				o = &observations{slices: make(map[Slice]bool)}
				all[k] = o
			}
			if side == 0 {
				o.base = append(o.base, record)
			} else {
				o.head = append(o.head, record)
			}
			for _, tag := range record.Tags {
				dim, value, ok := strings.Cut(tag, ":")
				if !ok {
					dim, value = "tag", tag
				}
				o.slices[Slice{dim, value}] = true
			}
		}
		cs := make([]ErrorCount, 0, len(counts))
		for scorer, count := range counts {
			cs = append(cs, ErrorCount{scorer, count})
		}
		slices.SortFunc(cs, func(a, b ErrorCount) int { return cmp.Compare(a.Scorer, b.Scorer) })
		if side == 0 {
			r.Errors.Base = cs
		} else {
			r.Errors.Head = cs
		}
	}
	keys := make([]caseKey, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b caseKey) int {
		if c := cmp.Compare(a.suite, b.suite); c != 0 {
			return c
		}
		if c := cmp.Compare(a.scorer, b.scorer); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})
	for _, k := range keys {
		o := all[k]
		b, h := generationMeans(o.base, errorMode), generationMeans(o.head, errorMode)
		ref := CaseRef{k.suite, k.scorer, k.id}
		// Presence comes from the raw records: a case that errored in base and
		// is absent from head is still missing, even after error exclusion.
		switch {
		case len(o.head) == 0:
			r.BaseOnly = append(r.BaseOnly, ref)
			continue
		case len(o.base) == 0:
			r.HeadOnly = append(r.HeadOnly, ref)
			continue
		case len(b) == 0 || len(h) == 0:
			continue // present on both sides, but every record on one side errored and was excluded
		}
		cs := make([]Slice, 0, len(o.slices))
		for s := range o.slices {
			cs = append(cs, s)
		}
		slices.SortFunc(cs, func(a, b Slice) int {
			if c := cmp.Compare(a.Dimension, b.Dimension); c != 0 {
				return c
			}
			return cmp.Compare(a.Value, b.Value)
		})
		if len(r.Groups) == 0 || r.Groups[len(r.Groups)-1].Suite != k.suite || r.Groups[len(r.Groups)-1].Scorer != k.scorer {
			r.Groups = append(r.Groups, Group{Suite: k.suite, Scorer: k.scorer, Cases: []Case{}})
		}
		g := &r.Groups[len(r.Groups)-1]
		g.Cases = append(g.Cases, Case{ID: k.id, Slices: cs, Base: b, Head: h, BaseTrials: generationTrials(o.base, errorMode), HeadTrials: generationTrials(o.head, errorMode)})
	}
	return r
}

func generationMeans(records []schema.Record, errorMode string) []float64 {
	outputs := make(map[string][]float64)
	for _, r := range records {
		if r.Error != "" {
			if errorMode == "exclude" {
				continue
			}
			outputs[r.OutputID] = append(outputs[r.OutputID], 0)
		} else {
			outputs[r.OutputID] = append(outputs[r.OutputID], *r.Score)
		}
	}
	ids := make([]string, 0, len(outputs))
	for id := range outputs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	means := make([]float64, 0, len(ids))
	for _, id := range ids {
		xs := outputs[id]
		slices.Sort(xs)
		sum := 0.0
		for _, x := range xs {
			sum += x
		}
		means = append(means, sum/float64(len(xs)))
	}
	return means
}

// Repeated judgments sometimes reuse an output across trial labels. Such an
// output remains one generation, but cannot support pairing trial deltas.
func generationTrials(records []schema.Record, errorMode string) []int {
	labels := make(map[string]int)
	ambiguous := false
	for _, r := range records {
		if r.Error != "" && errorMode == "exclude" {
			continue
		}
		if trial, ok := labels[r.OutputID]; ok && trial != r.Trial {
			ambiguous = true
		}
		labels[r.OutputID] = r.Trial
	}
	if ambiguous {
		return nil
	}
	ids := slices.Sorted(maps.Keys(labels))
	trials := make([]int, 0, len(ids))
	seen := make(map[int]bool)
	for _, id := range ids {
		trial := labels[id]
		if seen[trial] {
			return nil
		}
		seen[trial] = true
		trials = append(trials, trial)
	}
	return trials
}
