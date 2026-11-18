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
	`(?:check|look at|look in|refer to)\s+your\s+(?:notes|calendar|schedule|records|files)|` +
	// Asking the user for what a tool would show: "I can't unmark it without
	// seeing the task details. Could you provide more information?"
	`without\s+(?:seeing|looking at|knowing|access to)|` +
	`(?:could|can|would)\s+you\s+(?:please\s+)?(?:provide|tell me|give me|share|specify|clarify|let me know)\s+(?:more|the|which|what|exactly))`)

// promised is a reply that announces an action instead of taking it ("I'll
// mark the task as done.") with no tool call: the user asked, so the model
// should act. Offers ("I'll add it if you want") are left alone: pushing
// those made the model change things nobody asked for.
var (
	promised = regexp.MustCompile(`\bi(?:'ll| will|'m going to| am going to)\s+(?:now\s+)?(?:mark|tick|check off|add|create|update|move|rename|change|delete|remove|set|file|unmark|reopen)\b`)
	offered  = regexp.MustCompile(`\b(?:if you(?:'d)? (?:like|want)|would you like|do you want|should i|shall i)\b`)
	// sentenceBreak splits a reply into sentences for promisedAction.
	sentenceBreak = regexp.MustCompile(`[.!?\n]+`)
)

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
	if promisedAction(r) {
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

// A reply can also name the wrong place: tasks went to the Tasks page, and
// the reply says they're in the note, which is still empty.
var putInNote = regexp.MustCompile(`\b(?:added|written|wrote|put|saved|inserted|appended|included)\b[^\n]{0,80}\b(?:to|in|into)\s+(?:(?:your|the|this|that|my|open)\s+)*note\b`)

const noteClaimMessage = "No note was changed: what you added is on the Tasks page. Answer again and say plainly that it's on the Tasks page and the note wasn't changed."

// NotInNoteNotice is appended when a reply still says so.
const NotInNoteNotice = "\n\n(These are on the Tasks page. The note wasn't changed.)"

// claimsNoteWrite: some sentence says something went into a note.
func claimsNoteWrite(reply string) bool {
	r := strings.ToLower(strings.NewReplacer("’", "'", "‘", "'").Replace(reply))
	for _, s := range sentenceBreak.Split(r, -1) {
		if putInNote.MatchString(s) && !strings.Contains(s, "n't") && !strings.Contains(s, " not ") {
			return true
		}
	}
	return false
}

// wroteNote: one of these actions really changed a note's text.
func wroteNote(actions []Action) bool {
	return slices.ContainsFunc(actions, func(a Action) bool {
		switch a.Tool {
		case "append_to_note", "replace_in_note", "rewrite_note", "create_note":
			return true
		}
		return false
	})
}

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

// promisedAction: a sentence announces an action and doesn't make it an
// offer. Only that sentence counts: "I'll mark it done. Let me know if you'd
// like anything else" is a promise; "I'll add it if you want" is an offer.
func promisedAction(reply string) bool {
	for _, sentence := range sentenceBreak.Split(reply, -1) {
		if promised.MatchString(sentence) && !offered.MatchString(sentence) {
			return true
		}
	}
	return false
}

// A nudged reply is never shown, so a limit it stated ("I can't empty the
// trash. Would you like me to list it?") must survive the retry: after
// doing the lookup the model tends to answer only that, and the user never
// hears the request itself can't be done. keepLimit carries the sentence
// over when the final reply drops it.
var (
	statesLimit = regexp.MustCompile(`^\s*i\s+(?:can't|cannot|can not|am unable to|'m unable to|am not able to|'m not able to)\s+\S`)
	saysLimit   = regexp.MustCompile(`(?i)\b(?:can't|cannot|can not|unable|not able|isn't possible|not possible)\b`)
	sentence    = regexp.MustCompile(`[^.!?\n]+[.!?]?`)
)

// limitSentence returns the reply's first sentence saying what the
// assistant can't do, or "". Not "I can't find / access your notes": those
// are what the nudge exists to correct.
func limitSentence(reply string) string {
	for _, s := range sentence.FindAllString(reply, -1) {
		r := strings.ToLower(strings.NewReplacer("’", "'", "‘", "'").Replace(s))
		if !statesLimit.MatchString(r) || claimsMissing.MatchString(r) || slices.ContainsFunc(gaveUp, func(re *regexp.Regexp) bool { return re.MatchString(r) }) {
			continue
		}
		return strings.TrimSpace(s)
	}
	return ""
}

func keepLimit(limit, reply string) string {
	if limit == "" || saysLimit.MatchString(strings.NewReplacer("’", "'").Replace(reply)) {
		return reply
	}
	return limit + " " + strings.TrimSpace(reply)
}
