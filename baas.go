package dawgsdk

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Baas allocates and releases cloud browser instances. A single Baas tracks
// at most one active session — create multiple Baas instances to run
// browsers in parallel.
//
// Methods that touch the active session (Create, Release, Session) are
// guarded by an internal mutex, so concurrent use does not race. Callers
// should still serialise their own logic: e.g. don't call Create and
// Release concurrently — the result is unpredictable.
type Baas struct {
	apiKey       string
	baseURL      string
	httpClient   *http.Client
	readyTimeout time.Duration
	pollInterval time.Duration

	tx *transport

	mu      sync.Mutex
	session *Session
}

// BaasOption configures a Baas at construction time.
type BaasOption func(*Baas)

// BaasBaseURL overrides the default backend ([DefaultBaseURL]). The WS URL
// returned by Create derives its ws://-or-wss:// scheme from this.
func BaasBaseURL(u string) BaasOption {
	return func(c *Baas) { c.baseURL = u }
}

// BaasHTTPClient sets a custom *http.Client.
func BaasHTTPClient(h *http.Client) BaasOption {
	return func(c *Baas) { c.httpClient = h }
}

// BaasReadyTimeout overrides how long Create polls for a usable CDP endpoint
// before returning *BrowserNotReadyError. Default 60s.
func BaasReadyTimeout(d time.Duration) BaasOption {
	return func(c *Baas) { c.readyTimeout = d }
}

// BaasPollInterval overrides the gap between warmup polls. Default 2s.
func BaasPollInterval(d time.Duration) BaasOption {
	return func(c *Baas) { c.pollInterval = d }
}

// Session holds the identifiers of an active browser plus the ready-to-use
// CDP WebSocket URL.
type Session struct {
	BrowserID      string
	SessionID      string
	EphemeralToken string
	WSURL          string
}

// CreateRequest is the input to Baas.Create. All fields are optional.
type CreateRequest struct {
	Proxy *Proxy
	Geo   *Geo
}

// NewBaas constructs a Baas. apiKey is the X-API-Key header value.
func NewBaas(apiKey string, opts ...BaasOption) *Baas {
	c := &Baas{
		apiKey:       apiKey,
		readyTimeout: 60 * time.Second,
		pollInterval: 2 * time.Second,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	c.tx = newTransport(apiKey, c.baseURL, c.httpClient)
	return c
}

// createResponse handles both the wrapped ({"data": {...}}) and flat
// response shapes, and the camelCase/snake_case duality the backend has
// been known to produce.
type createResponse struct {
	Data *sessionPayload `json:"data,omitempty"`
	sessionPayload
}

type sessionPayload struct {
	BrowserID        string `json:"browserId"`
	BrowserIDSnake   string `json:"browser_id"`
	SessionID        string `json:"sessionId"`
	SessionIDSnake   string `json:"session_id"`
	EphemeralToken   string `json:"ephemeralToken"`
	EphemeralTokenSC string `json:"ephemeral_token"`
}

func (s sessionPayload) browserID() string {
	if s.BrowserID != "" {
		return s.BrowserID
	}
	return s.BrowserIDSnake
}

func (s sessionPayload) sessionID() string {
	if s.SessionID != "" {
		return s.SessionID
	}
	return s.SessionIDSnake
}

func (s sessionPayload) token() string {
	if s.EphemeralToken != "" {
		return s.EphemeralToken
	}
	return s.EphemeralTokenSC
}

// Create allocates a browser and blocks until it reports a usable CDP
// endpoint. Returns a Session whose WSURL is ready to hand to a CDP client.
//
// Polling honours the parent ctx (cancellation aborts immediately) as well
// as the client's ReadyTimeout/PollInterval. On timeout returns
// *BrowserNotReadyError.
//
// Calling Create when a session is already active overwrites it; the
// previous session is not released automatically. Call Release first.
func (c *Baas) Create(ctx context.Context, req CreateRequest) (*Session, error) {
	payload := map[string]any{}
	if req.Proxy != nil {
		payload["proxy"] = req.Proxy.toPayload()
	}
	if req.Geo != nil {
		payload["geo"] = req.Geo.toPayload()
	}
	var body any
	if len(payload) > 0 {
		body = payload
	}

	var raw createResponse
	if err := c.tx.do(ctx, http.MethodPost, "/api/v1/browsers", body, &raw); err != nil {
		return nil, err
	}

	chosen := raw.sessionPayload
	if raw.Data != nil {
		chosen = *raw.Data
	}

	sess := &Session{
		BrowserID:      chosen.browserID(),
		SessionID:      chosen.sessionID(),
		EphemeralToken: chosen.token(),
	}
	wsURL, err := c.waitReady(ctx, sess)
	if err != nil {
		return nil, err
	}
	sess.WSURL = wsURL

	c.mu.Lock()
	c.session = sess
	c.mu.Unlock()

	return sess, nil
}

// Release returns the active browser to the pool. No-op (returns nil) if
// there is no active session. After a successful Release, Session returns nil.
func (c *Baas) Release(ctx context.Context) error {
	c.mu.Lock()
	s := c.session
	c.mu.Unlock()
	if s == nil || s.SessionID == "" {
		return nil
	}
	return c.ReleaseSession(ctx, s.SessionID)
}

// ReleaseSession releases a browser by session id, whether or not this client
// created it. Pair it with ListSessions to reclaim sessions whose id was lost
// (crashed worker, restarted process) instead of waiting out the farm's
// inactivity timeout. Clears the active session if the id matches it.
func (c *Baas) ReleaseSession(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	err := c.tx.do(ctx, http.MethodDelete, "/api/v1/browsers/"+sessionID, nil, nil)
	c.mu.Lock()
	if c.session != nil && c.session.SessionID == sessionID {
		c.session = nil
	}
	c.mu.Unlock()
	return err
}

// SessionInfo describes one server-side browser session. This is account
// state, not client state: sessions started by other processes appear here too.
type SessionInfo struct {
	ID                string     `json:"id"`
	BrowserInstanceID string     `json:"browserInstanceId"`
	Status            string     `json:"status"`
	StartedAt         time.Time  `json:"startedAt"`
	LastActivityAt    time.Time  `json:"lastActivityAt"`
	TerminatedAt      *time.Time `json:"terminatedAt"`
	TotalMinutes      float64    `json:"totalMinutes"`
}

// ListSessions returns the API key owner's live browser sessions (ACTIVE and
// IDLE), newest first.
//
//	sessions, _ := c.ListSessions(ctx)
//	for _, s := range sessions {
//	    _ = c.ReleaseSession(ctx, s.ID)
//	}
func (c *Baas) ListSessions(ctx context.Context) ([]SessionInfo, error) {
	var raw struct {
		Data []SessionInfo `json:"data"`
	}
	if err := c.tx.do(ctx, http.MethodGet, "/api/v1/browsers", nil, &raw); err != nil {
		return nil, err
	}
	return raw.Data, nil
}

// Close is currently a no-op. Reserved for future state teardown.
func (c *Baas) Close() error { return nil }

// Session returns a copy of the most recently created session, or nil if
// none is active.
func (c *Baas) Session() *Session {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil {
		return nil
	}
	cp := *c.session
	return &cp
}

type versionResponse struct {
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

func (c *Baas) waitReady(ctx context.Context, sess *Session) (string, error) {
	start := time.Now()
	deadline := start.Add(c.readyTimeout)

	for {
		var v versionResponse
		err := c.tx.do(ctx, http.MethodGet, "/dawg/baas/"+sess.BrowserID+"/json/version", nil, &v)
		if err == nil {
			if ws := c.buildWSURL(sess, v.WebSocketDebuggerURL); ws != "" {
				return ws, nil
			}
		} else if !isStatus(err, http.StatusBadGateway) {
			return "", err
		}

		if time.Now().After(deadline) {
			break
		}

		select {
		case <-ctx.Done():
			return "", &BrowserNotReadyError{
				APIError: &APIError{Err: ctx.Err()},
				Waited:   time.Since(start),
			}
		case <-time.After(c.pollInterval):
		}
	}
	return "", &BrowserNotReadyError{
		APIError: &APIError{},
		Waited:   time.Since(start),
	}
}

// buildWSURL mirrors the Python SDK's URL construction. Returns "" if the
// devtools path is missing (caller should keep polling).
func (c *Baas) buildWSURL(sess *Session, debuggerURL string) string {
	const marker = "/devtools/"
	idx := strings.Index(debuggerURL, marker)
	if idx < 0 {
		return ""
	}
	devtoolsPath := debuggerURL[idx+len(marker):]

	base := newTransport("", c.baseURL, nil).baseURL // reuse trim+default behaviour
	wsBase := base
	switch {
	case strings.HasPrefix(wsBase, "https://"):
		wsBase = "wss://" + strings.TrimPrefix(wsBase, "https://")
	case strings.HasPrefix(wsBase, "http://"):
		wsBase = "ws://" + strings.TrimPrefix(wsBase, "http://")
	}

	suffix := "?apiKey=" + c.apiKey
	if sess.EphemeralToken != "" {
		suffix = "?token=" + sess.EphemeralToken
	}
	return wsBase + "/dawg/baas/" + sess.BrowserID + "/devtools/" + devtoolsPath + suffix
}
