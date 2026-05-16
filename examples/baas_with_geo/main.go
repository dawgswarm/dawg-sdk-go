// Pin browser geolocation by slug or explicit coordinates.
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

	b := dawgsdk.NewBaas(apiKey)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// Either a server-known slug...
	slug := dawgsdk.GeoSlug("moskva")
	sess, err := b.Create(ctx, dawgsdk.CreateRequest{Geo: &slug})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("by-slug session: %s\n", sess.WSURL)
	_ = b.Release(context.Background())

	// ... or explicit coordinates.
	coords := dawgsdk.GeoCoords(55.7558, 37.6173)
	sess, err = b.Create(ctx, dawgsdk.CreateRequest{Geo: &coords})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("by-coords session: %s\n", sess.WSURL)
	_ = b.Release(context.Background())
}
