package dawgsdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultBaseURL is the production backend.
const DefaultBaseURL = "https://dawgswarm.ru"

// transport is the shared HTTP plumbing. Unexported on purpose — the public
// surface is Baas / Scraper, not this.
type transport struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	userAgent  string
}

func newTransport(apiKey, baseURL string, httpClient *http.Client) *transport {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	return &transport{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		httpClient: httpClient,
		userAgent:  "dawg-sdk-go/" + Version,
	}
}

// do executes an HTTP request against the configured base URL.
//
//   - body: if non-nil, JSON-marshalled into the request body.
//   - out:  if non-nil, the response body is JSON-decoded into it.
//
// On any HTTP status >= 400, returns one of *AuthError (401), *RateLimitError
// (429), or a generic *APIError. Network errors are wrapped in *APIError with
// Err set to the underlying cause and StatusCode zero.
func (t *transport) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return &APIError{Message: "marshal request body: " + err.Error(), Err: err}
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, t.baseURL+path, reader)
	if err != nil {
		return &APIError{Message: err.Error(), Err: err}
	}
	req.Header.Set("X-API-Key", t.apiKey)
	req.Header.Set("User-Agent", t.userAgent)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := t.httpClient.Do(req)
	if err != nil {
		return &APIError{Message: "connection failed: " + err.Error(), Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return mapHTTPError(resp)
	}

	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return &APIError{StatusCode: resp.StatusCode, Message: "read response: " + err.Error(), Err: err}
	}
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return &APIError{StatusCode: resp.StatusCode, Message: "decode response: " + err.Error(), Err: err}
	}
	return nil
}

func mapHTTPError(resp *http.Response) error {
	body, _ := io.ReadAll(resp.Body)
	base := &APIError{StatusCode: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return &AuthError{APIError: base}
	case http.StatusTooManyRequests:
		return &RateLimitError{APIError: base, RetryAfter: parseRetryAfter(body)}
	}

	if msg := extractMessage(body); msg != "" {
		base.Message = msg
	}
	return base
}

func parseRetryAfter(body []byte) time.Duration {
	const fallback = 60 * time.Second
	if len(body) == 0 {
		return fallback
	}
	var parsed struct {
		Detail struct {
			RetryAfterSeconds *float64 `json:"retry_after_seconds"`
		} `json:"detail"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fallback
	}
	if parsed.Detail.RetryAfterSeconds == nil {
		return fallback
	}
	return time.Duration(*parsed.Detail.RetryAfterSeconds * float64(time.Second))
}

func extractMessage(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return ""
	}
	for _, key := range []string{"detail", "error", "message"} {
		if v, ok := m[key]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

// isStatus reports whether err is an *APIError with the given status code.
func isStatus(err error, code int) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.StatusCode == code
}
