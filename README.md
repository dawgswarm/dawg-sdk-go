# dawg-sdk-go

Go client for the [dawg](https://dawgswarm.ru) API. Two clients in one package:

- **`Scraper`** — REST scraping with markdown/text/html extraction, batch and
  crawl jobs.
- **`Baas`** — cloud headless browser pool. Allocates a Chromium instance and
  returns a CDP WebSocket URL ready for
  [playwright-go](https://github.com/playwright-community/playwright-go),
  [chromedp](https://github.com/chromedp/chromedp), rod, or any other CDP client.

Zero external dependencies. Go 1.22+.

## Install

```bash
go get github.com/dawgswarm/dawg-sdk-go@latest
```

## Quickstart — Scraper

```go
package main

import (
    "context"
    "fmt"

    dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
    s := dawgsdk.NewScraper("YOUR_API_KEY")
    res, _ := s.Scrape(context.Background(), dawgsdk.ScrapeRequest{
        URL:         "https://example.com",
        Format:      dawgsdk.FormatMarkdown,
        MainContent: true,
    })
    fmt.Println(res.Content)
}
```

## Quickstart — Baas

```go
b := dawgsdk.NewBaas("YOUR_API_KEY")
sess, _ := b.Create(ctx, dawgsdk.CreateRequest{})
defer func() {
    rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    _ = b.Release(rctx)
}()

// sess.WSURL is a ready-to-use CDP WebSocket URL.
// Feed it to your CDP client of choice:
//   - playwright-go: pw.Chromium.ConnectOverCDP(sess.WSURL)
//   - chromedp:      chromedp.NewRemoteAllocator(ctx, withPort(sess.WSURL), chromedp.NoModifyURL)
//   - rod, raw devtools, anything that speaks CDP
```

`defer b.Release` plays the role of Python's `with Baas() as ws_url`. A fresh
`context.Background()` for the release ensures it survives parent cancellation.

Full runnable integrations: [`examples/baas_with_playwright`](examples/baas_with_playwright)
and [`examples/baas_with_chromedp`](examples/baas_with_chromedp). The chromedp
one is slightly more involved — chromedp expects an explicit `host:port` and
needs `chromedp.NoModifyURL` so its `forceIP` rewrite doesn't break TLS SNI.
Playwright accepts the SDK's URL as-is.

## Scraper API

| Method | Purpose |
|---|---|
| `Scrape(ctx, ScrapeRequest)`  | Single URL → `*ScrapeResult` |
| `Crawl(ctx, CrawlRequest)`    | Start crawl → `*Job` (poll with `Wait`) |
| `Batch(ctx, BatchRequest)`    | Start batch → `*Job` |
| `GetJob(ctx, jobID)`          | Fetch existing job state |
| `CancelJob(ctx, jobID)`       | Cancel without fetching state |

Constructor options: `ScraperBaseURL`, `ScraperHTTPClient`, `ScraperTimeout`.

`ScrapeRequest` fields:

| Field | Type | Default | Notes |
|---|---|---|---|
| `URL`          | `string`     | required |  |
| `Format`       | `Format`     | `"markdown"` | also `FormatText`, `FormatHTML` |
| `Headers`      | `map[string]string` | omitted | custom request headers |
| `TimeoutMS`    | `int`        | `30000`  | per-page fetch timeout |
| `MainContent`  | `bool`       | `false`  | strip nav/footer/ads |
| `IncludeLinks` | `bool`       | `false`  | populate `result.Links` |
| `Render`       | `RenderMode` | server-pick | `RenderAuto` / `RenderHTTP` / `RenderBrowser` |

`Job.Wait(ctx, pollInterval)` blocks until status leaves `JobRunning` or ctx
is done:

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
defer cancel()
if err := job.Wait(ctx, 2*time.Second); err != nil { /* ... */ }
```

## Baas API

| Method | Purpose |
|---|---|
| `Create(ctx, CreateRequest)` | Allocate browser + poll until ready → `*Session` |
| `Release(ctx)`               | Return active browser to pool |
| `Session()`                  | Snapshot of the current session, or nil |

Constructor options: `BaasBaseURL`, `BaasHTTPClient`, `BaasReadyTimeout`,
`BaasPollInterval`.

`CreateRequest` carries optional `Proxy` and `Geo`:

```go
proxy, _ := dawgsdk.ParseProxyURL("socks5://user:pass@host:1080")
geo := dawgsdk.GeoSlug("moskva") // or dawgsdk.GeoCoords(55.75, 37.61)
sess, _ := b.Create(ctx, dawgsdk.CreateRequest{Proxy: &proxy, Geo: &geo})
```

The returned `sess.WSURL` is a `ws://`-or-`wss://` URL with the appropriate
auth suffix (`?token=...` when the server issued an ephemeral token, else
`?apiKey=...`).

## Errors

All errors typed and `errors.As`-friendly:

```go
_, err := s.Scrape(ctx, req)

var rl *dawgsdk.RateLimitError
if errors.As(err, &rl) {
    time.Sleep(rl.RetryAfter)
}

var auth *dawgsdk.AuthError
if errors.As(err, &auth) {
    log.Fatal("bad API key")
}

var api *dawgsdk.APIError
if errors.As(err, &api) {
    fmt.Printf("API error %d: %s", api.StatusCode, api.Message)
}
```

Types:

| Error | When |
|---|---|
| `*dawgsdk.APIError`             | base type; any HTTP error or wrapped network error |
| `*dawgsdk.AuthError`            | HTTP 401 |
| `*dawgsdk.RateLimitError`       | HTTP 429; `RetryAfter` from `detail.retry_after_seconds` (default 60s) |
| `*dawgsdk.BrowserNotReadyError` | `Baas.Create` exceeded its ready timeout |
| `*dawgsdk.JobTimeoutError`      | `Job.Wait` exhausted its context |

## Concurrency

`*Scraper` is safe for concurrent use by multiple goroutines.

`*Baas` tracks one active session at a time — to drive multiple browsers in
parallel, construct multiple `*Baas` instances (cheap; share a `*http.Client`
via `BaasHTTPClient` for connection-pool reuse).

## Examples

Runnable examples live in [`examples/`](examples/). Each subdir is its own
`go run`-able program:

- `scrape_simple/`, `scrape_with_options/`, `batch/`, `crawl/`
- `baas_simple/`, `baas_defer/`, `baas_with_proxy/`, `baas_with_geo/`
- `baas_with_chromedp/`, `baas_with_playwright/`
- `error_handling/`

All require `DAWG_API_KEY` in the environment. The Playwright example
additionally needs the driver:
`go run github.com/playwright-community/playwright-go/cmd/playwright install chromium`.

## License

[MIT](LICENSE)
