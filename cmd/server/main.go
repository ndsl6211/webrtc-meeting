package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mashu/meeting-sfu/internal/sfu"
	"github.com/mashu/meeting-sfu/internal/signaling"
	"github.com/spf13/viper"
)

func main() {
	// Initialize Viper
	viper.SetConfigFile(".env")
	viper.AutomaticEnv() // Read from environment variables if available
	if err := viper.ReadInConfig(); err != nil {
		log.Printf("Warning: .env file not found, using environment variables or defaults: %v", err)
	}

	s := sfu.NewSFU()
	rm := signaling.NewRoomManager(s)

	http.HandleFunc("/ws", signaling.Handler(rm))

	port := viper.GetString("PORT")
	if port == "" {
		port = "8000"
	}

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: nil, // uses http.DefaultServeMux
	}

	// Handle graceful shutdown in a separate goroutine
	idleConnsClosed := make(chan struct{})
	go func() {
		sigint := make(chan os.Signal, 1)
		signal.Notify(sigint, os.Interrupt, syscall.SIGTERM)
		<-sigint

		log.Println("Shutting down server...")

		// 1. First, tell the RoomManager to clear all peer connections and WebSockets
		rm.Shutdown()

		// 2. Then, shut down the HTTP server
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("HTTP server Shutdown: %v", err)
		}
		close(idleConnsClosed)
	}()

	log.Printf("Signaling server started on http://localhost:%s\n", port)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatalf("ListenAndServe error: %v", err)
	}

	<-idleConnsClosed
	log.Println("Server gracefully stopped")
}
