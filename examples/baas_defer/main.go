// Idiomatic deferred release — the Go equivalent of Python's `with Baas() as ws_url`.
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

	sess, err := b.Create(ctx, dawgsdk.CreateRequest{})
	if err != nil {
		log.Fatal(err)
	}
	// Background ctx so a cancelled parent ctx doesn't also cancel the release.
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		if err := b.Release(rctx); err != nil {
			log.Printf("release: %v", err)
		}
	}()

	fmt.Printf("got browser: %s\n", sess.WSURL)
	// ... use sess.WSURL ...
}
