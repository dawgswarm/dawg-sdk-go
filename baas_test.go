package dawgsdk_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

type fakeBaaS struct {
	t                *testing.T
	createBody       []byte
	createResp       []byte
	versionResponses []string

	versionHits atomic.Int32
	deleted     atomic.Int32

	server *httptest.Server
}

func newFakeBaaS(t *testing.T, createResp string, versionResponses []string) *fakeBaaS {
	t.Helper()
	f := &fakeBaaS{
		t:                t,
		createResp:       []byte(createResp),
		versionResponses: versionResponses,
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeBaaS) handle(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/browsers":
		f.createBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(f.createResp)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/json/version"):
		idx := int(f.versionHits.Add(1)) - 1
		if idx >= len(f.versionResponses) {
			idx = len(f.versionResponses) - 1
		}
		body := f.versionResponses[idx]
		if strings.HasPrefix(body, "502:") {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, body[len("502:"):])
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/browsers/"):
		f.deleted.Add(1)
		w.WriteHeader(http.StatusOK)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}
}

func (f *fakeBaaS) client(extra ...dawgsdk.BaasOption) *dawgsdk.Baas {
	base := []dawgsdk.BaasOption{
		dawgsdk.BaasBaseURL(f.server.URL),
		dawgsdk.BaasHTTPClient(f.server.Client()),
		dawgsdk.BaasReadyTimeout(2 * time.Second),
		dawgsdk.BaasPollInterval(10 * time.Millisecond),
	}
	return dawgsdk.NewBaas("test-key", append(base, extra...)...)
}

func TestBaas_Create_CamelCaseWrappedData(t *testing.T) {
	f := newFakeBaaS(t,
		`{"data":{"browserId":"b1","sessionId":"s1","ephemeralToken":"tok"}}`,
		[]string{`{"webSocketDebuggerUrl":"ws://node-1:9222/devtools/browser/abc"}`},
	)
	c := f.client()
	sess, err := c.Create(context.Background(), dawgsdk.CreateRequest{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sess.BrowserID != "b1" || sess.SessionID != "s1" || sess.EphemeralToken != "tok" {
		t.Fatalf("session = %+v", sess)
	}
	if !strings.Contains(sess.WSURL, "/dawg/baas/b1/devtools/browser/abc") {
		t.Errorf("ws path = %q", sess.WSURL)
	}
	if !strings.Contains(sess.WSURL, "?token=tok") {
		t.Errorf("ws token suffix missing: %q", sess.WSURL)
	}
	if !strings.HasPrefix(sess.WSURL, "ws://") {
		t.Errorf("ws scheme = %q", sess.WSURL)
	}
}

func TestBaas_Create_SnakeCaseFlatResponse(t *testing.T) {
	f := newFakeBaaS(t,
		`{"browser_id":"b2","session_id":"s2"}`,
		[]string{`{"webSocketDebuggerUrl":"ws://node/devtools/browser/xyz"}`},
	)
	c := f.client()
	sess, err := c.Create(context.Background(), dawgsdk.CreateRequest{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sess.BrowserID != "b2" || sess.SessionID != "s2" {
		t.Fatalf("session = %+v", sess)
	}
	if !strings.Contains(sess.WSURL, "?apiKey=test-key") {
		t.Errorf("expected apiKey fallback in WS URL: %q", sess.WSURL)
	}
}

func TestBaas_Create_PollsThrough502(t *testing.T) {
	f := newFakeBaaS(t,
		`{"data":{"browserId":"b","sessionId":"s","ephemeralToken":"t"}}`,
		[]string{
			"502:warming up",
			"502:warming up",
			`{"webSocketDebuggerUrl":"ws://x/devtools/browser/ok"}`,
		},
	)
	c := f.client()
	_, err := c.Create(context.Background(), dawgsdk.CreateRequest{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if f.versionHits.Load() < 3 {
		t.Errorf("expected ≥3 version polls, got %d", f.versionHits.Load())
	}
}

func TestBaas_Create_TimeoutReturnsBrowserNotReady(t *testing.T) {
	f := newFakeBaaS(t,
		`{"data":{"browserId":"b","sessionId":"s","ephemeralToken":"t"}}`,
		[]string{"502:still warming"},
	)
	c := dawgsdk.NewBaas("test",
		dawgsdk.BaasBaseURL(f.server.URL),
		dawgsdk.BaasHTTPClient(f.server.Client()),
		dawgsdk.BaasReadyTimeout(80*time.Millisecond),
		dawgsdk.BaasPollInterval(20*time.Millisecond),
	)
	_, err := c.Create(context.Background(), dawgsdk.CreateRequest{})
	var bnr *dawgsdk.BrowserNotReadyError
	if !errors.As(err, &bnr) {
		t.Fatalf("err = %v", err)
	}
	if bnr.Waited <= 0 {
		t.Errorf("Waited = %s", bnr.Waited)
	}
}

func TestBaas_Create_PassesProxyAndGeoPayload(t *testing.T) {
	f := newFakeBaaS(t,
		`{"data":{"browserId":"b","sessionId":"s","ephemeralToken":"t"}}`,
		[]string{`{"webSocketDebuggerUrl":"ws://x/devtools/browser/ok"}`},
	)
	c := f.client()
	proxy, err := dawgsdk.ParseProxyURL("socks5://u:p@1.2.3.4:1080")
	if err != nil {
		t.Fatal(err)
	}
	geo := dawgsdk.GeoSlug("moskva")
	_, err = c.Create(context.Background(), dawgsdk.CreateRequest{Proxy: &proxy, Geo: &geo})
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(f.createBody, &body)
	prox, ok := body["proxy"].(map[string]any)
	if !ok {
		t.Fatalf("proxy missing: %v", body)
	}
	if prox["server"] != "socks5://1.2.3.4:1080" || prox["username"] != "u" || prox["password"] != "p" {
		t.Errorf("proxy payload = %v", prox)
	}
	g, _ := body["geo"].(map[string]any)
	if g["slug"] != "moskva" {
		t.Errorf("geo payload = %v", g)
	}
}

func TestBaas_Create_GeoCoords(t *testing.T) {
	f := newFakeBaaS(t,
		`{"data":{"browserId":"b","sessionId":"s","ephemeralToken":"t"}}`,
		[]string{`{"webSocketDebuggerUrl":"ws://x/devtools/browser/ok"}`},
	)
	c := f.client()
	geo := dawgsdk.GeoCoords(55.75, 37.61)
	_, err := c.Create(context.Background(), dawgsdk.CreateRequest{Geo: &geo})
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(f.createBody, &body)
	g, _ := body["geo"].(map[string]any)
	if g["lat"].(float64) != 55.75 || g["lon"].(float64) != 37.61 {
		t.Errorf("geo coords = %v", g)
	}
}

func TestBaas_HTTPSchemeRewritesToWS(t *testing.T) {
	f := newFakeBaaS(t,
		`{"data":{"browserId":"b","sessionId":"s","ephemeralToken":"t"}}`,
		[]string{`{"webSocketDebuggerUrl":"ws://x/devtools/browser/ok"}`},
	)
	c := f.client()
	sess, err := c.Create(context.Background(), dawgsdk.CreateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sess.WSURL, "ws://") {
		t.Errorf("ws scheme = %q", sess.WSURL)
	}
}

func TestBaas_Release_DeletesSession(t *testing.T) {
	f := newFakeBaaS(t,
		`{"data":{"browserId":"b","sessionId":"s","ephemeralToken":"t"}}`,
		[]string{`{"webSocketDebuggerUrl":"ws://x/devtools/browser/ok"}`},
	)
	c := f.client()
	if _, err := c.Create(context.Background(), dawgsdk.CreateRequest{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Release(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.deleted.Load() != 1 {
		t.Errorf("DELETE hits = %d", f.deleted.Load())
	}
	if c.Session() != nil {
		t.Error("Session should be nil after Release")
	}
}

func TestBaas_Release_NoActiveSession_NoOp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer srv.Close()
	c := dawgsdk.NewBaas("k", dawgsdk.BaasBaseURL(srv.URL), dawgsdk.BaasHTTPClient(srv.Client()))
	if err := c.Release(context.Background()); err != nil {
		t.Errorf("Release on empty client returned: %v", err)
	}
}

func TestParseProxyURL_WithAuth(t *testing.T) {
	p, err := dawgsdk.ParseProxyURL("socks5://user:pa%24s@host:1080")
	if err != nil {
		t.Fatal(err)
	}
	if p.Server != "socks5://host:1080" {
		t.Errorf("server = %q", p.Server)
	}
	if p.Username != "user" {
		t.Errorf("username = %q", p.Username)
	}
	if p.Password != "pa$s" {
		t.Errorf("password = %q", p.Password)
	}
}

func TestParseProxyURL_NoAuth(t *testing.T) {
	p, err := dawgsdk.ParseProxyURL("http://1.2.3.4:8080")
	if err != nil {
		t.Fatal(err)
	}
	if p.Server != "http://1.2.3.4:8080" || p.Username != "" || p.Password != "" {
		t.Errorf("proxy = %+v", p)
	}
}

func TestParseProxyURL_Invalid(t *testing.T) {
	if _, err := dawgsdk.ParseProxyURL(""); err == nil {
		t.Error("expected error for empty URL")
	}
	if _, err := dawgsdk.ParseProxyURL("not-a-url"); err == nil {
		t.Error("expected error for URL with no host/scheme")
	}
}
