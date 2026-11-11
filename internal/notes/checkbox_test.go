package notes

import (
	"strings"
	"testing"
)

func TestSetTaskCheckedTicksOnlyTheMatchingItem(t *testing.T) {
	body := `{"type":"doc","content":[{"type":"taskList","content":[
		{"type":"taskItem","attrs":{"checked":false},"content":[{"type":"paragraph","content":[{"type":"text","text":"buy milk"}]}]},
		{"type":"taskItem","attrs":{"checked":false},"content":[{"type":"paragraph","content":[{"type":"text","text":"finish lab "},{"type":"text","marks":[{"type":"bold"}],"text":"by friday"}]}]}
	]}]}`
	out, ok := SetTaskChecked(body, func(line string) bool { return line == "[ ] finish lab by friday" }, true)
	if !ok {
		t.Fatal("checkbox not found")
	}
	plain := PlainText(out)
	if !strings.Contains(plain, "[x] finish lab by friday") || !strings.Contains(plain, "[ ] buy milk") {
		t.Fatalf("plain:\n%s", plain)
	}
	if !strings.Contains(out, `"marks":[{"type":"bold"}]`) {
		t.Fatal("formatting was lost")
	}
	if _, ok := SetTaskChecked(out, func(string) bool { return false }, true); ok {
		t.Fatal("matched nothing but reported found")
	}
}

func TestPlainTextKeepsExponents(t *testing.T) {
	body := `{"type":"doc","content":[{"type":"paragraph","content":[
		{"type":"text","text":"R"},{"type":"text","marks":[{"type":"superscript"}],"text":"2"},
		{"type":"text","text":" and H"},{"type":"text","marks":[{"type":"subscript"}],"text":"2"},
		{"type":"text","text":"O and 2"},{"type":"text","marks":[{"type":"superscript"}],"text":"n+1"}]}]}`
	if got := PlainText(body); got != "R^2 and H_2O and 2^{n+1}" {
		t.Fatalf("got %q", got)
	}
}

func TestPlainTextShowsMentions(t *testing.T) {
	body := `{"type":"doc","content":[{"type":"paragraph","content":[
		{"type":"text","text":"See "},{"type":"mention","attrs":{"id":"n1","label":"Lab 3: pendulum"}},{"type":"text","text":" for data."}]}]}`
	if got := PlainText(body); got != "See @Lab 3: pendulum for data." {
		t.Fatalf("got %q", got)
	}
}
