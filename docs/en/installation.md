# Installation

dawg-sdk-go is the Go client for DAWG. Two clients in one package:

- **`Scraper`** — REST scraping with content extraction (markdown/text/html),
  batch and crawl jobs.
- **`Baas`** — cloud headless browser pool. Allocates a Chromium instance and
  returns a CDP WebSocket URL ready for playwright-go, chromedp, rod, or any
  other CDP client.

Zero external dependencies. Go 1.22+.

## Requirements

- Go 1.22 or higher

## Install via go get

```bash
go get github.com/dawgswarm/dawg-sdk-go@latest
```

## Import

The import path contains hyphens, so alias the package name (`dawgsdk`):

```go
import dawgsdk "github.com/dawgswarm/dawg-sdk-go"
```

## Dependencies

The SDK itself pulls in no external dependencies — standard library only.

To drive the browser, install one of the CDP libraries:

```bash
# Playwright (playwright-go)
go get github.com/playwright-community/playwright-go

# Or chromedp
go get github.com/chromedp/chromedp
```

For Playwright you also need to install the driver once (the actual Chromium
runs in the cloud — locally you only need the driver):

```bash
go run github.com/playwright-community/playwright-go/cmd/playwright@latest install --with-deps
```

## Verify Installation

```go
package main

import (
	"fmt"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	fmt.Println("dawg-sdk-go version", dawgsdk.Version)
}
```
