// Command demo writes the reproducible launch scenarios from the repository root.
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	if err := writeScenarios(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func writeScenarios() error {
	for scenario := 1; scenario <= 2; scenario++ {
		base, head, err := generate(scenario)
		if err != nil {
			return err
		}
		dir := filepath.Join("testdata", "demo", fmt.Sprintf("scenario%d", scenario))
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		for _, file := range []struct {
			name string
			data []byte
		}{{"base.jsonl", base}, {"head.jsonl", head}} {
			if err := os.WriteFile(filepath.Join(dir, file.name), file.data, 0644); err != nil {
				return err
			}
		}
	}
	return nil
}
