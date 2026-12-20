package notes

import (
	"reflect"
	"testing"
)

// Formulas reach the note exactly as written; formatting around them, and
// money, work as before.
func TestMathIsKeptAsWritten(t *testing.T) {
	plain := func(s string) []node { return []node{{Type: "text", Text: s, Marks: []mark{}}} }
	for _, s := range []string{
		`$\hat{x}_{i} + \hat{y}_{j}$`,
		`so $f^*(x) = g^*(x)$ holds`,
		`$$\text{a}_{1} = \frac{**b**}{c}$$`,
		`\(\hat{x}_{i} + \hat{y}_{j}\) and \[\hat{x}_{i} + \hat{y}_{j}\]`,
	} {
		if got := inline(s, nil); !reflect.DeepEqual(got, plain(s)) {
			t.Errorf("%s became %+v", s, got)
		}
	}
	for s, want := range map[string]string{
		"**$x_{i}$** is *big*":       "bold",
		"$5 and **$10** now":         "bold",
		"from $5 to *maybe* 10$ now": "italic",
		`\$5 *or* \$6`:               "italic",
	} {
		found := false
		for _, n := range inline(s, nil) {
			found = found || (len(n.Marks) == 1 && n.Marks[0].Type == want)
		}
		if !found {
			t.Errorf("%s lost its %s: %+v", s, want, inline(s, nil))
		}
	}
}

func TestMathOverSeveralLines(t *testing.T) {
	got := blocksFromText("Before\n$$\n\\hat{x}_{i}\n- \\hat{y}_{j}\n$$\nAfter")
	if len(got) != 3 || got[1].Type != "paragraph" || got[1].Content[0].Text != `$$ \hat{x}_{i} - \hat{y}_{j} $$` {
		t.Fatalf("%+v", got)
	}
	// Never closed: ordinary lines, nothing swallowed.
	if got := blocksFromText("$$\n- one\n- two"); len(got) != 2 || got[1].Type != "bulletList" {
		t.Fatalf("%+v", got)
	}
}
