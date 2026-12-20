package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"thynote/internal/llm"
)

// Effect classifies what a tool does to the user's data.
type Effect string

const (
	// Read tools never change anything.
	Read Effect = "read"
	// Write tools change data but always return an undo.
	Write Effect = "write"
	// Destructive tools always pass a human first, even if technically
	// recoverable: the user may not notice in time to undo.
	Destructive Effect = "destructive"
)

type Tool struct {
	Name        string
	Description string
	Params      string // JSON Schema for the arguments
	Effect      Effect
	// Egress marks tools whose output contains the user's content. When the
	// model is in the cloud, that output leaving the device is the one
	// action nobody can undo, so it needs approval.
	Egress bool
	// Describe renders the call for humans: "Read note “Graphs”".
	Describe func(ctx context.Context, args json.RawMessage) string
	Run      func(ctx context.Context, args json.RawMessage) (Result, error)
	// Prefetch, if set, lets a Read tool run before the model is asked, when
	// the question clearly calls for it (prefetch.go): it returns the
	// arguments it ran with and the result, or ok=false to stay out.
	Prefetch func(ctx context.Context, question string) (args json.RawMessage, res Result, ok bool)
	// Covers are words naming what this tool is the one for ("task", "due",
	// "calendar"). A question using them is left to the model to route, and
	// no other tool's Prefetch answers it in advance.
	Covers []string
	// Mismatch, set on tools that change a note, reports when the one they're
	// aimed at isn't the one the user asked about (target.go), or nil.
	Mismatch func(ctx context.Context, args json.RawMessage) *mismatch
}

type Result struct {
	Output string                      // what the model sees
	Undo   func(context.Context) error // required for Write tools
	Refs   []Ref                       // notes involved, for links in the reply; never sent to the model
}

// Ref is a note a tool touched. The UI links it from the reply, so the
// model never has to repeat ids (no extra tokens, nothing to mistype).
type Ref struct {
	NoteID string `json:"noteId"`
	Title  string `json:"title"`
	Role   string `json:"role"` // found | read | changed | created
}

// refRank orders roles so a note keeps its strongest role in a run.
var refRank = map[string]int{"found": 0, "read": 1, "changed": 2, "created": 3}

// mergeRefs adds refs to list, de-duplicated by note, keeping the
// strongest role and the latest title.
func mergeRefs(list []Ref, add []Ref) []Ref {
	for _, r := range add {
		i := slices.IndexFunc(list, func(x Ref) bool { return x.NoteID == r.NoteID })
		switch {
		case i < 0:
			list = append(list, r)
		case refRank[r.Role] >= refRank[list[i].Role]:
			list[i] = r
		}
	}
	return list
}

func (t Tool) spec() llm.ToolSpec {
	return llm.ToolSpec{Name: t.Name, Description: t.Description, Parameters: json.RawMessage(t.Params)}
}

// args decodes tool arguments, producing an error the model can act on.
func args[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		raw = []byte(`{}`)
	}
	err := json.Unmarshal(raw, &v)
	if err != nil {
		// Small local models often quote numbers and booleans ("limit":"8").
		// Coerce those fields by the tool's own types and try once more.
		if fixed, ok := coerce[T](raw); ok && json.Unmarshal(fixed, &v) == nil {
			return v, nil
		}
		return v, fmt.Errorf("invalid arguments: %v", err)
	}
	return v, nil
}

// coerce rewrites quoted values for fields that are numbers or booleans in
// T. String fields are left alone, so a search for "2026" stays text.
func coerce[T any](raw json.RawMessage) ([]byte, bool) {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil, false
	}
	t := reflect.TypeOf((*T)(nil)).Elem()
	if t.Kind() != reflect.Struct {
		return nil, false
	}
	changed := false
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		s, quoted := m[name].(string)
		if name == "" || !quoted {
			continue
		}
		s = strings.TrimSpace(s)
		switch f.Type.Kind() {
		case reflect.Int, reflect.Int64, reflect.Float64:
			if n, err := strconv.ParseFloat(s, 64); err == nil {
				m[name], changed = n, true
			} else if s == "" {
				delete(m, name)
				changed = true
			}
		case reflect.Bool:
			if b, err := strconv.ParseBool(s); err == nil {
				m[name], changed = b, true
			}
		}
	}
	if !changed {
		return nil, false
	}
	out, err := json.Marshal(m)
	return out, err == nil
}
