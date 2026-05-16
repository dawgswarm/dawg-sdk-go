package dawgsdk_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func newScraper(t *testing.T, h http.HandlerFunc) (*dawgsdk.Scraper, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := dawgsdk.NewScraper("test",
		dawgsdk.ScraperBaseURL(srv.URL),
		dawgsdk.ScraperHTTPClient(srv.Client()),
	)
	return c, srv
}

func TestScrape_RequestShapeAndDefaults(t *testing.T) {
	var gotBody map[string]any
	c, _ := newScraper(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/scrape" {
			t.Errorf("path = %q", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success":     true,
			"url":         "https://example.com",
			"final_url":   "https://example.com/",
			"status_code": 200,
			"content":     "# hi",
			"metadata":    map[string]any{"title": "Example"},
			"elapsed_ms":  123,
		})
	})

	res, err := c.Scrape(context.Background(), dawgsdk.ScrapeRequest{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("Scrape: %v", err)
	}

	if gotBody["format"] != "markdown" {
		t.Errorf("body format = %v", gotBody["format"])
	}
	if gotBody["timeout_ms"].(float64) != 30000 {
		t.Errorf("body timeout_ms = %v", gotBody["timeout_ms"])
	}
	if _, has := gotBody["render"]; has {
		t.Errorf("body should omit render when unset")
	}
	if _, has := gotBody["headers"]; has {
		t.Errorf("body should omit headers when nil")
	}
	if gotBody["main_content"] != false {
		t.Errorf("body main_content = %v", gotBody["main_content"])
	}

	if !res.Success || res.Content != "# hi" || res.ElapsedMS != 123 {
		t.Errorf("result = %+v", res)
	}
	if res.Metadata["title"] != "Example" {
		t.Errorf("metadata = %v", res.Metadata)
	}
}

func TestScrape_PassesOptions(t *testing.T) {
	var gotBody map[string]any
	c, _ := newScraper(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "url": "x"})
	})

	_, err := c.Scrape(context.Background(), dawgsdk.ScrapeRequest{
		URL:          "https://x",
		Format:       dawgsdk.FormatText,
		Headers:      map[string]string{"X-Foo": "bar"},
		TimeoutMS:    5000,
		MainContent:  true,
		IncludeLinks: true,
		Render:       dawgsdk.RenderBrowser,
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotBody["format"] != "text" {
		t.Errorf("format = %v", gotBody["format"])
	}
	if gotBody["render"] != "browser" {
		t.Errorf("render = %v", gotBody["render"])
	}
	if gotBody["main_content"] != true {
		t.Errorf("main_content = %v", gotBody["main_content"])
	}
	if gotBody["include_links"] != true {
		t.Errorf("include_links = %v", gotBody["include_links"])
	}
	if gotBody["timeout_ms"].(float64) != 5000 {
		t.Errorf("timeout_ms = %v", gotBody["timeout_ms"])
	}
	hdr, ok := gotBody["headers"].(map[string]any)
	if !ok || hdr["X-Foo"] != "bar" {
		t.Errorf("headers = %v", gotBody["headers"])
	}
}

func TestCrawl_ReturnsJob(t *testing.T) {
	c, _ := newScraper(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/crawl" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"job_id":     "job-1",
			"type":       "crawl",
			"status":     "running",
			"progress":   map[string]int{"total": 50, "completed": 0},
			"created_at": "2026-05-16T12:00:00Z",
		})
	})
	job, err := c.Crawl(context.Background(), dawgsdk.CrawlRequest{URL: "https://x"})
	if err != nil {
		t.Fatal(err)
	}
	if job.JobID != "job-1" || job.Status != dawgsdk.JobRunning {
		t.Errorf("job = %+v", job)
	}
	if job.Progress.Total != 50 {
		t.Errorf("progress = %+v", job.Progress)
	}
	if job.CreatedAt.IsZero() {
		t.Error("created_at not parsed")
	}
}

func TestBatch_RequestShape(t *testing.T) {
	var gotBody map[string]any
	c, _ := newScraper(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"job_id": "b-1", "type": "batch", "status": "running",
		})
	})
	_, err := c.Batch(context.Background(), dawgsdk.BatchRequest{
		URLs:        []string{"https://a", "https://b"},
		Format:      dawgsdk.FormatHTML,
		Concurrency: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	urls, _ := gotBody["urls"].([]any)
	if len(urls) != 2 {
		t.Errorf("urls = %v", urls)
	}
	if gotBody["format"] != "html" {
		t.Errorf("format = %v", gotBody["format"])
	}
	if gotBody["concurrency"].(float64) != 2 {
		t.Errorf("concurrency = %v", gotBody["concurrency"])
	}
}

func TestJob_Wait_PollsUntilCompleted(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/batch":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"job_id": "j", "type": "batch", "status": "running",
			})
		case "/api/v1/jobs/j":
			n := hits.Add(1)
			status := "running"
			if n >= 2 {
				status = "completed"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"job_id": "j", "type": "batch", "status": status,
				"pages": []any{
					map[string]any{"url": "https://a", "status_code": 200, "content": "hi"},
				},
			})
		}
	}))
	defer srv.Close()

	c := dawgsdk.NewScraper("k", dawgsdk.ScraperBaseURL(srv.URL), dawgsdk.ScraperHTTPClient(srv.Client()))
	job, err := c.Batch(context.Background(), dawgsdk.BatchRequest{URLs: []string{"https://a"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := job.Wait(ctx, 20*time.Millisecond); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if job.Status != dawgsdk.JobCompleted {
		t.Errorf("status = %s", job.Status)
	}
	if len(job.Pages) != 1 || job.Pages[0].URL != "https://a" {
		t.Errorf("pages = %+v", job.Pages)
	}
}

func TestJob_Wait_ContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"job_id": "j", "type": "batch", "status": "running",
		})
	}))
	defer srv.Close()

	c := dawgsdk.NewScraper("k", dawgsdk.ScraperBaseURL(srv.URL), dawgsdk.ScraperHTTPClient(srv.Client()))
	job, err := c.Batch(context.Background(), dawgsdk.BatchRequest{URLs: []string{"https://a"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	err = job.Wait(ctx, 20*time.Millisecond)
	var jto *dawgsdk.JobTimeoutError
	if !errors.As(err, &jto) {
		t.Fatalf("err = %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err does not wrap DeadlineExceeded: %v", err)
	}
}

func TestJob_Cancel_UpdatesStatus(t *testing.T) {
	c, _ := newScraper(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"job_id": "x", "type": "batch", "status": "running",
			})
		case http.MethodDelete:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"job_id": "x", "type": "batch", "status": "cancelled",
			})
		}
	})
	job, err := c.GetJob(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Cancel(context.Background()); err != nil {
		t.Fatal(err)
	}
	if job.Status != dawgsdk.JobCancelled {
		t.Errorf("status = %s", job.Status)
	}
}

func TestCancelJob_Standalone(t *testing.T) {
	called := false
	c, _ := newScraper(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			called = true
		}
		w.WriteHeader(http.StatusOK)
	})
	if err := c.CancelJob(context.Background(), "abc"); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("DELETE not received")
	}
}

func TestScrape_401_AuthError(t *testing.T) {
	c, _ := newScraper(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	_, err := c.Scrape(context.Background(), dawgsdk.ScrapeRequest{URL: "https://x"})
	var ae *dawgsdk.AuthError
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
}
