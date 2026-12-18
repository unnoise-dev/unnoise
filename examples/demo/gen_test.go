package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRegeneration(t *testing.T) {
	t.Parallel()
	for scenario := 1; scenario <= 2; scenario++ {
		base, head, err := generate(scenario)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range []struct {
			name string
			data []byte
		}{{"base.jsonl", base}, {"head.jsonl", head}} {
			path := filepath.Join("..", "..", "testdata", "demo", fmt.Sprintf("scenario%d", scenario), file.name)
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(file.data, want) {
				t.Fatalf("%s differs from deterministic generator; run go run ./examples/demo from the repository root", path)
			}
		}
	}
}
