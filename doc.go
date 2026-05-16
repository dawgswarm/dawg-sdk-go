// Package dawgsdk is the Go client for the dawg API.
//
// Two clients live in this package, mirroring the Python SDK layout:
//
//   - [Scraper] — REST scraping with content extraction (markdown/text/html),
//     batch and crawl jobs.
//   - [Baas]    — cloud headless browser pool; returns a CDP WebSocket URL
//     for use with chromedp, Playwright, Puppeteer, or any other CDP client.
//
// Both clients authenticate via the X-API-Key header. Default backend is
// https://dawgswarm.ru; override via options.
//
// Quickstart:
//
//	s := dawgsdk.NewScraper("YOUR_KEY")
//	res, err := s.Scrape(ctx, dawgsdk.ScrapeRequest{URL: "https://example.com"})
//
//	b := dawgsdk.NewBaas("YOUR_KEY")
//	sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
//	defer b.Release(context.Background())
//	// use sess.WSURL with your CDP client
//
// All errors are typed and switchable with [errors.As] — see APIError,
// AuthError, RateLimitError, BrowserNotReadyError, JobTimeoutError.
package dawgsdk
