// Single-URL scrape exercising main_content, render mode, custom headers,
// include_links.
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

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	res, err := s.Scrape(ctx, dawgsdk.ScrapeRequest{
		URL:          "https://news.ycombinator.com",
		Format:       dawgsdk.FormatText,
		MainContent:  true,
		IncludeLinks: true,
		Render:       dawgsdk.RenderBrowser,
		TimeoutMS:    45000,
		Headers: map[string]string{
			"Accept-Language": "en-US,en;q=0.9",
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("status: %d  elapsed: %dms\n", res.StatusCode, res.ElapsedMS)
	fmt.Printf("links: %d discovered\n", len(res.Links))
	fmt.Println("---")
	if len(res.Content) > 500 {
		fmt.Println(res.Content[:500] + "...")
	} else {
		fmt.Println(res.Content)
	}
}
