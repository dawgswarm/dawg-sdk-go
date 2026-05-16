// End-to-end: allocate a cloud browser and drive it with playwright-go.
//
// Prerequisite: install the Playwright driver once. From this directory:
//
//	go run github.com/playwright-community/playwright-go/cmd/playwright@latest install --with-deps
//
// (Only the driver is needed — the actual Chromium runs in dawg's cloud.
// Browser binaries are downloaded too, but you can skip them with
// `install` instead of `install chromium`.)
//
// Unlike chromedp, Playwright accepts the SDK's WSURL as-is: no port-fix or
// NoModifyURL workaround needed.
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
	apiKey := os.Getenv("DAWG_API_KEY")
	if apiKey == "" {
		log.Fatal("set DAWG_API_KEY")
	}

	b := dawgsdk.NewBaas(apiKey)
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
		log.Fatalf("playwright.Run: %v (did you run `playwright install`?)", err)
	}
	defer pw.Stop()

	browser, err := pw.Chromium.ConnectOverCDP(sess.WSURL)
	if err != nil {
		log.Fatalf("ConnectOverCDP: %v", err)
	}
	defer browser.Close()

	// Prefer reusing the default context — a freshly allocated cloud browser
	// already has one open, and NewContext() can fail on connect-over-CDP.
	var pageCtx playwright.BrowserContext
	if ctxs := browser.Contexts(); len(ctxs) > 0 {
		pageCtx = ctxs[0]
	} else {
		pageCtx, err = browser.NewContext()
		if err != nil {
			log.Fatalf("NewContext: %v", err)
		}
	}

	page, err := pageCtx.NewPage()
	if err != nil {
		log.Fatalf("NewPage: %v", err)
	}
	if _, err := page.Goto("https://example.com"); err != nil {
		log.Fatalf("Goto: %v", err)
	}

	title, err := page.Title()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("title: %s\n", title)
}
