# Быстрый старт

Начните работу с DAWG за несколько минут. Получите API-ключ в личном кабинете
и используйте примеры ниже.

## Получение API-ключа

1. Зарегистрируйтесь на сайте
2. Перейдите в раздел «API ключи» в панели управления
3. Создайте новый ключ

Во всех примерах ниже ключ берётся из переменной окружения `DAWG_API_KEY`.

## Минимальный пример — Scraper

Самый быстрый способ получить контент страницы — без запуска браузера:

```go
package main

import (
	"context"
	"fmt"
	"log"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	s := dawgsdk.NewScraper("ваш_api_ключ")

	res, err := s.Scrape(context.Background(), dawgsdk.ScrapeRequest{
		URL:    "https://example.com",
		Format: dawgsdk.FormatMarkdown,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(res.Content) // чистый markdown
}
```

## Минимальный пример — Baas

`Baas` выделяет облачный браузер и возвращает CDP WebSocket URL. После работы
браузер нужно вернуть в пул вызовом `Release`. Идиоматичный способ — `defer`:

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
	b := dawgsdk.NewBaas("ваш_api_ключ")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
	if err != nil {
		log.Fatal(err)
	}
	// Свежий context.Background() гарантирует, что освобождение переживёт
	// отмену родительского ctx.
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		_ = b.Release(rctx)
	}()

	// sess.WSURL — готовый CDP WebSocket URL.
	fmt.Println("WebSocket URL:", sess.WSURL)
}
```

> **Аналог Python `with`:** в Go нет контекст-менеджеров, поэтому роль
> `with Baas() as ws_url` играет `defer b.Release(...)`. Это гарантирует
> возврат браузера в пул при выходе из функции — даже при панике.

## Пример с Playwright

`playwright-go` принимает URL от SDK как есть:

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
	b := dawgsdk.NewBaas("ваш_api_ключ")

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
		log.Fatalf("playwright.Run: %v (установлен ли драйвер?)", err)
	}
	defer pw.Stop()

	browser, err := pw.Chromium.ConnectOverCDP(sess.WSURL)
	if err != nil {
		log.Fatal(err)
	}
	defer browser.Close()

	// У свежего облачного браузера уже открыт контекст — переиспользуем его.
	pageCtx := browser.Contexts()[0]
	page, err := pageCtx.NewPage()
	if err != nil {
		log.Fatal(err)
	}

	if _, err := page.Goto("https://example.com"); err != nil {
		log.Fatal(err)
	}

	title, _ := page.Title()
	fmt.Println("Заголовок:", title)
}
```

## Пример с chromedp

chromedp требует явного `host:port` и `chromedp.NoModifyURL`, чтобы его
переписывание хоста в IP не ломало TLS-проверку сертификата:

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
	b := dawgsdk.NewBaas("ваш_api_ключ")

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
	fmt.Println("Заголовок:", title)
}

// SDK опускает порт по умолчанию (443 для wss, 80 для ws) — chromedp требует
// его явно.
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

> **Важно:** всегда вызывайте `Release` после работы с браузером. Если этого не
> сделать, браузер будет считаться занятым до таймаута (несколько минут), и вы
> будете тратить лимиты впустую.
