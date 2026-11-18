package agent

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"

	"thynote/internal/llm"
)

// Decim's voice. Small local models drift back to a chirpy default ("I'm
// here! What can I assist you with?") whatever the prompt says, and every
// prompt change risks the evals. So the voice is kept in code: small talk
// never reaches the model, and exclamation marks don't survive the reply.

// What the reply says when the model returned nothing, twice.
const (
	noAnswer  = "The model didn't answer. Try again."
	noSummary = "That's done, but the model didn't write a reply."
)

var (
	saysHello  = regexp.MustCompile(`^(?:yo+|hi+|hey+|hello+|hiya|sup|wassup|what'?s up|good (?:morning|afternoon|evening))(?: there| decim)?$`)
	asksWho    = regexp.MustCompile(`^(?:who (?:are|r) (?:you|u)|who'?s this|what are you|what'?s your name|what is your name)(?: decim)?$`)
	saysThanks = regexp.MustCompile(`^(?:thanks?(?: you)?|thx|ty|cheers)(?: decim| a lot| so much)?$`)
	asksHow    = regexp.MustCompile(`^(?:how are (?:you|u)(?: doing)?(?: today)?|how'?s it going)(?: decim)?$`)
)

// cannedReply answers small talk without calling a model: instantly, in
// character, and at no cost. Anything longer than the bare phrase is a real
// request and goes to the model.
func cannedReply(prompt string, now time.Time) (string, bool) {
	p := strings.ToLower(strings.NewReplacer("’", "'", "‘", "'").Replace(prompt))
	p = strings.TrimFunc(p, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) })
	p = strings.Join(strings.Fields(p), " ")
	var lines []string
	switch {
	case asksWho.MatchString(p):
		lines = []string{"Decim. I read, I weigh, I keep quiet. Mostly."}
	case saysThanks.MatchString(p):
		lines = []string{"Noted.", "Of course.", "That's what I'm here for."}
	case asksHow.MatchString(p):
		lines = []string{"Awake. You?", "Still reading your notes.", "Quiet. As usual."}
	case saysHello.MatchString(p):
		switch h := now.Hour(); {
		case h < 5:
			lines = []string{"Late one. What do you need?", "Still here. So am I."}
		case h < 11:
			lines = []string{"Morning. What do you need?", "Early. Good."}
		default:
			lines = []string{"Yes?", "Listening.", "Go on."}
		}
	default:
		return "", false
	}
	return lines[int(now.UnixNano()%int64(len(lines)))], true
}

// emptyReply is what's shown when the model has nothing to say.
func emptyReply(acted bool) string {
	if acted {
		return noSummary
	}
	return noAnswer
}

// heard is the text this request has read: the user's words, and what tools
// returned. An exclamation mark copied from there is someone else's.
func heard(msgs []llm.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		if m.Role == llm.RoleUser || m.Role == llm.RoleTool {
			b.WriteString(m.Content)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// calm ends the assistant's own excited sentences with a full stop. Code,
// quotations, and anything copied from the user's notes (a title like
// "Party!") stay exactly as written.
func calm(reply, source string) string {
	r := []rune(reply)
	var b strings.Builder
	fence, code, quote, curly := false, false, false, false
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '`' && i+2 < len(r) && r[i+1] == '`' && r[i+2] == '`':
			fence = !fence
			b.WriteString("```")
			i += 2
			continue
		case c == '`':
			code = !code
		case c == '"':
			quote = !quote
		case c == '“':
			curly = true
		case c == '”':
			curly = false
		}
		if c != '!' || fence || code || quote || curly {
			b.WriteRune(c)
			continue
		}
		end := i
		for end+1 < len(r) && r[end+1] == '!' {
			end++
		}
		from := max(0, i-8) // the words just before it: enough to recognise a copied title
		switch {
		case end+1 < len(r) && !endsSentence(r[end+1]), // "![image]", "!=", "wow!really"
			strings.Contains(source, string(r[from:end+1])):
			b.WriteString(string(r[i : end+1]))
		case i > 0 && r[i-1] == '?': // "really?!" is already a question
		default:
			b.WriteByte('.')
		}
		i = end
	}
	return b.String()
}

func endsSentence(c rune) bool {
	return unicode.IsSpace(c) || strings.ContainsRune(`*_)]'”"`, c)
}

// Where the user wants something: "put the steps in this note as tasks"
// means the note's text, and the Tasks page alone wouldn't do what they said.
var inTheNote = regexp.MustCompile(`(?i)\b(?:in|into|inside|to)\s+(?:this|the|that|my)\s+(?:open\s+)?note\b`)

var justAgreeing = regexp.MustCompile(`(?i)^\s*(?:yes|yep|yeah|yup|sure|ok|okay|please|go ahead|do it|sounds good)(?:\s+please)?[\s.!]*$`)

func asksForNote(request string) bool { return inTheNote.MatchString(request) }

// requestOf is what the user is asking for: a bare "yes" agrees to what they
// asked just before.
func requestOf(prompt string, history []llm.Message) string {
	if !justAgreeing.MatchString(prompt) {
		return prompt
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == llm.RoleUser {
			return history[i].Content
		}
	}
	return prompt
}

type requestKey struct{}

func withRequestText(ctx context.Context, text string) context.Context {
	return context.WithValue(ctx, requestKey{}, text)
}

func requestText(ctx context.Context) string {
	s, _ := ctx.Value(requestKey{}).(string)
	return s
}
