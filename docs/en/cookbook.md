# Cookbook

Practical recipes for common browser-automation tasks. The examples use
[playwright-go](https://github.com/playwright-community/playwright-go); the same
approach works with chromedp or rod.

> **Releasing the browser:** Go has no context managers, so `defer
> b.Release(...)` plays the role of Python's `with Baas() as ws_url`. The browser
> returns to the pool on function exit — even on panic. The release uses a fresh
> `context.Background()` so a cancelled parent `ctx` doesn't abort it.

Each recipe below assumes this scaffold:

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

## Working with Proxies

Use SOCKS5/HTTP proxies to bypass geo-restrictions and rotate IPs. Unlike Python,
the proxy is passed straight into `Create` — there's no separate "manual" mode.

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

// Check the IP through the proxy
if _, err := page.Goto("https://api.ipify.org?format=json",
	playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
	log.Fatal(err)
}
body, _ := page.InnerText("body")
fmt.Println("IP via proxy:", body)
```

---

## Screenshots at Different Resolutions

Take screenshots for desktop, tablet, and mobile:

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
	fmt.Printf("saved: screenshot_%s.png\n", v.name)
}
```

---

## Extracting Data from Tables

Extract data from HTML tables (e.g. Wikipedia):

```go
const url = "https://en.wikipedia.org/wiki/List_of_countries_by_population"

if _, err := page.Goto(url,
	playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
	log.Fatal(err)
}

table, err := page.QuerySelector("table.wikitable")
if err != nil || table == nil {
	log.Fatal("table not found")
}
rows, err := table.QuerySelectorAll("tr")
if err != nil {
	log.Fatal(err)
}

fmt.Println("Top 10 countries by population:")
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

## Filling Forms

Automatically fill and submit forms:

```go
const url = "https://httpbin.org/forms/post"

if _, err := page.Goto(url,
	playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
	log.Fatal(err)
}

// Fill the fields
page.Fill(`input[name="custname"]`, "John Doe")
page.Fill(`input[name="custtel"]`, "+1-555-123-4567")
page.Fill(`input[name="custemail"]`, "john@example.com")

// Select options
page.Click(`input[name="size"][value="medium"]`)
page.Check(`input[name="topping"][value="bacon"]`)
page.Check(`input[name="topping"][value="cheese"]`)

// Submit the form and wait for the response
resp, err := page.ExpectResponse("**/post", func() error {
	return page.Click(`button[type="submit"]`)
})
if err != nil {
	log.Fatal(err)
}
fmt.Printf("Status: %d\n", resp.Status())
```

---

## Generating PDFs

playwright-go can print a page to PDF directly (under the hood: CDP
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
fmt.Println("PDF saved: output.pdf")
```

---

## Working with SPAs (JavaScript)

Handle dynamic content in Single Page Applications:

```go
const url = "https://quotes.toscrape.com/js/"

if _, err := page.Goto(url); err != nil {
	log.Fatal(err)
}

// Wait for the dynamic content to load
if _, err := page.WaitForSelector(".quote",
	playwright.PageWaitForSelectorOptions{Timeout: playwright.Float(10000)}); err != nil {
	log.Fatal(err)
}

// Extract data via JavaScript (faster)
raw, err := page.Evaluate(`() => Array.from(document.querySelectorAll('.quote')).map(q => ({
	text: q.querySelector('.text')?.innerText || '',
	author: q.querySelector('.author')?.innerText || '',
}))`)
if err != nil {
	log.Fatal(err)
}

quotes, _ := raw.([]interface{})
fmt.Printf("Quotes found: %d\n", len(quotes))
for i, q := range quotes {
	if i >= 3 {
		break
	}
	m := q.(map[string]interface{})
	fmt.Printf("\n%s\n  — %s\n", m["text"], m["author"])
}
```

---

## Intercepting Network Requests

Monitor HTTP requests and responses:

```go
// Intercept requests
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

// Intercept responses
page.On("response", func(response playwright.Response) {
	if response.Status() >= 400 {
		url := response.URL()
		if len(url) > 80 {
			url = url[:80]
		}
		fmt.Printf("[ERROR %d] %s\n", response.Status(), url)
	}
})

if _, err := page.Goto("https://httpbin.org/anything"); err != nil {
	log.Fatal(err)
}
```
