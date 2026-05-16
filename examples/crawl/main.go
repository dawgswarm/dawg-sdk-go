// Crawl a site with include/exclude patterns and depth limit.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	apiKey := os.Getenv("DAWG_API_KEY")
	if apiKey == "" {
		log.Fatal("set DAWG_API_KEY")
	}

	s := dawgsdk.NewScraper(apiKey)
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	job, err := s.Crawl(ctx, dawgsdk.CrawlRequest{
		URL:             "https://example.com",
		Format:          dawgsdk.FormatMarkdown,
		MaxDepth:        2,
		MaxPages:        20,
		Concurrency:     3,
		MainContent:     true,
		IncludePatterns: []string{"https://example.com/*"},
		ExcludePatterns: []string{"*/login*", "*/logout*"},
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("crawl started: %s\n", job.JobID)
	if err := job.Wait(ctx, 5*time.Second); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("status=%s pages=%d elapsed=%dms\n",
		job.Status, len(job.Pages), job.ElapsedMS)
}
