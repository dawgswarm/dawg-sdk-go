# Примеры

Базовые примеры использования SDK для различных сценариев. Во всех примерах ключ
берётся из переменной окружения `DAWG_API_KEY`. Полностью рабочие версии лежат в
каталоге [`examples/`](https://github.com/dawgswarm/dawg-sdk-go/tree/master/examples).

## Скрейпинг одной страницы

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

## Браузер с автоматическим освобождением

Идиоматичный Go-аналог Python `with Baas() as ws_url` — это `defer b.Release(...)`:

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
	// Background ctx, чтобы отмена родительского ctx не отменила освобождение.
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		if err := b.Release(rctx); err != nil {
			log.Printf("release: %v", err)
		}
	}()

	fmt.Printf("браузер готов: %s\n", sess.WSURL)
	// ... работа с sess.WSURL ...
}
```

## С прокси

Поддерживаются SOCKS5 и HTTP прокси:

```go
proxy, err := dawgsdk.ParseProxyURL("socks5://user:pass@host:1080")
if err != nil {
	log.Fatal(err)
}

sess, err := b.Create(ctx, dawgsdk.CreateRequest{Proxy: &proxy})
if err != nil {
	log.Fatal(err)
}
fmt.Printf("браузер через прокси: %s\n", sess.WSURL)
```

## С геолокацией

```go
// По слагу известного сервису города...
slug := dawgsdk.GeoSlug("moskva")
sess, err := b.Create(ctx, dawgsdk.CreateRequest{Geo: &slug})

// ... или по явным координатам.
coords := dawgsdk.GeoCoords(55.7558, 37.6173)
sess, err = b.Create(ctx, dawgsdk.CreateRequest{Geo: &coords})
```

## С Playwright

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

## С chromedp

chromedp требует явного `host:port` и `chromedp.NoModifyURL` (см. «Быстрый старт»
за функцией `withDefaultPort`):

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

## Обработка ошибок

`errors.As` против каждого типизированного типа ошибки:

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
		log.Fatalf("неверный API-ключ (HTTP %d)", auth.StatusCode)
	}

	var rl *dawgsdk.RateLimitError
	if errors.As(err, &rl) {
		log.Fatalf("лимит исчерпан, повтор через %s", rl.RetryAfter)
	}

	var api *dawgsdk.APIError
	if errors.As(err, &api) {
		log.Fatalf("ошибка API %d: %s", api.StatusCode, api.Message)
	}

	log.Fatalf("неизвестная ошибка: %v", err)
}
```

## Параллельные браузеры

Один `*Baas` ведёт одну сессию. Для параллельной работы создавайте по `*Baas` на
горутину, переиспользуя общий `*http.Client` для пула соединений:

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
