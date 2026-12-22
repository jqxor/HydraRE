package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"hydrare/internal/remote"
)

func main() {
	addr := flag.String("addr", ":8787", "listen address")
	cert := flag.String("cert", "", "TLS certificate PEM (optional)")
	key := flag.String("key", "", "TLS private key PEM (optional)")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("HydraRe relay listening on %s", *addr)
	if err := remote.Serve(ctx, *addr, *cert, *key); err != nil {
		log.Fatal(err)
	}
}
