package evals

import (
	"regexp"
	"strings"
	"testing"
)

// The background must not answer a case, or put in a reply what a case
// forbids, or collide with a case's notes, folders or tasks: a case has to
// pass or fail on the model, not on the profile.
func TestBackgroundAvoidsCaseFacts(t *testing.T) {
	var text strings.Builder
	titles, folders := map[string]bool{}, map[string]bool{}
	for _, n := range background() {
		text.WriteString(n.title + "\n" + n.text + "\n")
		titles[strings.ToLower(n.title)] = true
		for _, part := range strings.Split(strings.ToLower(n.folder), "/") {
			folders[part] = true
		}
		if n.daysAgo < 7 {
			t.Errorf("%q is %d days old; cases own the last week", n.title, n.daysAgo)
		}
	}
	for _, bt := range bgTasks {
		text.WriteString(bt.text + "\n")
		if bt.days > 0 && bt.days < 40 {
			t.Errorf("task %q is due in %d days; cases own the next few weeks", bt.text, bt.days)
		}
	}
	all := strings.ToLower(text.String())

	for _, file := range []string{"agent.json", "agent_heldout.json"} {
		cases, err := load[agentCase](file)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			var phrases []string
			phrases = append(phrases, c.ReplyContains...)
			phrases = append(phrases, c.ReplyLacks...)
			for _, e := range c.ExpectTasks {
				phrases = append(phrases, e.Contains)
			}
			for _, e := range c.ExpectNotes {
				phrases = append(phrases, e.Contains)
			}
			for _, p := range phrases {
				p = strings.ToLower(strings.TrimSpace(p))
				if len(p) <= 2 || regexp.MustCompile(`^[\d\s.,:]+$`).MatchString(p) {
					continue // numbers and tiny words occur everywhere
				}
				if regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(p) + `\b`).MatchString(all) {
					t.Errorf("%s / %q: the background holds %q", file, c.Name, p)
				}
			}
			for _, n := range c.Notes {
				if titles[strings.ToLower(n.Title)] {
					t.Errorf("%s / %q: the background has a note titled %q", file, c.Name, n.Title)
				}
				for _, part := range strings.Split(strings.ToLower(n.Folder), "/") {
					if part != "" && folders[part] {
						t.Errorf("%s / %q: the background uses the folder name %q", file, c.Name, part)
					}
				}
			}
		}
	}
}
