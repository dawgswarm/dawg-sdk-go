# Examples

Basic SDK usage examples for various scenarios. In all examples the key is read
from the `DAWG_API_KEY` environment variable. Fully runnable versions live in the
[`examples/`](https://github.com/dawgswarm/dawg-sdk-go/tree/master/examples) directory.

## Scraping a Single Page

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	s := dawgsdk.NewScraper(os.Getenv("DAWG_API_KEY"))
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	res, err := s.Scrape(ctx, dawgsdk.ScrapeRequest{
		URL:    "https://example.com",
		Format: dawgsdk.FormatMarkdown,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("title: %v\n", res.Metadata["title"])
	fmt.Printf("elapsed: %dms\n", res.ElapsedMS)
	fmt.Println(res.Content)
}
```

## Browser with Automatic Release

The idiomatic Go equivalent of Python's `with Baas() as ws_url` is
`defer b.Release(...)`:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	b := dawgsdk.NewBaas(os.Getenv("DAWG_API_KEY"))

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
	if err != nil {
		log.Fatal(err)
	}
	// Background ctx so a cancelled parent ctx doesn't also cancel the release.
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		if err := b.Release(rctx); err != nil {
			log.Printf("release: %v", err)
		}
	}()

	fmt.Printf("browser ready: %s\n", sess.WSURL)
	// ... work with sess.WSURL ...
}
```

## With Proxy

SOCKS5 and HTTP proxies are supported:

```go
proxy, err := dawgsdk.ParseProxyURL("socks5://user:pass@host:1080")
if err != nil {
	log.Fatal(err)
}

sess, err := b.Create(ctx, dawgsdk.CreateRequest{Proxy: &proxy})
if err != nil {
	log.Fatal(err)
}
fmt.Printf("browser via proxy: %s\n", sess.WSURL)
```

## With Geolocation

```go
// By a server-known city slug...
slug := dawgsdk.GeoSlug("moskva")
sess, err := b.Create(ctx, dawgsdk.CreateRequest{Geo: &slug})

// ... or by explicit coordinates.
coords := dawgsdk.GeoCoords(55.7558, 37.6173)
sess, err = b.Create(ctx, dawgsdk.CreateRequest{Geo: &coords})
```

## With Playwright

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/playwright-community/playwright-go"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	b := dawgsdk.NewBaas(os.Getenv("DAWG_API_KEY"))
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		_ = b.Release(rctx)
	}()

	pw, err := playwright.Run()
	if err != nil {
		log.Fatal(err)
	}
	defer pw.Stop()

	browser, err := pw.Chromium.ConnectOverCDP(sess.WSURL)
	if err != nil {
		log.Fatal(err)
	}
	defer browser.Close()

	page, err := browser.Contexts()[0].NewPage()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := page.Goto("https://example.com"); err != nil {
		log.Fatal(err)
	}

	title, _ := page.Title()
	fmt.Println(title)
}
```

## With chromedp

chromedp needs an explicit `host:port` and `chromedp.NoModifyURL` (see "Quick
Start" for the `withDefaultPort` helper):

```go
wsURL, _ := withDefaultPort(sess.WSURL)
allocCtx, allocCancel := chromedp.NewRemoteAllocator(ctx, wsURL, chromedp.NoModifyURL)
defer allocCancel()

browserCtx, browserCancel := chromedp.NewContext(allocCtx)
defer browserCancel()

var title string
err := chromedp.Run(browserCtx,
	chromedp.Navigate("https://example.com"),
	chromedp.Title(&title),
)
```

## Error Handling

`errors.As` against each typed error:

```go
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	s := dawgsdk.NewScraper(os.Getenv("DAWG_API_KEY"))
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := s.Scrape(ctx, dawgsdk.ScrapeRequest{URL: "https://example.com"})
	if err == nil {
		return
	}

	var auth *dawgsdk.AuthError
	if errors.As(err, &auth) {
		log.Fatalf("invalid API key (HTTP %d)", auth.StatusCode)
	}

	var rl *dawgsdk.RateLimitError
	if errors.As(err, &rl) {
		log.Fatalf("rate limited, retry after %s", rl.RetryAfter)
	}

	var api *dawgsdk.APIError
	if errors.As(err, &api) {
		log.Fatalf("API error %d: %s", api.StatusCode, api.Message)
	}

	log.Fatalf("unknown error: %v", err)
}
```

## Parallel Browsers

A single `*Baas` drives one session. To work in parallel, create one `*Baas` per
goroutine, reusing a shared `*http.Client` for the connection pool:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/playwright-community/playwright-go"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func process(apiKey, url string, hc *http.Client, pw *playwright.Playwright) (string, error) {
	b := dawgsdk.NewBaas(apiKey, dawgsdk.BaasHTTPClient(hc))
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
	if err != nil {
		return "", err
	}
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		_ = b.Release(rctx)
	}()

	browser, err := pw.Chromium.ConnectOverCDP(sess.WSURL)
	if err != nil {
		return "", err
	}
	defer browser.Close()

	page, err := browser.Contexts()[0].NewPage()
	if err != nil {
		return "", err
	}
	if _, err := page.Goto(url); err != nil {
		return "", err
	}
	return page.Title()
}

func main() {
	apiKey := os.Getenv("DAWG_API_KEY")
	hc := &http.Client{Timeout: 60 * time.Second}

	pw, err := playwright.Run()
	if err != nil {
		log.Fatal(err)
	}
	defer pw.Stop()

	urls := []string{
		"https://example.com",
		"https://httpbin.org",
		"https://jsonplaceholder.typicode.com",
	}

	var wg sync.WaitGroup
	for _, url := range urls {
		wg.Add(1)
		go func(url string) {
			defer wg.Done()
			title, err := process(apiKey, url, hc, pw)
			if err != nil {
				log.Printf("%s: %v", url, err)
				return
			}
			fmt.Printf("%s: %s\n", url, title)
		}(url)
	}
	wg.Wait()
}
```
