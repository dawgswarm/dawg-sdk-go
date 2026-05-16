// Submit a batch job and wait for completion.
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

	urls := []string{
		"https://example.com",
		"https://httpbin.org/html",
		"https://jsonplaceholder.typicode.com",
	}

	s := dawgsdk.NewScraper(apiKey)
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	job, err := s.Batch(ctx, dawgsdk.BatchRequest{
		URLs:        urls,
		Format:      dawgsdk.FormatText,
		Concurrency: 3,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("batch started: %s (%d URLs)\n", job.JobID, len(urls))

	if err := job.Wait(ctx, 2*time.Second); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("completed in %dms, status=%s\n", job.ElapsedMS, job.Status)
	for _, p := range job.Pages {
		if p.Error != "" {
			fmt.Printf("  FAIL %s: %s\n", p.URL, p.Error)
			continue
		}
		title, _ := p.Metadata["title"].(string)
		fmt.Printf("  OK   %s — %s (%d chars)\n", p.URL, title, len(p.Content))
	}
}
