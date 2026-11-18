package agent

import (
	"context"
	"regexp"
	"strings"

	"thynote/internal/notes"
)

// Replying in the user's language. Asked in Arabic about notes written in
// English, small models tend to answer in English, copying the passage they
// found. A hint in the search results (where they look, rather than in the
// system prompt) and one retry when the reply comes back in the wrong
// script fix most of it.

// mainScript is the writing system most of text is in ("Arabic", "Latin"…),
// or "" when there are too few letters to tell.
func mainScript(text string) string {
	if s := notes.Scripts(text); len(s) > 0 {
		return s[0]
	}
	return ""
}

type scriptKey struct{}

// withUserScript tells tools which writing system the user wrote in. The
// query a tool sees may have been translated by the model ("search again
// in English"), so it can't tell on its own.
func withUserScript(ctx context.Context, script string) context.Context {
	return context.WithValue(ctx, scriptKey{}, script)
}

func userScript(ctx context.Context) string {
	s, _ := ctx.Value(scriptKey{}).(string)
	return s
}

// languageHint closes search results written in another script than the
// user's question: "answer in Arabic". "" when there's no mismatch.
func languageHint(ctx context.Context, resultScripts []string) string {
	want := userScript(ctx)
	if want == "" || want == "Latin" || len(resultScripts) == 0 {
		return ""
	}
	for _, s := range resultScripts {
		if s == want {
			return ""
		}
	}
	return "(The user wrote in " + want + ": answer in " + want + ", translating what these notes say.)\n"
}

// wrongLanguage reports a reply written in another script than the user's
// message (asked in Arabic, answered in English), and which script it
// should have been.
func wrongLanguage(prompt, reply string) (want string, wrong bool) {
	want = mainScript(prompt)
	if want == "" || want == "Latin" {
		return "", false // Latin covers many languages; scripts can't tell them apart
	}
	for _, s := range notes.Scripts(reply) {
		if s == want {
			return want, false
		}
	}
	return want, mainScript(reply) != ""
}

// languageMessage sends a reply in the wrong script back once.
func languageMessage(script string) string {
	return "Answer again in " + script + ", the language the user wrote in. Keep the same facts; translate anything quoted from the notes."
}

// closer is a sign-off a reply can lose without losing anything: "Let me
// know if you need anything else!", "Hope this helps." The tone rules ask
// for none; small models add them anyway.
var closer = regexp.MustCompile(`(?is)(?:^|[.!?)\n]\s*)((?:let me know if|feel free to|if you (?:have|need) any (?:other|more|further)|hope (?:this|that) helps|is there anything else|happy to help|i'm here to help|don't hesitate to|what can i (?:help|assist)|how (?:can|may) i (?:help|assist))[^\n]*?[.!?]?)\s*$`)

// stripCloser removes a trailing sign-off, keeping everything before it. A
// reply that is only a sign-off is left alone.
func stripCloser(reply string) string {
	m := closer.FindStringSubmatchIndex(reply)
	if m == nil {
		return reply
	}
	kept := strings.TrimRight(reply[:m[2]], " \t\n")
	if strings.TrimSpace(kept) == "" {
		return reply
	}
	return kept
}

type promptKey struct{}

// withUserPrompt carries the user's message to the tools, for repairs that
// need the user's own words (update_task, when the model's reference to a
// task matches nothing).
func withUserPrompt(ctx context.Context, prompt string) context.Context {
	return context.WithValue(ctx, promptKey{}, prompt)
}

func userPrompt(ctx context.Context) string {
	s, _ := ctx.Value(promptKey{}).(string)
	return s
}
