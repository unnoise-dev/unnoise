package report

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type schemaNode struct {
	Type       string                 `json:"type"`
	Ref        string                 `json:"$ref"`
	Const      string                 `json:"const"`
	Properties map[string]*schemaNode `json:"properties"`
	Required   []string               `json:"required"`
	Items      *schemaNode            `json:"items"`
	AnyOf      []*schemaNode          `json:"anyOf"`
	Defs       map[string]*schemaNode `json:"$defs"`
}

func TestJSONSchemaParity(t *testing.T) {
	t.Parallel()
	checkSchemaParity(t, "compare.schema.json", JSONSchema, "unnoise/compare-v1", reflect.TypeFor[document]())
}

func TestPlanSchemaParity(t *testing.T) {
	t.Parallel()
	checkSchemaParity(t, "plan.schema.json", PlanJSONSchema, "unnoise/plan-v1", reflect.TypeFor[planDocument]())
}

func TestReliabilitySchemaParity(t *testing.T) {
	t.Parallel()
	checkSchemaParity(t, "flaky.schema.json", FlakyJSONSchema, "unnoise/flaky-v1", reflect.TypeFor[flakyDocument]())
	checkSchemaParity(t, "judge-check.schema.json", JudgeJSONSchema, "unnoise/judge-check-v1", reflect.TypeFor[judgeDocument]())
}

func checkSchemaParity(t *testing.T, path string, embedded []byte, version string, typ reflect.Type) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, embedded) {
		t.Fatal("published schema differs from embedded schema")
	}
	var root schemaNode
	if err := json.Unmarshal(embedded, &root); err != nil {
		t.Fatal(err)
	}
	if root.Properties["schema"].Const != version {
		t.Fatal("wrong schema version")
	}
	var check func(reflect.Type, *schemaNode, string)
	check = func(typ reflect.Type, node *schemaNode, path string) {
		if node == nil {
			t.Fatalf("%s: missing schema", path)
		}
		nullable := false
		if len(node.AnyOf) > 0 {
			if len(node.AnyOf) != 2 || node.AnyOf[1].Type != "null" {
				t.Fatalf("%s: unexpected alternatives", path)
			}
			nullable, node = true, node.AnyOf[0]
		}
		if nullable != (typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice) {
			t.Errorf("%s: nullability does not match %s", path, typ)
		}
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if node.Ref != "" {
			node = root.Defs[strings.TrimPrefix(node.Ref, "#/$defs/")]
			if node == nil {
				t.Fatalf("%s: missing reference", path)
			}
		}
		want := map[reflect.Kind]string{reflect.String: "string", reflect.Float64: "number", reflect.Int: "integer", reflect.Uint64: "integer", reflect.Bool: "boolean", reflect.Slice: "array", reflect.Struct: "object"}[typ.Kind()]
		if node.Type != want {
			t.Errorf("%s: schema type %q, want %q", path, node.Type, want)
		}
		if typ.Kind() == reflect.Slice {
			check(typ.Elem(), node.Items, path+"[]")
		}
		if typ.Kind() != reflect.Struct {
			return
		}
		fields := make(map[string]reflect.StructField)
		var collect func(reflect.Type)
		collect = func(typ reflect.Type) {
			for i := range typ.NumField() {
				f := typ.Field(i)
				if f.Anonymous {
					collect(f.Type)
					continue
				}
				fields[strings.Split(f.Tag.Get("json"), ",")[0]] = f
			}
		}
		collect(typ)
		for name, f := range fields {
			if slices.Contains(node.Required, name) == strings.Contains(f.Tag.Get("json"), ",omitempty") {
				t.Errorf("%s.%s: required mismatch", path, name)
			}
			check(f.Type, node.Properties[name], path+"."+name)
		}
		for name := range node.Properties {
			if _, ok := fields[name]; !ok {
				t.Errorf("%s: schema has extra field %s", path, name)
			}
		}
		for _, name := range node.Required {
			if _, ok := fields[name]; !ok {
				t.Errorf("%s: schema requires unknown field %s", path, name)
			}
		}
	}
	check(typ, &root, "report")
}
