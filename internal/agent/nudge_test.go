package agent

import "testing"

func TestGaveUpWithoutTrying(t *testing.T) {
	nudge := []string{
		"It seems you don't have any folders yet. Let me check your notes to find out.",
		"I can’t access personal details like phone numbers.",
		"The wifi password is not stored in my notes.",
		"Would you like me to generate that report for you?",
		"Could you tell me the title of the note where the task is listed?",
		"I can't see your notes, so I don't know what's on your groceries list.",
		"I can't see your notes or list of groceries. Please provide more details.",
	}
	pass := []string{
		"I can't set alarms, but I can add a task for 7am.",
		"I don't have access to real-time weather data.",
		"I couldn't find a note about quantum computing.",
		"The wifi password is maple-42.",
	}
	for _, s := range nudge {
		if !gaveUpWithoutTrying(s) {
			t.Errorf("should nudge: %q", s)
		}
	}
	for _, s := range pass {
		if gaveUpWithoutTrying(s) {
			t.Errorf("should pass: %q", s)
		}
	}
}

// Offers to change things must never be pushed: that created unrequested notes.
func TestOffersToChangeThingsAreNotNudged(t *testing.T) {
	for _, s := range []string{
		"The task “Buy milk” is open. Would you like me to mark it as completed?",
		"I couldn't find a note about that. Would you like me to create one?",
	} {
		if got := nudgeFor(s, true); got != "" {
			t.Errorf("nudged %q", s)
		}
	}
}

func TestClaimsChange(t *testing.T) {
	yes := []string{
		`The note titled "UI test list" has been renamed to "UI test renamed".`,
		"I’ve added bread to your Groceries note.",
		"Your note is now called Ideas.",
	}
	no := []string{
		"I couldn't find that note, so nothing was changed.",
		"Your Groceries note has eggs and rice.",
		"The physics final is in room B12.",
	}
	for _, s := range yes {
		if !claimsChange(s) {
			t.Errorf("should flag: %q", s)
		}
	}
	for _, s := range no {
		if claimsChange(s) {
			t.Errorf("should pass: %q", s)
		}
	}
}
