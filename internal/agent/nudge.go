package agent

import (
	"regexp"
	"slices"
	"strings"

	"thynote/internal/llm"
)

// Smaller models sometimes answer without using a tool they have: "Let me
// check your notes…" (and then stop), "I can't access personal details",
// "Would you like me to generate the report?". When a reply looks like that,
// the runner sends the model back once to actually look. Patterns are kept
// narrow so honest "I can't do that" answers (alarms, weather) pass through.
var gaveUp = []*regexp.Regexp{
	regexp.MustCompile(`\blet me (check|search|look|find|see)\b`),
	regexp.MustCompile(`\bi(?:'ll| will) (check|search|look)\b`),
	regexp.MustCompile(`would you like me to (generate|check|search|look|run|get|pull|fetch|list|show)\b`),
	regexp.MustCompile(`(can't|cannot|can not|don't have|do not have|no) access(?: to)? (your|personal|detailed)\b`),
	regexp.MustCompile(`\b(isn't|is not|not) stored\b`),
	regexp.MustCompile(`(can't|cannot|can not|don't|do not|unable to) (see|access|read|view|open) (your|the user's|any of your) (notes?|list|tasks|files)`),
	regexp.MustCompile(`\bi don't know what's (on|in) your\b`),
	regexp.MustCompile(`(tell|let) me (what's|what is) (on|in) (your|the) `),
	regexp.MustCompile(`(tell|give|provide) me (the title|which note|the name of the note)`),
	regexp.MustCompile(`\bwhich note (is|are|was|contains)\b`),
}

const nudgeMessage = "Don't ask or give up yet: you have tools for this. Use them now " +
	"(search_notes for anything that might be in the user's notes, list_tasks for tasks, " +
	"get_schedule for the schedule, usage_report for usage), then answer. " +
	"If the tools really can't help, say so plainly."

// claimsMissing is a reply saying the answer isn't known or wasn't found.
// It's fine after looking ("I searched and couldn't find it"), but said
// without having used a single tool it breaks the rule "never say you
// couldn't find something without having searched", whatever the wording:
// "I don't have information about your dentist appointment".
var claimsMissing = regexp.MustCompile(`\b(?:` +
	`(?:don't|do not|doesn't|does not|didn't|did not)\s+(?:have|see|know|seem to have)\s+(?:any\s+)?(?:information|info|details?|records?|data|notes?|mention)|` +
	`no\s+(?:information|info|details?|records?|notes?|mention|data)\s+(?:about|on|of|for|regarding)|` +
	`(?:couldn't|could not|can't|cannot|wasn't able to|was not able to|unable to)\s+(?:find|locate)|` +
	`i\s+(?:don't|do not)\s+know|not sure\s+(?:when|where|what|which|who)|` +
	// "I don't have access to the wifi password": the thing itself, not a
	// capability ("access to real-time weather" names no such thing).
	`(?:don't|do not)\s+have\s+access\s+to\s+(?:the|your|that|this|those|any)\s|` +
	`(?:check|look at|look in|refer to)\s+your\s+(?:notes|calendar|schedule|records|files))`)

// Offers to change something ("Would you like me to mark it as done / create
// a note?") are deliberately not nudged: pushing the model there made it
// create a note nobody asked for. An extra question is the safer failure.

// nudgeFor returns the message to send the model back with, or "" if the
// reply is fine as it is. It only ever pushes the model to look things up.
// looked says whether any tool ran in this request: a reply claiming
// something is missing is only nudged when nothing was looked up.
func nudgeFor(reply string, looked bool) string {
	r := strings.ToLower(strings.NewReplacer("’", "'", "‘", "'").Replace(reply))
	for _, re := range gaveUp {
		if re.MatchString(r) {
			return nudgeMessage
		}
	}
	if !looked && claimsMissing.MatchString(r) {
		return nudgeMessage
	}
	return ""
}

func gaveUpWithoutTrying(reply string) bool { return nudgeFor(reply, true) != "" }

// Claiming a change that never happened ("The note has been renamed") with no
// tool run. Seen in a real chat: after one successful edit, the model "did"
// the next one by just saying so.
var claimed = []*regexp.Regexp{
	regexp.MustCompile(`\b(has|have) been (renamed|replaced|created|added|moved|deleted|removed|updated|changed|marked|completed|appended|filed|ticked)\b`),
	regexp.MustCompile(`\bi(?:'ve| have) (renamed|replaced|created|added|moved|deleted|removed|updated|changed|marked|completed|appended|filed|ticked)\b`),
	regexp.MustCompile(`\bis now (renamed|called|titled|in|marked|done|complete)\b`),
}

const claimMessage = "Nothing was changed: no tool ran. If the user asked for this change, make it now with the right tool: " +
	"replace_in_note to change or remove text (to remove, replace it with an empty string), rewrite_note to rewrite the whole note, append_to_note to add text, " +
	"rename_note, move_note, update_task or add_task. If they didn't ask, answer again without saying anything changed."

// NotChangedNotice is appended when a reply still claims a change no tool made.
const NotChangedNotice = "\n\n(Nothing was actually changed.)"

func claimsChange(reply string) bool {
	r := strings.ToLower(strings.NewReplacer("’", "'", "‘", "'").Replace(reply))
	for _, re := range claimed {
		if re.MatchString(r) {
			return true
		}
	}
	return false
}

// lookedUp says whether this request has looked anything up yet: some tool
// ran, or the user attached notes to read.
func lookedUp(req Request, msgs []llm.Message) bool {
	return len(req.Notes) > 0 || slices.ContainsFunc(msgs, func(m llm.Message) bool { return m.Role == llm.RoleTool })
}

// holdChars is how much of a reply is held back before it's shown, while
// nothing has been looked up: enough to see whether it opens by giving up.
const holdChars = 160

// streamer passes streamed reply text to emit. With hold, it first keeps
// back the opening of the reply: if that opening gives up without having
// looked ("I don't have any information about…"), the reply will be sent
// back by the nudge, so it's never shown, and the user doesn't watch an
// answer appear and then vanish. Otherwise the held text goes out at once
// and the rest streams as usual. A reply shorter than holdChars isn't
// streamed at all; it arrives whole when the request finishes.
func streamer(emit func(string), hold bool) func(string) {
	if !hold {
		return emit
	}
	var held strings.Builder
	muted := false
	return func(d string) {
		switch {
		case muted:
			return
		case hold:
			held.WriteString(d)
			if held.Len() < holdChars {
				return
			}
			hold = false
			if nudgeFor(held.String(), false) != "" {
				muted = true
				return
			}
			d = held.String()
		}
		emit(d)
	}
}
