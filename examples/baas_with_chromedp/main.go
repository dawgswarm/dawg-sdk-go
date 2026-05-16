// End-to-end: allocate a cloud browser and drive it with chromedp.
//
// Two chromedp-specific workarounds applied (not SDK bugs — they're how
// chromedp connects to a remote CDP endpoint):
//
//   - chromedp's NewRemoteAllocator needs an explicit host:port. The SDK
//     omits the default port (443 for wss, 80 for ws); we add it back here.
//   - chromedp.NoModifyURL disables chromedp's "resolve host to IP" rewrite
//     so the TLS handshake validates against dawgswarm.ru's cert.
package main

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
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
	fmt.Printf("title: %s\n", title)
}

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
