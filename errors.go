package dawgsdk

import (
	"fmt"
	"time"
)

// APIError is the base error type returned by every SDK call that hits the
// backend. It carries the HTTP status code (zero for non-HTTP failures, e.g.
// connection errors), a short human-readable message, and the optional
// underlying error (network error, JSON decode error, etc).
//
// Specialised errors below embed *APIError so callers can do:
//
//	var apiErr *dawgsdk.APIError
//	if errors.As(err, &apiErr) && apiErr.StatusCode == 502 {
//	    // ...
//	}
//
// or match a more specific type when the API contract distinguishes it:
//
//	var rl *dawgsdk.RateLimitError
//	if errors.As(err, &rl) { ... }
type APIError struct {
	StatusCode int
	Message    string
	Err        error
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if e.StatusCode != 0 {
		return fmt.Sprintf("dawg-sdk: %d %s", e.StatusCode, e.Message)
	}
	return "dawg-sdk: " + e.Message
}

func (e *APIError) Unwrap() error { return e.Err }

// AuthError is returned on HTTP 401 — the API key was missing or rejected.
type AuthError struct {
	*APIError
}

func (e *AuthError) Error() string {
	return "dawg-sdk: invalid API key"
}

// RateLimitError is returned on HTTP 429. RetryAfter carries the server-hinted
// wait duration (parsed from response body field detail.retry_after_seconds,
// defaulting to 60s when absent).
type RateLimitError struct {
	*APIError
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("dawg-sdk: rate limit exceeded, retry after %s", e.RetryAfter)
}

// BrowserNotReadyError is returned by the BaaS client when a newly-allocated
// browser doesn't report a usable CDP endpoint within the configured ready
// timeout. Waited records how long the polling loop ran before giving up.
type BrowserNotReadyError struct {
	*APIError
	Waited time.Duration
}

func (e *BrowserNotReadyError) Error() string {
	return fmt.Sprintf("dawg-sdk: browser not ready after %s", e.Waited)
}

// JobTimeoutError is returned by Job.Wait when the supplied context expires
// before the server reports a terminal job status.
type JobTimeoutError struct {
	*APIError
	JobID  string
	Waited time.Duration
}

func (e *JobTimeoutError) Error() string {
	return fmt.Sprintf("dawg-sdk: job %s not completed after %s", e.JobID, e.Waited)
}
