package openaicompat

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestOptionalParamsAcceptNull(t *testing.T) {
	in := `{"type":"object","properties":{` +
		`"query":{"type":"string"},` +
		`"folder":{"type":"string"},` +
		`"written_in":{"type":"string","enum":["Arabic","Latin"]}},` +
		`"required":["query"]}`
	var got map[string]any
	if err := json.Unmarshal(nullableOptionals(json.RawMessage(in)), &got); err != nil {
		t.Fatal(err)
	}
	props := got["properties"].(map[string]any)
	if q := props["query"].(map[string]any)["type"]; q != "string" {
		t.Fatalf("required param changed: %v", q)
	}
	if f := props["folder"].(map[string]any)["type"]; !reflect.DeepEqual(f, []any{"string", "null"}) {
		t.Fatalf("folder type %v", f)
	}
	if e := props["written_in"].(map[string]any)["enum"]; !reflect.DeepEqual(e, []any{"Arabic", "Latin", nil}) {
		t.Fatalf("enum %v", e)
	}
}
