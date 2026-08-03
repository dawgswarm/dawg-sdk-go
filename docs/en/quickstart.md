# Quick Start

Get started with DAWG in minutes. Get an API key from the dashboard and use the
examples below.

## Getting an API Key

1. Register on the website
2. Go to the "API Keys" section in the dashboard
3. Create a new key

In all examples below the key is read from the `DAWG_API_KEY` environment variable.

## Minimal Example — Scraper

The fastest way to get page content — without launching a browser:

```go
package main

import (
	"context"
	"fmt"
	"log"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	s := dawgsdk.NewScraper("your_api_key")

	res, err := s.Scrape(context.Background(), dawgsdk.ScrapeRequest{
		URL:    "https://example.com",
		Format: dawgsdk.FormatMarkdown,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(res.Content) // clean markdown
}
```

## Minimal Example — Baas

`Baas` allocates a cloud browser and returns a CDP WebSocket URL. When you're
done, the browser must be returned to the pool with `Release`. The idiomatic way
is `defer`:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	b := dawgsdk.NewBaas("your_api_key")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
	if err != nil {
		log.Fatal(err)
	}
	// A fresh context.Background() ensures the release survives parent
	// cancellation.
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		_ = b.Release(rctx)
	}()

	// sess.WSURL is a ready-to-use CDP WebSocket URL.
	fmt.Println("WebSocket URL:", sess.WSURL)
}
```

> **Python `with` equivalent:** Go has no context managers, so `defer
> b.Release(...)` plays the role of `with Baas() as ws_url`. It guarantees the
> browser returns to the pool on function exit — even on panic.

## Playwright Example

`playwright-go` accepts the SDK's URL as-is:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/playwright-community/playwright-go"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	b := dawgsdk.NewBaas("your_api_key")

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
		log.Fatalf("playwright.Run: %v (is the driver installed?)", err)
	}
	defer pw.Stop()

	browser, err := pw.Chromium.ConnectOverCDP(sess.WSURL)
	if err != nil {
		log.Fatal(err)
	}
	defer browser.Close()

	// A freshly allocated cloud browser already has a context open — reuse it.
	pageCtx := browser.Contexts()[0]
	page, err := pageCtx.NewPage()
	if err != nil {
		log.Fatal(err)
	}

	if _, err := page.Goto("https://example.com"); err != nil {
		log.Fatal(err)
	}

	title, _ := page.Title()
	fmt.Println("Title:", title)
}
```

## chromedp Example

chromedp needs an explicit `host:port` and `chromedp.NoModifyURL` so its
host-to-IP rewrite doesn't break TLS certificate validation:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/chromedp/chromedp"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	b := dawgsdk.NewBaas("your_api_key")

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

	wsURL, err := withDefaultPort(sess.WSURL)
	if err != nil {
		log.Fatal(err)
	}

	allocCtx, allocCancel := chromedp.NewRemoteAllocator(ctx, wsURL, chromedp.NoModifyURL)
	defer allocCancel()

	browserCtx, browserCancel := chromedp.NewContext(allocCtx)
	defer browserCancel()

	var title string
	if err := chromedp.Run(browserCtx,
		chromedp.Navigate("https://example.com"),
		chromedp.Title(&title),
	); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Title:", title)
}

// The SDK omits the default port (443 for wss, 80 for ws) — chromedp requires
// it explicitly.
func withDefaultPort(wsURL string) (string, error) {
	u, err := url.Parse(wsURL)
	if err != nil {
		return "", err
	}
	if strings.Contains(u.Host, ":") {
		return wsURL, nil
	}
	switch u.Scheme {
	case "wss":
		u.Host += ":443"
	case "ws":
		u.Host += ":80"
	}
	return u.String(), nil
}
```

> **Important:** always call `Release` after working with a browser. If you
> don't, the browser is considered occupied until timeout (several minutes), and
> you'll waste your limits.
