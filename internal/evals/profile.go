package evals

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"thynote/internal/notes"
	"thynote/internal/tasks"
)

// A realistic profile: the mess a real notes app holds, seeded under every
// case when Profile is "realistic". Cases written against an empty database
// pass while real use fails: a bug where notes mentioning "due" were offered
// as the answer to "what tasks are due soon" passed every eval and was found
// in five minutes of real use. So the background is full of what confuses a
// model: journals, meeting notes with action items and deadlines, TODOs,
// dates, long notes, notes in folders.
//
// It must never hold what a case looks for, or what a case says the reply
// must not mention: TestBackgroundAvoidsCaseFacts checks that against the
// case files. It never touches the recent past (every note is a week old or
// more) or the next few weeks of tasks, so "what did I edit today" and
// "anything due tomorrow" keep their answers.

// Profile is "" (each case alone) or "realistic" (cases on the background).
var Profile string

// Runs is how many times each agent case runs; a case's score is passes
// out of Runs, so one noisy miss doesn't read as a regression.
var Runs = 1

type bgNote struct {
	title, folder, text string
	daysAgo             int
}

// background is the profile's notes, the same on every call.
func background() []bgNote {
	r := rand.New(rand.NewSource(7))
	pick := func(pool []string, n int) []string {
		out := make([]string, 0, n)
		for _, i := range r.Perm(len(pool))[:min(n, len(pool))] {
			out = append(out, pool[i])
		}
		return out
	}
	var out []bgNote
	base := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)

	// Daily logs: mundane days, with deadlines, TODOs and dates mixed in.
	for i := 0; i < 70; i++ {
		day := base.AddDate(0, 0, i*5)
		var b strings.Builder
		for _, s := range pick(dailyPool, 4+r.Intn(3)) {
			b.WriteString(s + " ")
		}
		if i%3 == 0 {
			b.WriteString("\n\n- [ ] " + pick(todoPool, 1)[0] + "\n- [x] " + pick(todoPool, 1)[0])
		}
		out = append(out, bgNote{"Daily log " + day.Format("2006-01-02"), "Archive/Logs", strings.TrimSpace(b.String()), 8 + i*4})
	}
	// Meeting notes with action items, owners and due dates.
	for i, topic := range meetingTopics {
		var b strings.Builder
		fmt.Fprintf(&b, "Attendees: %s.\n\n", strings.Join(pick(people, 3), ", "))
		for _, s := range pick(meetingPool, 3) {
			b.WriteString(s + "\n\n")
		}
		b.WriteString("Action items:\n")
		for _, s := range pick(actionPool, 3) {
			b.WriteString("- " + strings.Replace(s, "{who}", pick(people, 1)[0], 1) + "\n")
		}
		out = append(out, bgNote{fmt.Sprintf("Meeting: %s", topic), "Office/Meetings", b.String(), 9 + i*6})
	}
	// Course and study notes.
	for i, c := range courses {
		out = append(out, bgNote{c[0], "Archive/Courses", c[1] + "\n\n" + strings.Join(pick(studyPool, 3), " "), 30 + i*7})
	}
	// Recipes.
	for i, rc := range recipes {
		out = append(out, bgNote{"Cooking: " + rc[0], "Recipes", "Ingredients: " + rc[1] + "\n\nSteps: " + rc[2], 15 + i*9})
	}
	// Reading notes.
	for i, bk := range books {
		out = append(out, bgNote{"Reading: " + bk[0], "Reading", bk[1] + "\n\n" + strings.Join(pick(readingPool, 2), " "), 12 + i*11})
	}
	// Long notes: thousands of characters of unremarkable text.
	for i, title := range longTitles {
		var b strings.Builder
		for k := 1; b.Len() < 6000+i*1500; k++ {
			fmt.Fprintf(&b, "Section %d. %s\n\n", k, strings.Join(pick(longPool, 3), " "))
		}
		out = append(out, bgNote{title, "Archive", b.String(), 40 + i*13})
	}
	// Odds and ends.
	out = append(out, misc...)
	return out
}

// seedBackground adds the profile to a case's database. It returns the ids
// of the notes and tasks it made, so a case checks only its own.
func seedBackground(ctx context.Context, db *sql.DB, ns *notes.Service, ts *tasks.Service, now time.Time) (map[string]bool, error) {
	ids := map[string]bool{} // note and task ids (uuids never collide)
	for _, n := range background() {
		created, err := ns.CreateFromText(ctx, n.title, n.text, n.folder)
		if err != nil {
			return nil, err
		}
		ids[created.ID] = true
		at := now.AddDate(0, 0, -n.daysAgo).UnixMilli()
		if _, err := db.ExecContext(ctx, `UPDATE notes SET updated_at = ?, created_at = ? WHERE id = ?`, at, at, created.ID); err != nil {
			return nil, err
		}
	}
	for _, t := range bgTasks {
		var due *tasks.When
		if t.days != 0 {
			due = &tasks.When{At: dayAt(now, t.days)}
		}
		added, err := ts.Add(ctx, t.text, due, "", tasks.SourceManual)
		if err != nil {
			return nil, err
		}
		ids[added.ID] = true
		if t.done {
			ts.SetDone(ctx, added.ID, true)
		}
	}
	return ids, nil
}

// Background tasks: one overdue, one undated, one finished, the rest well
// into the future (past anything a case asks about: "tomorrow", "this
// week", "next three days").
var bgTasks = []struct {
	text string
	days int
	done bool
}{
	{"Return the drill to Omar", -6, false},
	{"Sort the photo archive", 0, false},
	{"Renew the car insurance", 48, false},
	{"Book the boiler service", 63, false},
	{"Order new running shoes", 75, false},
	{"Clean the gutters", 90, false},
	{"Send thank-you cards", -20, true},
}

var dailyPool = []string{
	"Slow morning, coffee on the balcony.",
	"Spent most of the afternoon refactoring the parser module.",
	"Need to finish the grant draft by Friday.",
	"The deadline for the conference abstract is the end of the month.",
	"Called Priya about the spec walkthrough; we moved it to Thursday at 3pm.",
	"Paid the electricity bill on the 12th.",
	"Long walk by the river, saw herons again.",
	"Read two chapters of the history book before bed.",
	"Sprint planning ran over; three tasks slipped to next week.",
	"The release is due at the end of the quarter, which feels tight.",
	"Fixed the flaky test in the sync service, finally.",
	"Rain all day, stayed in and tidied the desk.",
	"Watched a documentary about deep sea fish.",
	"Lunch with Daniel, he's moving to Lyon in spring.",
	"Repotted the fig tree; it looks unhappy.",
	"Cooked a big pot of chili for the week.",
	"Wrote 800 words of the novel draft.",
	"The car made a rattling noise again, need to get it checked.",
	"Went through pull requests for an hour, mostly small fixes.",
	"Tried a new climbing route at the bouldering hall.",
	"Mostly admin today: emails, forms, filing.",
	"Thinking about switching the blog to a static site.",
}

var todoPool = []string{
	"back up the laptop", "clean out the fridge", "reply to the newsletter survey", "fix the bike chain",
	"print the train tickets for Lyon", "update the CV", "water the balcony plants", "archive old tax papers",
}

var people = []string{"Priya", "Daniel", "Mei", "Tomás", "Aisha", "Jonas", "Lena", "Kofi"}

var meetingTopics = []string{
	"sync service rollout", "Q3 planning", "design critique: search page", "onboarding revamp", "incident retro 14 May",
	"hiring loop for backend role", "mobile sync bugs", "analytics dashboard", "accessibility audit", "API versioning",
	"customer interviews recap", "performance week", "data retention policy", "release checklist", "team offsite ideas",
	"pricing experiment", "docs overhaul", "on-call rotation", "error tracking", "plans for next half",
}

var meetingPool = []string{
	"We went through the open issues and agreed most can wait.",
	"Main concern is the deadline: the current plan has no slack at all.",
	"Decision: ship behind a flag first, then widen the rollout.",
	"The metrics look fine but nobody trusts the dashboard yet.",
	"Long discussion about naming; no conclusion.",
	"We'll revisit this after the next release is out.",
	"Agreed to cut scope rather than move the date.",
	"Support tickets went up after the last change; needs a look.",
}

var actionPool = []string{
	"{who} drafts the spec, due next sprint",
	"{who} checks the logs for the timeout errors",
	"{who} writes the migration plan by end of month",
	"{who} sets up the follow-up meeting",
	"{who} updates the runbook",
	"{who} checks the contract terms before the 20th",
	"{who} collects feedback from the pilot users",
}

var courses = [][2]string{
	{"Signals lecture 4: Fourier series", "Any periodic signal can be written as a sum of sines and cosines. Coefficients come from integrating over one period."},
	{"Signals lecture 5: sampling", "Sample at more than twice the highest frequency or aliasing folds high frequencies down."},
	{"History of Rome: the Republic", "Two consuls elected each year; the Senate advised. The Gracchi brothers pushed land reform."},
	{"History of Rome: the Empire", "Augustus kept the forms of the Republic while holding real power."},
	{"Statistics: hypothesis tests", "A p-value is the chance of data this extreme if the null hypothesis holds, not the chance it's true."},
	{"Statistics: regression", "Least squares minimises the sum of squared residuals. Check the residual plot before trusting it."},
	{"Compilers: lexing", "A lexer turns characters into tokens; regular expressions describe each token kind."},
	{"Compilers: parsing", "Recursive descent works for LL grammars; left recursion has to be rewritten."},
	{"Economics: supply and demand", "Price settles where supply meets demand; a price ceiling below it causes shortages."},
	{"Music theory: intervals", "A perfect fifth is seven semitones. Inverting it gives a perfect fourth."},
}

var studyPool = []string{
	"Go over this before the midterm.",
	"Exercise set 3 is due on the Monday after.",
	"The textbook explains this better in chapter 6.",
	"Ask about this in office hours.",
	"Worked example on the slides, page 14.",
}

var recipes = [][3]string{
	{"lentil soup", "red lentils, onion, carrot, cumin, stock, lemon", "Soften the onion and carrot, add lentils and stock, simmer 20 minutes, blend half, finish with lemon."},
	{"miso salmon", "salmon, white miso, mirin, soy sauce", "Marinate 30 minutes, grill until the top caramelises."},
	{"chickpea curry", "chickpeas, coconut cream, tomatoes, garam masala, spinach", "Fry spices, add tomatoes and chickpeas, then coconut cream, wilt spinach at the end."},
	{"focaccia", "flour, water, yeast, salt, olive oil, rosemary", "Long cold rise overnight, dimple with oil, bake hot until golden."},
	{"pesto gnocchi", "basil, pine nuts, parmesan, garlic, olive oil, gnocchi", "Blend the pesto, loosen with cooking water, toss off the heat."},
	{"tomato salad", "tomatoes, red onion, olive oil, vinegar, oregano", "Salt the tomatoes first, dress just before serving."},
}

var books = [][2]string{
	{"The Pragmatic Programmer", "Don't live with broken windows. Tracer bullets: build a thin end-to-end slice first."},
	{"Thinking, Fast and Slow", "System 1 is fast and intuitive, System 2 slow and deliberate. Anchoring skews estimates."},
	{"Sapiens", "Shared myths let large groups of strangers cooperate."},
	{"Deep Work", "Schedule blocks of distraction-free focus; treat shallow work as the exception."},
	{"The Design of Everyday Things", "Affordances and signifiers: a door should show whether to push or pull."},
	{"Atomic Habits", "Make it obvious, attractive, easy and satisfying. Habits compound like interest."},
	{"Dune", "Fear is the mind-killer. Spice, politics and ecology tangled together."},
	{"Project Hail Mary", "A lone astronaut, an alien friend, and a lot of improvised science."},
}

var readingPool = []string{
	"Worth rereading the middle chapters.",
	"Borrowed from Mei, give it back.",
	"A few ideas here for the team retro.",
	"Started strong, dragged near the end.",
}

var longTitles = []string{
	"Thesis literature survey", "Novel draft: part one", "Novel draft: part two", "Home renovation log",
	"Language learning journal", "Garden diary",
}

var longPool = []string{
	"The morning light changes the whole room once the curtains are open.",
	"Most of the sources agree on the broad picture but disagree on the dates.",
	"She waited at the station longer than she meant to, watching the boards.",
	"We sanded the old floorboards and found a coin from the sixties.",
	"Practised the past tense verbs again; the irregular ones still trip me up.",
	"The tomatoes finally ripened, though the slugs got to half of them.",
	"A second reading suggests the argument rests on a single small study.",
	"The paint took three coats to cover the dark green.",
	"He never answered the letter, and after a while she stopped checking.",
	"Vocabulary practice: twenty new words, kept about half.",
	"Planted garlic along the fence for next summer.",
	"The chapter needs a stronger ending; right now it just stops.",
}

var misc = []bgNote{
	{"Ideas", "", "- an app that tracks plant watering\n- a board game about trains\n- write a short story set in a lighthouse", 33},
	{"Car maintenance log", "", "Oil change at 82,000 km. Tyres rotated in spring. Next service due at 95,000 km.", 120},
	{"Wishlist", "", "- noise-cancelling headphones\n- a better office chair\n- a cast iron pan", 58},
	{"Gift ideas", "", "Mei: a nice notebook. Daniel: a guide to Lyon. Kofi: coffee beans.", 77},
	{"Quotes", "", "\"The best way out is always through.\" \"Simplicity is prerequisite for reliability.\"", 140},
	{"Conference talk outline", "Office", "1. Why sync is hard 2. Our approach 3. What broke 4. What we'd do again. Slides due two weeks before the event.", 66},
	{"Movie list", "", "To watch: Stalker, Paris Texas, In the Mood for Love, Spirited Away.", 101},
	{"Home network notes", "", "Router is in the hallway cupboard. The printer gets a fixed address so the laptops find it.", 150},
}
