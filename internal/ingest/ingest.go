// Package ingest normalizes eval results and selects one run for comparison.
package ingest

import (
	"fmt"
	"os"
	"path/filepath"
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
	ids := make(map[string]bool)
	records, err := load(files, ids)
	if err != nil {
		return Run{}, err
	}
	return selectRun(records, ids, runID)
}

// Load validates all files together so duplicates across process outputs fail.
func Load(paths []string) ([]schema.Record, error) {
	return load(paths, make(map[string]bool))
}

func load(paths []string, ids map[string]bool) ([]schema.Record, error) {
	var records []schema.Record
	var files []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !info.IsDir() {
			files = append(files, path)
			continue
		}
		entries, err := os.ReadDir(path) // ReadDir sorts by filename.
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		start := len(files)
		for _, entry := range entries {
			ext := filepath.Ext(entry.Name())
			// Only regular files: a FIFO named *.jsonl would block the open.
			if entry.Type().IsRegular() && (ext == ".jsonl" || ext == ".ndjson") {
				files = append(files, filepath.Join(path, entry.Name()))
			}
		}
		if len(files) == start {
			return nil, fmt.Errorf("%s: no .jsonl or .ndjson files", path)
		}
	}
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		rs, decodeErr := decode(f, ids)
		closeErr := f.Close()
		if decodeErr != nil {
			return nil, fmt.Errorf("%s: %w", path, decodeErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("%s: %w", path, closeErr)
		}
		records = append(records, rs...)
		for _, r := range rs {
			ids[r.RunID] = true
		}
	}
	if err := schema.Validate(records); err != nil {
		return nil, fmt.Errorf("merged files: %w", err)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("no run ids found in input files")
	}
	return records, nil
}

func selectRun(records []schema.Record, ids map[string]bool, runID string) (Run, error) {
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
