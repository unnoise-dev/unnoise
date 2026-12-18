package stats

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"
)

func TestPassReferences(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../testdata/reference/stats.json")
	if err != nil {
		t.Fatal(err)
	}
	var refs struct {
		Cases []struct {
			N, C, K int
			At      float64 `json:"pass_at_k"`
			Hat     float64 `json:"pass_hat_k"`
		} `json:"pass_at_k"`
	}
	if err := json.Unmarshal(data, &refs); err != nil {
		t.Fatal(err)
	}
	if len(refs.Cases) == 0 {
		t.Fatal("missing pass@k fixtures")
	}
	for _, r := range refs.Cases {
		for _, p := range [][2]float64{{PassAtK(r.N, r.C, r.K), r.At}, {PassHatK(r.N, r.C, r.K), r.Hat}} {
			if math.Abs(p[0]-p[1]) > 1e-12*math.Max(math.Abs(p[1]), 1e-12) {
				t.Fatalf("n=%d c=%d k=%d: got %.17g want %.17g", r.N, r.C, r.K, p[0], p[1])
			}
		}
	}
}

func TestPassHugeCounts(t *testing.T) {
	t.Parallel()
	if strconv.IntSize < 64 {
		t.Skip("counts require 64-bit ints")
	}
	n64 := int64(1) << 62
	n := int(n64)
	if got, want := PassHatK(n, n-128, 128), .9999999999999964; math.Abs(got-want) > 2e-16 {
		t.Fatalf("PassHatK = %.17g, want %.17g", got, want)
	}
	if got, want := PassHatK(n, 1, 1), 1/float64(n); math.Abs(got-want) > want*1e-12 {
		t.Fatalf("rare success lost: %.17g, want %.17g", got, want)
	}
	if got, want := PassAtK(n, 128, 128), math.Ldexp(1, -48); math.Abs(got-want) > want*1e-12 {
		t.Fatalf("PassAtK = %.17g, want %.17g", got, want)
	}
}

func TestPassEdges(t *testing.T) {
	t.Parallel()
	for _, f := range []func(int, int, int) float64{PassAtK, PassHatK} {
		for _, args := range [][3]int{{0, 0, 1}, {-1, 0, 1}, {3, -1, 1}, {3, 4, 1}, {3, 1, 0}, {3, 1, -1}, {3, 1, 4}} {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("accepted %v", args)
					}
				}()
				f(args[0], args[1], args[2])
			}()
		}
		for k := 1; k <= 5; k++ {
			if f(5, 0, k) != 0 || f(5, 5, k) != 1 {
				t.Fatal("incorrect all-fail/all-pass result")
			}
		}
	}
	if got := PassAtK(1_000_000_000, 1, 1); math.Abs(got-1e-9) > 1e-21 {
		t.Fatal(got)
	}
}
