# Cookbook

Практические рецепты для решения типичных задач с браузерной автоматизацией.
Примеры используют [playwright-go](https://github.com/playwright-community/playwright-go);
тот же подход работает с chromedp или rod.

> **Освобождение браузера:** в Go нет контекст-менеджеров, поэтому роль Python
> `with Baas() as ws_url` играет `defer b.Release(...)`. Браузер вернётся в пул
> при выходе из функции — даже при панике. Освобождение делаем со свежим
> `context.Background()`, чтобы отмена родительского `ctx` его не прервала.

Каждый рецепт ниже предполагает такой каркас:

```go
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
```

---

## Работа с прокси

Использование SOCKS5/HTTP прокси для обхода гео-ограничений и ротации IP. В
отличие от Python, прокси передаётся прямо в `Create` — отдельного «ручного»
режима не требуется.

```go
proxy, err := dawgsdk.ParseProxyURL("http://user:pass@proxy.example.com:8080")
if err != nil {
	log.Fatal(err)
}

sess, err := b.Create(ctx, dawgsdk.CreateRequest{Proxy: &proxy})
if err != nil {
	log.Fatal(err)
}
// ... defer Release, ConnectOverCDP, page ...

// Проверяем IP через прокси
if _, err := page.Goto("https://api.ipify.org?format=json",
	playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
	log.Fatal(err)
}
body, _ := page.InnerText("body")
fmt.Println("IP через прокси:", body)
```

---

## Скриншоты разных разрешений

Создание скриншотов для desktop, tablet и mobile:

```go
viewports := []struct {
	name          string
	width, height int
}{
	{"desktop", 1920, 1080},
	{"tablet", 768, 1024},
	{"mobile", 375, 812},
}

const url = "https://example.com"

for _, v := range viewports {
	if err := page.SetViewportSize(v.width, v.height); err != nil {
		log.Fatal(err)
	}
	if _, err := page.Goto(url,
		playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
		log.Fatal(err)
	}
	if _, err := page.Screenshot(playwright.PageScreenshotOptions{
		Path: playwright.String(fmt.Sprintf("screenshot_%s.png", v.name)),
	}); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("сохранён: screenshot_%s.png\n", v.name)
}
```

---

## Извлечение данных из таблиц

Извлечение данных из HTML-таблиц (например, Wikipedia):

```go
const url = "https://en.wikipedia.org/wiki/List_of_countries_by_population"

if _, err := page.Goto(url,
	playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
	log.Fatal(err)
}

table, err := page.QuerySelector("table.wikitable")
if err != nil || table == nil {
	log.Fatal("таблица не найдена")
}
rows, err := table.QuerySelectorAll("tr")
if err != nil {
	log.Fatal(err)
}

fmt.Println("Топ-10 стран по населению:")
for i := 1; i <= 10 && i < len(rows); i++ {
	cells, _ := rows[i].QuerySelectorAll("td")
	if len(cells) == 0 {
		continue
	}
	country, _ := cells[0].InnerText()
	fmt.Printf("%d. %s\n", i, strings.TrimSpace(country))
}
```

---

## Заполнение форм

Автоматическое заполнение и отправка форм:

```go
const url = "https://httpbin.org/forms/post"

if _, err := page.Goto(url,
	playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
	log.Fatal(err)
}

// Заполняем поля
page.Fill(`input[name="custname"]`, "Иван Иванов")
page.Fill(`input[name="custtel"]`, "+7-999-123-4567")
page.Fill(`input[name="custemail"]`, "ivan@example.com")

// Выбираем опции
page.Click(`input[name="size"][value="medium"]`)
page.Check(`input[name="topping"][value="bacon"]`)
page.Check(`input[name="topping"][value="cheese"]`)

// Отправляем форму и ждём ответ
resp, err := page.ExpectResponse("**/post", func() error {
	return page.Click(`button[type="submit"]`)
})
if err != nil {
	log.Fatal(err)
}
fmt.Printf("Статус: %d\n", resp.Status())
```

---

## Генерация PDF

playwright-go умеет печатать страницу в PDF напрямую (под капотом — CDP
`Page.printToPDF`):

```go
const url = "https://example.com"

if _, err := page.Goto(url,
	playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
	log.Fatal(err)
}

pdf, err := page.PDF(playwright.PagePdfOptions{
	PrintBackground:   playwright.Bool(true),
	PreferCSSPageSize: playwright.Bool(true),
})
if err != nil {
	log.Fatal(err)
}
if err := os.WriteFile("output.pdf", pdf, 0o644); err != nil {
	log.Fatal(err)
}
fmt.Println("PDF сохранён: output.pdf")
```

---

## Работа с SPA (JavaScript)

Работа с динамическим контентом Single Page Applications:

```go
const url = "https://quotes.toscrape.com/js/"

if _, err := page.Goto(url); err != nil {
	log.Fatal(err)
}

// Ждём загрузки динамического контента
if _, err := page.WaitForSelector(".quote",
	playwright.PageWaitForSelectorOptions{Timeout: playwright.Float(10000)}); err != nil {
	log.Fatal(err)
}

// Извлекаем данные через JavaScript (быстрее)
raw, err := page.Evaluate(`() => Array.from(document.querySelectorAll('.quote')).map(q => ({
	text: q.querySelector('.text')?.innerText || '',
	author: q.querySelector('.author')?.innerText || '',
}))`)
if err != nil {
	log.Fatal(err)
}

quotes, _ := raw.([]interface{})
fmt.Printf("Найдено цитат: %d\n", len(quotes))
for i, q := range quotes {
	if i >= 3 {
		break
	}
	m := q.(map[string]interface{})
	fmt.Printf("\n%s\n  — %s\n", m["text"], m["author"])
}
```

---

## Перехват сетевых запросов

Мониторинг HTTP-запросов и ответов:

```go
// Перехватываем запросы
page.On("request", func(request playwright.Request) {
	if rt := request.ResourceType(); rt == "image" || rt == "font" {
		return
	}
	url := request.URL()
	if len(url) > 80 {
		url = url[:80]
	}
	fmt.Printf("[%s] %s\n", request.Method(), url)
})

// Перехватываем ответы
page.On("response", func(response playwright.Response) {
	if response.Status() >= 400 {
		url := response.URL()
		if len(url) > 80 {
			url = url[:80]
		}
		fmt.Printf("[ОШИБКА %d] %s\n", response.Status(), url)
	}
})

if _, err := page.Goto("https://httpbin.org/anything"); err != nil {
	log.Fatal(err)
}
```
