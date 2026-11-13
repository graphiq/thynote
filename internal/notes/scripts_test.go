package notes

import (
	"reflect"
	"testing"
)

func TestScripts(t *testing.T) {
	cases := map[string][]string{
		"plain English": {"Latin"},
		"مرحبا بالعالم كيف حالك اليوم, hi there": {"Arabic", "Latin"},
		"English mostly, one word: سلام":         {"Latin", "Arabic"},
		"area = π r²":                            {"Latin"}, // one Greek letter isn't Greek
		"":                                       nil,
	}
	for in, want := range cases {
		if got := Scripts(in); !reflect.DeepEqual(got, want) {
			t.Errorf("Scripts(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestFirstLineIn(t *testing.T) {
	text := "Title line\n\nsecond: نيوتن\nthird"
	if got := FirstLineIn(text, "arabic"); got != "second: نيوتن" {
		t.Fatalf("%q", got)
	}
	if got := FirstLineIn(text, "Hebrew"); got != "" {
		t.Fatalf("%q", got)
	}
}
