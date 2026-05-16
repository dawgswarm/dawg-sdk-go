// Manual Create / Release of a cloud browser.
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
	fmt.Printf("got browser: %s\n", sess.WSURL)

	// ... do work with sess.WSURL ...

	if err := b.Release(context.Background()); err != nil {
		log.Printf("release: %v", err)
	}
	fmt.Println("released")
}
