package main

import (
	"context"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"time"

	"king/backend/auth"
	"king/backend/store"
)

func duration(name string, fallback time.Duration) time.Duration {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		log.Fatalf("invalid %s", name)
	}
	return d
}

func main() {
	listen := os.Getenv("KING_LISTEN")
	if listen == "" {
		listen = "127.0.0.1:19191"
	}
	key, err := hex.DecodeString(os.Getenv("KING_KEY"))
	if err != nil || len(key) != 32 {
		log.Fatal("KING_KEY must contain 64 hex digits")
	}
	ctx := context.Background()
	db, err := store.Open(ctx, os.Getenv("KING_DATABASE_URL"))
	if err != nil {
		log.Fatal("invalid King database configuration")
	}
	defer db.Close()
	handler, err := auth.New(ctx, db, auth.Config{
		Origin:       os.Getenv("KING_ORIGIN"),
		Issuer:       os.Getenv("KING_OIDC_ISSUER"),
		ClientID:     os.Getenv("KING_OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("KING_OIDC_CLIENT_SECRET"),
		Key:          key,
		Local:        os.Getenv("KING_LOCAL") == "true",
		LoginTTL:     duration("KING_LOGIN_TTL", 5*time.Minute),
		SessionTTL:   duration("KING_SESSION_TTL", 8*time.Hour),
		IdleTTL:      duration("KING_IDLE_TTL", 30*time.Minute),
	})
	if err != nil {
		log.Fatal(err)
	}
	go cleanup(db)
	server := http.Server{
		Addr: listen, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	log.Printf("King HTTP listening on %s", listen)
	log.Fatal(server.ListenAndServe())
}

func cleanup(db *store.Store) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := db.CleanupExpired(ctx)
		cancel()
		if err != nil {
			log.Print("expired login and preview cleanup failed")
		}
	}
}
