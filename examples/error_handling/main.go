// Demonstrates errors.As against each typed SDK error.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	dawgsdk "github.com/dawgswarm/dawg-sdk-go"
)

func main() {
	apiKey := os.Getenv("DAWG_API_KEY")
	if apiKey == "" {
		apiKey = "definitely-not-valid"
	}

	s := dawgsdk.NewScraper(apiKey)
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := s.Scrape(ctx, dawgsdk.ScrapeRequest{URL: "https://example.com"})
	if err == nil {
		fmt.Println("no error")
		return
	}

	var auth *dawgsdk.AuthError
	if errors.As(err, &auth) {
		log.Fatalf("bad API key (HTTP %d): %v", auth.StatusCode, auth)
	}

	var rl *dawgsdk.RateLimitError
	if errors.As(err, &rl) {
		log.Fatalf("rate limited, retry after %s", rl.RetryAfter)
	}

	var api *dawgsdk.APIError
	if errors.As(err, &api) {
		log.Fatalf("API error %d: %s", api.StatusCode, api.Message)
	}

	log.Fatalf("unknown error: %v", err)
}
