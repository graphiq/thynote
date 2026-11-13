package openaicompat

import "encoding/json"

// nullableOptionals lets optional tool parameters be null. Models often send
// `"folder": null` for an option they don't need, and providers that check
// arguments against the schema (Groq does) reject the whole request for it.
// Tools treat null like "not given", so allowing it costs nothing.
func nullableOptionals(schema json.RawMessage) json.RawMessage {
	if len(schema) == 0 {
		return schema
	}
	var s map[string]any
	if json.Unmarshal(schema, &s) != nil {
		return schema
	}
	props, _ := s["properties"].(map[string]any)
	if len(props) == 0 {
		return schema
	}
	required := map[string]bool{}
	if list, ok := s["required"].([]any); ok {
		for _, r := range list {
			if name, ok := r.(string); ok {
				required[name] = true
			}
		}
	}
	for name, raw := range props {
		p, ok := raw.(map[string]any)
		if !ok || required[name] {
			continue
		}
		if t, ok := p["type"].(string); ok && t != "null" {
			p["type"] = []any{t, "null"}
		}
		if enum, ok := p["enum"].([]any); ok {
			p["enum"] = append(enum, nil)
		}
	}
	out, err := json.Marshal(s)
	if err != nil {
		return schema
	}
	return out
}
