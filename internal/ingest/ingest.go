// Package ingest merges native JSONL files and selects one run for comparison.
package ingest

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"unnoise.dev/schema"
)

// Run retains available IDs so a caller can explain an explicit selection.
type Run struct {
	ID      string
	RunIDs  []string
	Records []schema.Record
}

// Read validates the complete input before selecting a run, catching duplicates
// even when they occur in separate files.
func Read(files []string, runID string) (Run, error) {
	var records []schema.Record
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			return Run{}, fmt.Errorf("%s: %w", path, err)
		}
		rs, decodeErr := schema.Decode(f)
		closeErr := f.Close()
		if decodeErr != nil {
			return Run{}, fmt.Errorf("%s: %w", path, decodeErr)
		}
		if closeErr != nil {
			return Run{}, fmt.Errorf("%s: %w", path, closeErr)
		}
		records = append(records, rs...)
	}
	if err := schema.Validate(records); err != nil {
		return Run{}, fmt.Errorf("merged files: %w", err)
	}
	ids := make(map[string]bool)
	for _, r := range records {
		ids[r.RunID] = true
	}
	run := Run{RunIDs: make([]string, 0, len(ids))}
	for id := range ids {
		run.RunIDs = append(run.RunIDs, id)
	}
	slices.Sort(run.RunIDs)
	if len(ids) == 0 {
		return Run{}, fmt.Errorf("no run ids found in input files")
	}
	if runID == "" {
		if len(ids) != 1 {
			return Run{}, fmt.Errorf("multiple run ids (%s); select one with --base-run or --head-run", strings.Join(run.RunIDs, ", "))
		}
		runID = run.RunIDs[0]
	}
	if !ids[runID] {
		return Run{}, fmt.Errorf("run id %q not found; available run ids: %s", runID, strings.Join(run.RunIDs, ", "))
	}
	run.ID = runID
	for _, r := range records {
		if r.RunID == runID {
			run.Records = append(run.Records, r)
		}
	}
	return run, nil
}
