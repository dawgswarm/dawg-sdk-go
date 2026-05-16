package dawgsdk

import (
	"fmt"
	"strings"
	"time"
)

// Format selects the output format for scraped content.
type Format string

const (
	FormatMarkdown Format = "markdown"
	FormatText     Format = "text"
	FormatHTML     Format = "html"
)

// RenderMode controls how a page is fetched and rendered.
//   - RenderAuto    — server auto-detects, falls back to a browser for SPAs
//   - RenderHTTP    — HTTP-only, no browser fallback (cheaper)
//   - RenderBrowser — force browser rendering (more expensive)
//
// The zero value is omitted from the request, which lets the server pick its
// default (currently equivalent to RenderAuto).
type RenderMode string

const (
	RenderAuto    RenderMode = "auto"
	RenderHTTP    RenderMode = "http"
	RenderBrowser RenderMode = "browser"
)

// JobStatus is the lifecycle state of a Crawl or Batch job.
type JobStatus string

const (
	JobRunning   JobStatus = "running"
	JobCompleted JobStatus = "completed"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
)

// ScrapeRequest is the input to Scraper.Scrape. Only URL is required.
//
// Zero-value handling:
//   - Format == ""        → server default (markdown)
//   - TimeoutMS == 0      → server default (30000)
//   - Render == ""        → field omitted, server picks
//   - Headers == nil      → field omitted
//   - MainContent / IncludeLinks: sent as-is (false is a valid intentional
//     value, matching Python's default of False)
type ScrapeRequest struct {
	URL          string
	Format       Format
	Headers      map[string]string
	TimeoutMS    int
	MainContent  bool
	IncludeLinks bool
	Render       RenderMode
}

// CrawlRequest is the input to Scraper.Crawl.
type CrawlRequest struct {
	URL             string
	Format          Format
	MaxDepth        int
	MaxPages        int
	Concurrency     int
	IncludePatterns []string
	ExcludePatterns []string
	TimeoutMS       int
	MainContent     bool
}

// BatchRequest is the input to Scraper.Batch.
type BatchRequest struct {
	URLs        []string
	Format      Format
	Concurrency int
	TimeoutMS   int
	MainContent bool
}

// ScrapeResult is the output of Scraper.Scrape.
type ScrapeResult struct {
	Success    bool           `json:"success"`
	URL        string         `json:"url"`
	FinalURL   string         `json:"final_url"`
	StatusCode int            `json:"status_code"`
	Content    string         `json:"content"`
	Metadata   map[string]any `json:"metadata"`
	Links      []string       `json:"links,omitempty"`
	Error      string         `json:"error,omitempty"`
	ElapsedMS  int            `json:"elapsed_ms"`
}

// Progress is the running-progress counter inside a Job.
type Progress struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
}

// JobPage is one URL's result inside a Job.
type JobPage struct {
	URL        string         `json:"url"`
	StatusCode int            `json:"status_code"`
	Content    string         `json:"content"`
	Metadata   map[string]any `json:"metadata"`
	Error      string         `json:"error,omitempty"`
}

// jobPayload is the wire-format Job representation. Kept private so the
// public Job can expose parsed times instead of raw strings.
type jobPayload struct {
	JobID       string     `json:"job_id"`
	Type        string     `json:"type"`
	Status      JobStatus  `json:"status"`
	Progress    Progress   `json:"progress"`
	Pages       []JobPage  `json:"pages"`
	Errors      []string   `json:"errors"`
	CreatedAt   timeString `json:"created_at"`
	CompletedAt timeString `json:"completed_at"`
	ElapsedMS   int        `json:"elapsed_ms"`
}

// timeString tolerates RFC3339, RFC3339Nano, or naked layouts.
type timeString struct {
	T   time.Time
	Set bool
}

var timeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.999999",
	"2006-01-02T15:04:05",
}

func (t *timeString) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "" || s == "null" {
		return nil
	}
	for _, layout := range timeLayouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			t.T = parsed
			t.Set = true
			return nil
		}
	}
	return fmt.Errorf("dawgsdk: unrecognized timestamp %q", s)
}
