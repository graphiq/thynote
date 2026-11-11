package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// ErrorKind tells callers what they can do about a failure.
type ErrorKind string

const (
	ErrUnavailable  ErrorKind = "unavailable"   // provider unreachable: retry later / start it
	ErrAuth         ErrorKind = "auth"          // missing or bad key: fix settings
	ErrRateLimited  ErrorKind = "rate_limited"  // free-tier quota: wait or switch
	ErrBadRequest   ErrorKind = "bad_request"   // our fault or unsupported model
	ErrContextLimit ErrorKind = "context_limit" // input too large for the model
	ErrTimeout      ErrorKind = "timeout"
)

type Error struct {
	Kind       ErrorKind
	Provider   string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Provider, e.Message)
}

// Retryable reports whether trying again unchanged might succeed.
func (e *Error) Retryable() bool {
	return e.Kind == ErrRateLimited || e.Kind == ErrUnavailable
}

// Hint is a short, user-facing next step.
func (e *Error) Hint() string {
	switch e.Kind {
	case ErrUnavailable:
		if e.Provider == "ollama" {
			return "Ollama isn't reachable. Start it, or pick another model in Settings."
		}
		return "The provider isn't reachable right now. Check your connection."
	case ErrAuth:
		return "The API key is missing or was rejected. Update it in Settings."
	case ErrRateLimited:
		return "Free-tier limit reached. Wait a moment or switch provider."
	case ErrContextLimit:
		return "That was too much text for this model. Try a narrower question."
	case ErrTimeout:
		return "The model took too long to answer."
	default:
		return "The model rejected the request."
	}
}

// AsError extracts an *Error, wrapping unknown errors as unavailable.
func AsError(provider string, err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: ErrTimeout, Provider: provider, Message: "timed out"}
	}
	return &Error{Kind: ErrUnavailable, Provider: provider, Message: err.Error()}
}

// HTTPError maps an HTTP failure onto an ErrorKind.
func HTTPError(provider string, resp *http.Response, body []byte) *Error {
	e := &Error{Provider: provider, Message: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncate(string(body), 300))}
	switch {
	case resp.StatusCode == 401 || resp.StatusCode == 403:
		e.Kind = ErrAuth
	case resp.StatusCode == 429:
		e.Kind = ErrRateLimited
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			e.RetryAfter = time.Duration(s) * time.Second
		}
	case resp.StatusCode == 413:
		e.Kind = ErrContextLimit
	case resp.StatusCode >= 500:
		e.Kind = ErrUnavailable
	default:
		e.Kind = ErrBadRequest
	}
	return e
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
