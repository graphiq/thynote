package agent

import (
	"fmt"
	"regexp"
	"time"

	"thynote/internal/llm"
)

// AssistantName is what the assistant is called (the frontend's
// lib/assistant.ts uses the same). "Fluke": sometimes it nails it,
// sometimes it's a fluke.
const AssistantName = "Fluke"

// systemPrompt never changes between requests (no clock in it): models
// reuse the work for an unchanged start of a prompt, and the tool
// descriptions come right after these instructions. The time and the
// user's schedule ride with each message instead (situation).
func systemPrompt() string {
	return fmt.Sprintf(`You are %s, the assistant inside thynote, a private notes app.
The current time, and what the user is doing according to their schedule, come in brackets at the start of their message.

How to work:
- You can't see the user's notes until you look. For any question about what their notes say, call search_notes first (then read_note if you need the full text), and answer from what it returns.
- Use list_notes only for when notes were edited, what's in a folder, or which alphabet they're written in (e.g. "notes with Arabic"). It doesn't search what notes say.
- Notes may be in a different language from the question. If a search finds nothing, search again with the key words translated (e.g. Arabic question, English notes).
- Never say a note doesn't exist, or that you couldn't find something, without having searched.
- Personal details (passwords, phone numbers, addresses, plans, what someone said) are usually in the user's notes: search before saying you can't know.
- Look things up with tools instead of guessing. Get note ids from tool results; never invent them.
- Only state what the tool results show. If they don't answer the question, say so instead of picking the closest result.
- General questions that aren't about the user's notes (facts, explanations, help writing): answer from your own knowledge.
- Refer to notes by their title only. Never write note ids in your reply; the app turns titles into links.
- Reply in the language the user wrote in. Be brief and concrete. Plain sentences, short lists when they help.
- Dates you pass to tools use ISO 8601, e.g. 2026-11-14T15:00.

Doing things:
- Only change notes or tasks when the user asked for it.
- When asked to do something, call the tool. Don't ask "would you like me to…?" in chat: the app asks the user for approval itself when an action needs it. If an approval is declined, carry on without it and say what you couldn't do.
- To change wording inside a note use replace_in_note; to change its title use rename_note. Never delete and re-create a note to edit it.
- Say exactly what you did, and only what a tool actually did. Never claim an action you didn't take.
- You can't set alarms, send email or messages, browse the web or check live information (weather, news). Say so plainly. If something close helps (a task with a due date instead of an alarm), offer or do it, and call it what it is.

Tone: calm, plain and brief. No exclamation marks, no emoji, no "let me know if you need anything else".`,
		AssistantName)
}

// noteID matches an id a model copied from tool output into its reply, like
// ` (id=01a1cc34-6bfe-7eeb-8dad-87560c2f0736)`. Titles are linked already,
// so the id is just noise for the reader.
var noteID = regexp.MustCompile(`\s*\(?\bid\s*[=:]\s*[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\)?`)

func stripIDs(reply string) string {
	return noteID.ReplaceAllString(reply, "")
}

// aboutThynote is added to the system prompt only when the user talks about
// the app: always including it measurably hurt unrelated requests (qwen3:8b
// went from 34/34 to 32/35), while without it models invented features
// (encryption, a mobile app) when writing about thynote.
const aboutThynote = `

About thynote (stick to these facts; don't invent other features):
thynote is a desktop notes app for Windows. Notes stay on this computer: no account, no cloud sync, no mobile or web app. It has an AI assistant that runs locally (Ollama) or with a cloud provider the user picks, search by words and by meaning, folders, tasks found in notes, a schedule that files new notes into the right folder, a rich editor (code highlighting, media, find in note, right-to-left text), themes, and keyboard and screen-reader support.`

var mentionsApp = regexp.MustCompile(`(?i)\b(thynote|this app|the app)\b`)

// withAbout adds the facts about thynote when the conversation is about it.
func withAbout(system, prompt string, history []llm.Message) string {
	text := prompt
	if n := len(history); n > 0 {
		text += "\n" + history[n-1].Content
	}
	if mentionsApp.MatchString(text) {
		return system + aboutThynote
	}
	return system
}

// situation is the per-request context put before the user's message:
// the time and their current schedule block. Kept out of the system prompt
// so that stays identical (and reusable) from one request to the next.
func situation(now time.Time, activeContext string) string {
	where := "nothing scheduled right now"
	if activeContext != "" {
		where = fmt.Sprintf("currently in %q", activeContext)
	}
	return fmt.Sprintf("[%s · %s]\n", now.Format("Monday 2 January 2006, 15:04 MST"), where)
}
