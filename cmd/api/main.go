package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/FREEDOMZEGREAT/backend-capstone/internal/httpapi"
	"github.com/FREEDOMZEGREAT/backend-capstone/internal/store"
)

func main() {
	memory := store.NewMemory()
	server := &http.Server{
		Addr:              ":8080",
		Handler:           httpapi.New(memory).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf(`{"event":"shutdown_failed","error":%q}`, err)
		}
	}()

	log.Printf(`{"event":"server_started","address":%q}`, server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
