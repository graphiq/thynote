package app

import (
	"context"
	"sync"

	"thynote/internal/agent"
)

// uiApprover routes approval requests to the user. The runner emits the
// request as an agent event; the UI answers through AgentAPI.Resolve.
// Whichever side arrives first creates the channel, so ordering can't race.
type uiApprover struct {
	emit func(string, any)

	mu      sync.Mutex
	waiting map[string]chan agent.Decision
}

func newUIApprover(emit func(string, any)) *uiApprover {
	return &uiApprover{emit: emit, waiting: map[string]chan agent.Decision{}}
}

func (u *uiApprover) channel(id string) chan agent.Decision {
	u.mu.Lock()
	defer u.mu.Unlock()
	ch, ok := u.waiting[id]
	if !ok {
		ch = make(chan agent.Decision, 1)
		u.waiting[id] = ch
	}
	return ch
}

func (u *uiApprover) Approve(ctx context.Context, req agent.ApprovalRequest) (agent.Decision, error) {
	ch := u.channel(req.ID)
	defer func() {
		u.mu.Lock()
		delete(u.waiting, req.ID)
		u.mu.Unlock()
	}()
	select {
	case d := <-ch:
		return d, nil
	case <-ctx.Done():
		u.emit("agent:approval-expired", req.ID)
		return agent.Deny, ctx.Err()
	}
}

func (u *uiApprover) resolve(id string, d agent.Decision) {
	select {
	case u.channel(id) <- d:
	default: // already answered
	}
}
