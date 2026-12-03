package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	store := NewStore(TextAnalyzer{})
	if err := store.Start(3, 10); err != nil {
		log.Fatalf("cannot start worker pool: %v", err)
	}

	server := NewServer(store, defaultHTTPAddr)
	go func() {
		if err := server.Start(); err != nil && err != http.ErrServerClosed {
			log.Printf("http server error: %v", err)
		}
	}()
	log.Printf("SIS text analyzer listening on %s", defaultHTTPAddr)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("shutdown signal received")
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("http shutdown error: %v", err)
	}
	store.Stop()
	log.Println("shutdown complete")
}
