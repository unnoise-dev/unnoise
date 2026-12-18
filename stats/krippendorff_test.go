package stats

import (
	"math"
	"testing"
)

func TestKrippendorffScaleFree(t *testing.T) {
	t.Parallel()
	for _, s := range []float64{1e-200, 1, 1e200} {
		alpha, ok := KrippendorffInterval([][]float64{{0, s}, {0, s}})
		if !ok || math.Abs(alpha+0.5) > 1e-12 {
			t.Errorf("scale %g: alpha=%v ok=%v, want -0.5", s, alpha, ok)
		}
	}
}
