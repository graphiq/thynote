package evals

import (
	"context"
	"testing"
)

// Deterministic evals gate every change: `go test ./...`.
func TestTaskExtraction(t *testing.T) {
	sum, err := TaskExtraction()
	if err != nil {
		t.Fatal(err)
	}
	report(t, sum)
}

func TestCalendarContext(t *testing.T) {
	sum, err := CalendarContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	report(t, sum)
}

func report(t *testing.T, sum Summary) {
	t.Helper()
	for _, r := range sum.Results {
		if !r.Passed {
			t.Errorf("%s: %s", r.Name, r.Detail)
		}
	}
}
