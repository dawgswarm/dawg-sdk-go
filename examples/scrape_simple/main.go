// Single-URL scrape returning markdown.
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

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	res, err := s.Scrape(ctx, dawgsdk.ScrapeRequest{
		URL:    "https://example.com",
		Format: dawgsdk.FormatMarkdown,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("title: %v\n", res.Metadata["title"])
	fmt.Printf("elapsed: %dms\n", res.ElapsedMS)
	fmt.Println("---")
	fmt.Println(res.Content)
}
