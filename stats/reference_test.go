package stats

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
)

type references struct {
	Krippendorff struct {
		Cases []struct {
			Units [][]float64
			Alpha float64
		}
	} `json:"krippendorff_interval"`
	McNemar []struct {
		B, C int
		P    float64
	}
	Holm []struct {
		P, Adjusted []float64
	}
	SignFlip []struct {
		Deltas []float64
		P      float64
	}
	Cohen []struct {
		Deltas []float64
		Dz     float64
	}
	PairedT struct {
		Base, Head             []float64
		Mean, Lo, Hi, Critical float64
	} `json:"paired_t"`
}

func TestKrippendorffReferences(t *testing.T) {
	t.Parallel()
	refs := loadReferences(t).Krippendorff.Cases
	if len(refs) == 0 {
		t.Fatal("missing Krippendorff references")
	}
	for _, ref := range refs {
		got, ok := KrippendorffInterval(ref.Units)
		if !ok {
			t.Fatal("undefined reference alpha")
		}
		closeFloat(t, got, ref.Alpha, 1e-9)
	}
}

func TestKrippendorffEdges(t *testing.T) {
	t.Parallel()
	for _, units := range [][][]float64{nil, {{}, {1}, {2}}, {{3, 3}, {3, 3, 3}, {99}}} {
		if _, ok := KrippendorffInterval(units); ok {
			t.Fatalf("expected undefined alpha for %v", units)
		}
	}
	for _, tc := range []struct {
		units [][]float64
		want  float64
	}{
		{[][]float64{{0, 0}, {1, 1, 1}, {99}}, 1},
		{[][]float64{{0, 1}}, 0},
		{[][]float64{{0, 1}, {0, 1}}, -0.5},
		{[][]float64{{1e12, 1e12 + 1}, {1e12, 1e12 + 1}}, -0.5},
	} {
		got, ok := KrippendorffInterval(tc.units)
		if !ok {
			t.Fatal("undefined alpha")
		}
		closeFloat(t, got, tc.want, 1e-12)
	}
}

func loadReferences(t *testing.T) references {
	t.Helper()
	data, err := os.ReadFile("../testdata/reference/stats.json")
	if err != nil {
		t.Fatal(err)
	}
	var refs references
	if err := json.Unmarshal(data, &refs); err != nil {
		t.Fatal(err)
	}
	return refs
}

func closeFloat(t *testing.T, got, want, tolerance float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tolerance {
		t.Fatalf("got %.17g, want %.17g (tolerance %g)", got, want, tolerance)
	}
}

func casesFromDeltas(ds []float64) []PairedCase {
	cs := make([]PairedCase, len(ds))
	for i, d := range ds {
		cs[i] = PairedCase{Base: []float64{0}, Head: []float64{d}}
	}
	return cs
}

func TestMcNemarReferences(t *testing.T) {
	t.Parallel()
	for _, ref := range loadReferences(t).McNemar {
		closeFloat(t, McNemarExact(ref.B, ref.C), ref.P, 1e-12)
		closeFloat(t, McNemarExact(ref.C, ref.B), ref.P, 1e-12)
	}
}

func TestHolmReferences(t *testing.T) {
	t.Parallel()
	for _, ref := range loadReferences(t).Holm {
		original := slices.Clone(ref.P)
		got := Holm(ref.P)
		for i, p := range got {
			closeFloat(t, p, ref.Adjusted[i], 1e-12)
			if p < ref.P[i] || p > 1 {
				t.Fatalf("invalid adjusted p-value: %g for %g", p, ref.P[i])
			}
			for j := range got {
				if ref.P[i] <= ref.P[j] && p > got[j] {
					t.Fatal("adjusted p-values are not monotone")
				}
			}
		}
		if !slices.Equal(ref.P, original) {
			t.Fatal("Holm mutated input")
		}
	}
	if len(Holm(nil)) != 0 {
		t.Fatal("empty family must stay empty")
	}
}

func TestCohenReferences(t *testing.T) {
	t.Parallel()
	for _, ref := range loadReferences(t).Cohen {
		closeFloat(t, CohenDz(ref.Deltas), ref.Dz, 1e-12)
	}
	// Squared deviations would underflow or overflow without rescaling.
	for _, ds := range [][]float64{{1e-200, 2e-200}, {1e200, 2e200}} {
		closeFloat(t, CohenDz(ds), 3/math.Sqrt2, 1e-12)
	}
	for _, tc := range []struct {
		ds   []float64
		want float64
	}{
		{[]float64{0, 0, 0}, 0},
		{[]float64{0.1, 0.1, 0.1}, math.Inf(1)},
		{[]float64{-0.1, -0.1, -0.1}, math.Inf(-1)},
		{[]float64{0}, 0},
		{[]float64{1}, math.Inf(1)},
	} {
		if got := CohenDz(tc.ds); got != tc.want {
			t.Fatalf("CohenDz(%v) = %g, want %g", tc.ds, got, tc.want)
		}
	}
}

func TestSignFlipReferences(t *testing.T) {
	t.Parallel()
	for _, ref := range loadReferences(t).SignFlip {
		p, iv := SignFlip(casesFromDeltas(ref.Deltas), Config{})
		closeFloat(t, p, ref.P, 1e-12)
		m := mean(ref.Deltas)
		if iv.Lo > m || iv.Hi < m {
			t.Fatalf("interval %+v excludes mean %g for %v", iv, m, ref.Deltas)
		}
		otherP, otherIV := SignFlip(casesFromDeltas(ref.Deltas), Config{Seed: 123, Resamples: 7})
		if p != otherP || iv != otherIV {
			t.Fatal("exact enumeration depended on sampling config")
		}
	}
}
