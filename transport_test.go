package dawgsdk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestTransport(t *testing.T, h http.HandlerFunc) (*transport, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return newTransport("test-key", srv.URL, srv.Client()), srv
}

func TestTransport_Success_DecodesResponse(t *testing.T) {
	type echo struct {
		OK   bool   `json:"ok"`
		Echo string `json:"echo"`
	}
	tx, _ := newTestTransport(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-API-Key"); got != "test-key" {
			t.Errorf("X-API-Key = %q", got)
		}
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "dawg-sdk-go/") {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		_ = json.NewEncoder(w).Encode(echo{OK: true, Echo: "hi"})
	})
	var out echo
	if err := tx.do(context.Background(), http.MethodGet, "/api/v1/ping", nil, &out); err != nil {
		t.Fatalf("do: %v", err)
	}
	if !out.OK || out.Echo != "hi" {
		t.Fatalf("decoded = %+v", out)
	}
}

func TestTransport_SendsJSONBody(t *testing.T) {
	tx, _ := newTestTransport(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if got["url"] != "https://example.com" {
			t.Errorf("body = %v", got)
		}
		w.WriteHeader(http.StatusOK)
	})
	body := map[string]any{"url": "https://example.com"}
	if err := tx.do(context.Background(), http.MethodPost, "/api/v1/scrape", body, nil); err != nil {
		t.Fatalf("do: %v", err)
	}
}

func TestTransport_401_AuthError(t *testing.T) {
	tx, _ := newTestTransport(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	err := tx.do(context.Background(), http.MethodGet, "/", nil, nil)
	var authErr *AuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("err = %v", err)
	}
	if authErr.StatusCode != 401 {
		t.Errorf("StatusCode = %d", authErr.StatusCode)
	}
}

func TestTransport_429_ParsesRetryAfter(t *testing.T) {
	tx, _ := newTestTransport(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"detail":{"retry_after_seconds":42}}`)
	})
	err := tx.do(context.Background(), http.MethodGet, "/", nil, nil)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v", err)
	}
	if rl.RetryAfter != 42*time.Second {
		t.Errorf("RetryAfter = %s", rl.RetryAfter)
	}
}

func TestTransport_429_FallbackRetryAfter(t *testing.T) {
	tx, _ := newTestTransport(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	err := tx.do(context.Background(), http.MethodGet, "/", nil, nil)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v", err)
	}
	if rl.RetryAfter != 60*time.Second {
		t.Errorf("RetryAfter = %s, want default 60s", rl.RetryAfter)
	}
}

func TestTransport_5xx_GenericAPIError(t *testing.T) {
	tx, _ := newTestTransport(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"detail":"upstream timeout"}`)
	})
	err := tx.do(context.Background(), http.MethodGet, "/", nil, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.StatusCode != 502 {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
	if !strings.Contains(apiErr.Error(), "upstream timeout") {
		t.Errorf("err message missing body detail: %q", apiErr.Error())
	}
}

func TestTransport_IsStatus(t *testing.T) {
	tx, _ := newTestTransport(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	err := tx.do(context.Background(), http.MethodGet, "/", nil, nil)
	if !isStatus(err, http.StatusBadGateway) {
		t.Fatal("isStatus(502) = false")
	}
	if isStatus(err, http.StatusUnauthorized) {
		t.Fatal("isStatus(401) = true, want false")
	}
}

func TestTransport_NetworkError(t *testing.T) {
	tx := newTransport("k", "http://127.0.0.1:1", nil)
	err := tx.do(context.Background(), http.MethodGet, "/", nil, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.Err == nil {
		t.Error("APIError.Err should wrap network error")
	}
}

func TestTransport_ContextCancelled(t *testing.T) {
	tx, _ := newTestTransport(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := tx.do(ctx, http.MethodGet, "/", nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestNewTransport_TrimsTrailingSlash(t *testing.T) {
	tx := newTransport("k", "https://example.com/", nil)
	if tx.baseURL != "https://example.com" {
		t.Errorf("baseURL = %q", tx.baseURL)
	}
}

func TestNewTransport_DefaultBaseURL(t *testing.T) {
	tx := newTransport("k", "", nil)
	if tx.baseURL != DefaultBaseURL {
		t.Errorf("baseURL = %q", tx.baseURL)
	}
}
