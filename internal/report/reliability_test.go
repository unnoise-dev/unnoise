package report

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"unnoise.dev/internal/pair"
	"unnoise.dev/internal/reliability"
)

func TestReliabilityRoundingAndNoMutation(t *testing.T) {
	t.Parallel()
	x := 0.123456789
	f := reliability.FlakyReport{RunID: "r", PassThreshold: x, MinSD: x, Cases: []reliability.FlakyCase{{SD: x, PassRate: x}}, Summaries: []reliability.FlakySummary{{MeanSD: x, PassAt1: x, PassAtK: new(x), PassHatK: new(x)}}, Errors: []pair.ErrorCount{}}
	j := reliability.JudgeReport{RunID: "r", Confidence: 0.95, Rows: []reliability.JudgeRow{{Alpha: new(x), Interval: reliability.Interval{Lo: new(x), Hi: new(x)}, Agreement: x, MeanSD: x}}, Errors: []pair.ErrorCount{}}
	for _, tc := range []struct {
		original any
		render   func(*bytes.Buffer) error
		decoded  any
	}{
		{f, func(b *bytes.Buffer) error { return FlakyJSON(b, f) }, new(flakyDocument)},
		{j, func(b *bytes.Buffer) error { return JudgeJSON(b, j) }, new(judgeDocument)},
	} {
		before, err := json.Marshal(tc.original)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := tc.render(&out); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(out.Bytes(), tc.decoded); err != nil {
			t.Fatal(err)
		}
		var check func(reflect.Value)
		check = func(v reflect.Value) {
			switch v.Kind() {
			case reflect.Pointer:
				if !v.IsNil() {
					check(v.Elem())
				}
			case reflect.Struct:
				for i := range v.NumField() {
					check(v.Field(i))
				}
			case reflect.Slice:
				for i := range v.Len() {
					check(v.Index(i))
				}
			case reflect.Float64:
				if v.Float() != roundFloat(v.Float()) {
					t.Errorf("unrounded float %g", v.Float())
				}
			}
		}
		check(reflect.ValueOf(tc.decoded))
		after, err := json.Marshal(tc.original)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("renderer changed report")
		}
		if bytes.Contains(out.Bytes(), []byte("0.123456789")) || !bytes.Contains(out.Bytes(), []byte("0.123457")) {
			t.Fatal("6-significant-digit rounding missing")
		}
	}
	for _, render := range []func() error{
		func() error { return FlakyJSON(brokenWriter{}, f) }, func() error { return JudgeJSON(brokenWriter{}, j) },
		func() error { return FlakyText(brokenWriter{}, f) }, func() error { return JudgeText(brokenWriter{}, j) },
	} {
		if err := render(); err == nil {
			t.Fatal("writer error lost")
		}
	}
}
