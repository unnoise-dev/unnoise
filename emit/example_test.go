package emit_test

import (
	"fmt"
	"testing"

	"unnoise.dev/emit"
)

func Example() {
	// Set UNNOISE_OUT to a run directory before starting go test.
	evaluate := func(t *testing.T) {
		emit.Record(t, emit.Result{Scorer: "correctness", Score: 1, Tags: []string{"category:refunds"}})
	}
	_ = evaluate
	fmt.Println("UNNOISE_OUT=out/base UNNOISE_RUN_ID=base go test -count=1 ./...")
	// Output: UNNOISE_OUT=out/base UNNOISE_RUN_ID=base go test -count=1 ./...
}
