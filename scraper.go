package dawgsdk

import (
	"context"
	"net/http"
	"time"
)

// Scraper is a client for the dawg HTTP scraping API.
//
// Construct with [NewScraper]; safe for concurrent use by multiple goroutines.
type Scraper struct {
	baseURL    string
	httpClient *http.Client
	timeout    time.Duration

	tx *transport
}

// ScraperOption configures a Scraper at construction time.
type ScraperOption func(*Scraper)

// ScraperBaseURL overrides the default backend ([DefaultBaseURL]).
func ScraperBaseURL(u string) ScraperOption {
	return func(c *Scraper) { c.baseURL = u }
}

// ScraperHTTPClient sets a custom *http.Client. When set, [ScraperTimeout] is
// ignored — configure the client's own Timeout instead.
func ScraperHTTPClient(h *http.Client) ScraperOption {
	return func(c *Scraper) { c.httpClient = h }
}

// ScraperTimeout sets the per-request HTTP timeout. Default 60s.
func ScraperTimeout(d time.Duration) ScraperOption {
	return func(c *Scraper) { c.timeout = d }
}

// NewScraper constructs a Scraper. apiKey is required (the X-API-Key header).
func NewScraper(apiKey string, opts ...ScraperOption) *Scraper {
	c := &Scraper{timeout: 60 * time.Second}
	for _, opt := range opts {
		opt(c)
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: c.timeout}
	}
	c.tx = newTransport(apiKey, c.baseURL, c.httpClient)
	return c
}

// Close is currently a no-op. Reserved for future state teardown.
func (c *Scraper) Close() error { return nil }

// Scrape fetches a single URL and returns the extracted content.
func (c *Scraper) Scrape(ctx context.Context, r ScrapeRequest) (*ScrapeResult, error) {
	body := struct {
		URL          string            `json:"url"`
		Format       string            `json:"format"`
		TimeoutMS    int               `json:"timeout_ms"`
		MainContent  bool              `json:"main_content"`
		IncludeLinks bool              `json:"include_links"`
		Headers      map[string]string `json:"headers,omitempty"`
		Render       string            `json:"render,omitempty"`
	}{
		URL:          r.URL,
		Format:       stringOr(string(r.Format), string(FormatMarkdown)),
		TimeoutMS:    intOr(r.TimeoutMS, 30000),
		MainContent:  r.MainContent,
		IncludeLinks: r.IncludeLinks,
		Headers:      r.Headers,
		Render:       string(r.Render),
	}
	var out ScrapeResult
	if err := c.tx.do(ctx, http.MethodPost, "/api/v1/scrape", body, &out); err != nil {
		return nil, err
	}
	if out.URL == "" {
		out.URL = r.URL
	}
	return &out, nil
}

// Crawl starts a crawl job seeded from r.URL. The returned Job is ready to
// be polled via Refresh/Wait/Cancel.
func (c *Scraper) Crawl(ctx context.Context, r CrawlRequest) (*Job, error) {
	body := struct {
		URL             string   `json:"url"`
		Format          string   `json:"format"`
		MaxDepth        int      `json:"max_depth"`
		MaxPages        int      `json:"max_pages"`
		Concurrency     int      `json:"concurrency"`
		TimeoutMS       int      `json:"timeout_ms"`
		MainContent     bool     `json:"main_content"`
		IncludePatterns []string `json:"include_patterns,omitempty"`
		ExcludePatterns []string `json:"exclude_patterns,omitempty"`
	}{
		URL:             r.URL,
		Format:          stringOr(string(r.Format), string(FormatMarkdown)),
		MaxDepth:        intOr(r.MaxDepth, 2),
		MaxPages:        intOr(r.MaxPages, 50),
		Concurrency:     intOr(r.Concurrency, 3),
		TimeoutMS:       intOr(r.TimeoutMS, 30000),
		MainContent:     r.MainContent,
		IncludePatterns: r.IncludePatterns,
		ExcludePatterns: r.ExcludePatterns,
	}
	var raw jobPayload
	if err := c.tx.do(ctx, http.MethodPost, "/api/v1/crawl", body, &raw); err != nil {
		return nil, err
	}
	return newJob(raw, c.tx), nil
}

// Batch starts a batch scrape over r.URLs.
func (c *Scraper) Batch(ctx context.Context, r BatchRequest) (*Job, error) {
	body := struct {
		URLs        []string `json:"urls"`
		Format      string   `json:"format"`
		Concurrency int      `json:"concurrency"`
		TimeoutMS   int      `json:"timeout_ms"`
		MainContent bool     `json:"main_content"`
	}{
		URLs:        r.URLs,
		Format:      stringOr(string(r.Format), string(FormatMarkdown)),
		Concurrency: intOr(r.Concurrency, 5),
		TimeoutMS:   intOr(r.TimeoutMS, 30000),
		MainContent: r.MainContent,
	}
	var raw jobPayload
	if err := c.tx.do(ctx, http.MethodPost, "/api/v1/batch", body, &raw); err != nil {
		return nil, err
	}
	return newJob(raw, c.tx), nil
}

// GetJob fetches the current state of a job by ID.
func (c *Scraper) GetJob(ctx context.Context, jobID string) (*Job, error) {
	var raw jobPayload
	if err := c.tx.do(ctx, http.MethodGet, "/api/v1/jobs/"+jobID, nil, &raw); err != nil {
		return nil, err
	}
	return newJob(raw, c.tx), nil
}

// CancelJob cancels a running job. Returns nil on success even if the job
// had already reached a terminal state.
func (c *Scraper) CancelJob(ctx context.Context, jobID string) error {
	return c.tx.do(ctx, http.MethodDelete, "/api/v1/jobs/"+jobID, nil, nil)
}

func stringOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func intOr(n, fallback int) int {
	if n == 0 {
		return fallback
	}
	return n
}
