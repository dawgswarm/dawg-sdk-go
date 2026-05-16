// Allocate a browser routed through an upstream proxy.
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
	proxyURL := os.Getenv("PROXY_URL") // e.g. socks5://u:p@host:1080
	if proxyURL == "" {
		log.Fatal("set PROXY_URL")
	}

	proxy, err := dawgsdk.ParseProxyURL(proxyURL)
	if err != nil {
		log.Fatal(err)
	}

	b := dawgsdk.NewBaas(apiKey)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	sess, err := b.Create(ctx, dawgsdk.CreateRequest{Proxy: &proxy})
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer rcancel()
		_ = b.Release(rctx)
	}()

	fmt.Printf("browser via proxy: %s\n", sess.WSURL)
}
