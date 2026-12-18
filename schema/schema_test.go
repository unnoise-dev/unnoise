package schema

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestJSONSchemaFields(t *testing.T) {
	t.Parallel()
	var document struct {
		Properties map[string]struct {
			Type string `json:"type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(JSONSchema, &document); err != nil {
		t.Fatal(err)
	}
	typ := reflect.TypeFor[Record]()
	fields := make(map[string]bool)
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		tag := strings.Split(field.Tag.Get("json"), ",")[0]
		if tag == "-" {
			continue
		}
		fields[tag] = true
		property, ok := document.Properties[tag]
		if !ok {
			t.Errorf("Record field %s missing from JSON Schema", tag)
			continue
		}
		fieldType := field.Type
		if fieldType.Kind() == reflect.Pointer {
			fieldType = fieldType.Elem()
		}
		wantType := map[reflect.Kind]string{
			reflect.String: "string", reflect.Int: "integer", reflect.Float64: "number",
			reflect.Bool: "boolean", reflect.Slice: "array",
		}[fieldType.Kind()]
		if property.Type != wantType {
			t.Errorf("%s type = %s, want %s", tag, property.Type, wantType)
		}
	}
	for field := range document.Properties {
		if !fields[field] {
			t.Errorf("JSON Schema property %s missing from Record", field)
		}
	}
	if len(recordFields) != len(fields) {
		t.Fatalf("JSON extension handling has %d fields, want %d", len(recordFields), len(fields))
	}
	for _, field := range recordFields {
		if !fields[field] {
			t.Errorf("JSON extension handling has unknown field %s", field)
		}
		delete(fields, field)
	}
	if len(fields) != 0 {
		t.Errorf("JSON extension handling omits fields: %v", fields)
	}
}

func TestPublishedJSONSchema(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile("schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(file, JSONSchema) {
		t.Fatal("embedded JSON Schema differs from schema.json")
	}
	doc, err := os.ReadFile("../docs/schema.md")
	if err != nil {
		t.Fatal(err)
	}
	_, block, ok := strings.Cut(string(doc), "```json\n")
	if !ok {
		t.Fatal("docs/schema.md does not publish JSON Schema")
	}
	block, _, ok = strings.Cut(block, "```")
	if !ok || strings.TrimSpace(block) != strings.TrimSpace(string(JSONSchema)) {
		t.Fatal("published JSON Schema differs from embedded schema.json")
	}
}

func TestNullFieldsRejected(t *testing.T) {
	t.Parallel()
	for _, field := range recordFields {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			var fields map[string]json.RawMessage
			if err := json.Unmarshal([]byte(validLine), &fields); err != nil {
				t.Fatal(err)
			}
			fields[field] = json.RawMessage(`null`)
			input, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Decode(bytes.NewReader(input))
			if err == nil || !strings.Contains(err.Error(), field) {
				t.Fatalf("got %v, want error naming %s", err, field)
			}
		})
	}
}
