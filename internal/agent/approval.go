package agent

import (
	"context"

	"thynote/internal/llm"
)

// ApprovalRequest is shown to the user as an inline card. Preview is the
// exact text that would leave the device, or a description of the change.
type ApprovalRequest struct {
	ID      string `json:"id"`
	RunID   string `json:"runId"`
	Tool    string `json:"tool"`
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Preview string `json:"preview"`
}

type Decision string

const (
	Deny       Decision = "deny"
	AllowOnce  Decision = "once"
	AllowInRun Decision = "run" // same tool, rest of this request
)

// Approver asks a human. The app implements it with a UI round trip; evals
// implement it with a script. Returning an error counts as a denial.
type Approver interface {
	Approve(ctx context.Context, req ApprovalRequest) (Decision, error)
}

// gate is why a call needs approval, or "" if it doesn't.
func gate(t Tool, p llm.Profile) string {
	switch {
	case t.Effect == Destructive:
		return "This changes your notes in a way you might not notice to undo."
	case t.Egress && p.Locality == llm.Cloud:
		return "This sends note content to " + p.Name + " (cloud). Once sent, it can't be taken back."
	}
	return ""
}

// ApproverFunc adapts a function.
type ApproverFunc func(ctx context.Context, req ApprovalRequest) (Decision, error)

func (f ApproverFunc) Approve(ctx context.Context, req ApprovalRequest) (Decision, error) {
	return f(ctx, req)
}
