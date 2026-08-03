# API Reference

Reference for all SDK types and methods. If you're just getting started, check
the "Quick Start" section first.

Every method that hits the network takes a `context.Context` as its first
argument — cancelling the context aborts the request immediately. All errors are
typed and `errors.As`-friendly.

## Scraper Type

HTTP scraper — fast content extraction from pages without launching a browser.
Uses TLS fingerprinting to bypass anti-bot protections. Safe for concurrent use
by multiple goroutines.

### Creating a Client

```go
import dawgsdk "github.com/dawgswarm/dawg-sdk-go"

s := dawgsdk.NewScraper("your_key")
```

`NewScraper(apiKey string, opts ...ScraperOption)`. Constructor options:

- `ScraperBaseURL(u string)` — override the backend (default `https://dawgswarm.ru`)
- `ScraperHTTPClient(h *http.Client)` — custom `*http.Client` (then `ScraperTimeout` is ignored)
- `ScraperTimeout(d time.Duration)` — per-request HTTP timeout (default 60s)

### Methods

#### `Scrape(ctx, ScrapeRequest) (*ScrapeResult, error)`

Scrapes a single page.

```go
res, err := s.Scrape(ctx, dawgsdk.ScrapeRequest{
	URL:    "https://example.com",
	Format: dawgsdk.FormatMarkdown,
})
fmt.Println(res.Content)           // clean markdown
fmt.Println(res.Metadata["title"]) // {"title": "...", "word_count": 42, ...}
```

`ScrapeRequest` fields (only `URL` is required):

| Field | Type | Default | Notes |
|---|---|---|---|
| `URL`          | `string`            | required | page URL |
| `Format`       | `Format`            | `FormatMarkdown` | `FormatMarkdown` / `FormatText` / `FormatHTML` |
| `Headers`      | `map[string]string` | omitted | custom HTTP headers |
| `TimeoutMS`    | `int`               | `30000` | page load timeout in ms |
| `MainContent`  | `bool`              | `false` | strip navigation, footer, ads |
| `IncludeLinks` | `bool`              | `false` | populate `Links` with found links |
| `Render`       | `RenderMode`        | server-pick | `RenderAuto` / `RenderHTTP` / `RenderBrowser` |

Render modes (`RenderMode`):

- `RenderAuto` — HTTP with automatic browser fallback for SPAs
- `RenderHTTP` — strict HTTP only, no browser fallback (cheaper)
- `RenderBrowser` — force browser rendering (more expensive, billed at 0.5 min per request)
- zero value — field omitted, server picks

Returns `ScrapeResult`:

| Field | Type | Notes |
|---|---|---|
| `Success`    | `bool`           | whether it succeeded |
| `URL`        | `string`         | requested URL |
| `FinalURL`   | `string`         | final URL after redirects |
| `StatusCode` | `int`            | target page HTTP status |
| `Content`    | `string`         | extracted content in the requested format |
| `Metadata`   | `map[string]any` | `{"title", "description", "language", "word_count"}` |
| `Links`      | `[]string`       | list of links (if `IncludeLinks=true`) |
| `Error`      | `string`         | scrape error text, if any |
| `ElapsedMS`  | `int`            | execution time |

#### `Crawl(ctx, CrawlRequest) (*Job, error)`

Recursive site crawl following links. Returns a `*Job` — a background task
(polled via `Wait`).

```go
job, err := s.Crawl(ctx, dawgsdk.CrawlRequest{
	URL:      "https://example.com",
	MaxDepth: 2,
	MaxPages: 20,
})
if err := job.Wait(ctx, 2*time.Second); err != nil { /* ... */ }

for _, p := range job.Pages {
	fmt.Println(p.URL, p.Metadata["title"])
}
```

`CrawlRequest` fields:

| Field | Type | Default | Notes |
|---|---|---|---|
| `URL`             | `string`   | required | starting URL |
| `Format`          | `Format`   | `FormatMarkdown` | content format |
| `MaxDepth`        | `int`      | `2` | crawl depth (max 5) |
| `MaxPages`        | `int`      | `50` | maximum pages (max 200) |
| `Concurrency`     | `int`      | `3` | parallel requests (max 10) |
| `IncludePatterns` | `[]string` | — | URL glob patterns to include |
| `ExcludePatterns` | `[]string` | — | URL glob patterns to exclude |
| `MainContent`     | `bool`     | `false` | strip boilerplate elements |
| `TimeoutMS`       | `int`      | `30000` | timeout per page |

#### `Batch(ctx, BatchRequest) (*Job, error)`

Parallel scraping of a URL list. Returns a `*Job`.

```go
job, err := s.Batch(ctx, dawgsdk.BatchRequest{
	URLs:   []string{"https://example.com", "https://httpbin.org/html"},
	Format: dawgsdk.FormatText,
})
job.Wait(ctx, 2*time.Second)

for _, p := range job.Pages {
	fmt.Printf("%s: %d chars\n", p.URL, len(p.Content))
}
```

`BatchRequest` fields: `URLs []string` (max 100), `Format`, `Concurrency`
(default 5), `TimeoutMS`, `MainContent`.

#### `GetJob(ctx, jobID) (*Job, error)` / `CancelJob(ctx, jobID) error`

Get the current state of a job by ID, or cancel it.

### Working with Jobs (`*Job`)

`Crawl()` and `Batch()` return a `*Job`. Its fields reflect the most recent
server snapshot: `JobID`, `Type`, `Status`, `Progress`, `Pages`, `Errors`,
`CreatedAt`, `CompletedAt`, `ElapsedMS`.

```go
// Wait for completion (polling every 2 seconds)
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
defer cancel()
if err := job.Wait(ctx, 2*time.Second); err != nil {
	// *JobTimeoutError if ctx expired
}

// Or refresh state manually
job.Refresh(ctx)
fmt.Println(job.Status)   // JobRunning | JobCompleted | JobFailed | JobCancelled
fmt.Println(job.Progress) // {Total: 10, Completed: 5}

// Cancel
job.Cancel(ctx)
```

- `Wait(ctx, pollInterval)` blocks until `Status` leaves `JobRunning` or `ctx`
  expires. A zero `pollInterval` defaults to 2s. On ctx cancellation returns
  `*JobTimeoutError`.
- `Refresh(ctx)` — polls the server once, updates the `Job` in place.
- `Cancel(ctx)` — cancels the job server-side and refreshes local state.

---

## Baas Type

The main type for working with the cloud browser pool. Allocates a Chromium
instance and returns a CDP WebSocket URL for control via playwright-go, chromedp,
or any other CDP client.

A single `*Baas` tracks **one** active session at a time. To work with multiple
browsers in parallel, create multiple `*Baas` instances (cheap; share a
`*http.Client` via `BaasHTTPClient` to reuse the connection pool).

### Creating a Client

```go
b := dawgsdk.NewBaas("your_key")
```

`NewBaas(apiKey string, opts ...BaasOption)`. Constructor options:

- `BaasBaseURL(u string)` — override the backend (the `ws://`/`wss://` scheme is derived from this)
- `BaasHTTPClient(h *http.Client)` — custom `*http.Client`
- `BaasReadyTimeout(d time.Duration)` — how long `Create` polls for readiness (default 60s)
- `BaasPollInterval(d time.Duration)` — gap between warmup polls (default 2s)

### Methods

#### `Create(ctx, CreateRequest) (*Session, error)`

Allocates a browser from the pool and blocks until it reports a usable CDP
endpoint. Returns a `*Session` whose `WSURL` is ready to hand to a CDP client.

```go
sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
// sess.WSURL is a ready-to-use CDP WebSocket URL
```

Polling honours both the parent `ctx` (cancellation aborts immediately) and the
client's `ReadyTimeout`/`PollInterval`. On timeout returns
`*BrowserNotReadyError`.

`CreateRequest` — all fields optional:

- `Proxy *Proxy` — upstream proxy for the browser
- `Geo *Geo` — browser geolocation

> Calling `Create` when a session is already active overwrites it; the previous
> session is **not** released automatically. Call `Release` first.

`Session` holds: `BrowserID`, `SessionID`, `EphemeralToken`, `WSURL`. The `WSURL`
carries the appropriate auth suffix: `?token=...` when the server issued an
ephemeral token, else `?apiKey=...`.

#### `Release(ctx) error`

Returns the active browser to the pool. **Important to call when you're done!**
No-op (returns `nil`) if there is no active session. After a successful
`Release`, `Session()` returns `nil`.

```go
defer func() {
	rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = b.Release(rctx)
}()
```

A fresh `context.Background()` for the release ensures it survives parent
cancellation.

#### `ListSessions(ctx) ([]SessionInfo, error)`

Returns the account's live sessions (`ACTIVE` and `IDLE`), newest first. This is
server-side state, not client state: browsers started by another process or by a
previous run show up here too.

`SessionInfo`: `ID`, `BrowserInstanceID`, `Status`, `StartedAt`,
`LastActivityAt`, `TerminatedAt`, `TotalMinutes`.

#### `ReleaseSession(ctx, sessionID) error`

Releases a browser by session id, whether or not this client created it.
Together with `ListSessions` this is crash recovery: the process died, the
`SessionID` is gone, and the browser keeps burning minutes until the farm times
it out.

```go
sessions, err := b.ListSessions(ctx)
if err != nil {
	return err
}
for _, s := range sessions {
	log.Printf("%s %s %.1f min", s.ID, s.Status, s.TotalMinutes)
	_ = b.ReleaseSession(ctx, s.ID)
}
```

#### `Session() *Session`

Returns a copy of the current session, or `nil` if none is active. Handy for
debugging (`BrowserID`, `SessionID`).

---

## Proxy and Geolocation

### `Proxy`

Describes the upstream proxy the cloud browser routes through. SOCKS5 and HTTP
are supported.

```go
// From a URL of the form scheme://[user:pass@]host:port
proxy, err := dawgsdk.ParseProxyURL("socks5://user:pass@host:1080")

// Or build directly
proxy := dawgsdk.Proxy{
	Server:   "http://host:8080",
	Username: "user",
	Password: "pass",
}

sess, err := b.Create(ctx, dawgsdk.CreateRequest{Proxy: &proxy})
```

`ParseProxyURL` moves the username/password out of the URL into the
`Username`/`Password` fields, leaving a clean `scheme://host:port` in `Server`.

### `Geo`

Pins the browser's apparent location — by city slug or explicit coordinates.

```go
geo := dawgsdk.GeoSlug("moskva")           // server-known city
geo := dawgsdk.GeoCoords(55.7558, 37.6173) // explicit coordinates

sess, err := b.Create(ctx, dawgsdk.CreateRequest{Geo: &geo})
```

---

## Error Handling

All errors are typed and `errors.As`-friendly. The base type is `*APIError`;
specialised errors embed it.

| Type | When |
|---|---|
| `*APIError`             | base type; any HTTP error or wrapped network error |
| `*AuthError`            | HTTP 401 — key missing or rejected |
| `*RateLimitError`       | HTTP 429; `RetryAfter` from `detail.retry_after_seconds` (default 60s) |
| `*BrowserNotReadyError` | `Baas.Create` exceeded its `ReadyTimeout` |
| `*JobTimeoutError`      | `Job.Wait` exhausted its context |

`*APIError` carries `StatusCode` (zero for non-HTTP failures, e.g. network),
`Message`, and `Err` (the wrapped underlying cause — available via
`errors.Unwrap`).

### Example

```go
import (
	"errors"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

_, err := s.Scrape(ctx, req)

var auth *dawgsdk.AuthError
if errors.As(err, &auth) {
	log.Fatal("invalid API key")
}

var rl *dawgsdk.RateLimitError
if errors.As(err, &rl) {
	time.Sleep(rl.RetryAfter) // safe to retry
}

var api *dawgsdk.APIError
if errors.As(err, &api) {
	fmt.Printf("API error %d: %s\n", api.StatusCode, api.Message)
}
```
