package main

import (
	"context"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"time"

	"king/backend/auth"
	"king/backend/gateway"
	"king/backend/store"
	"strings"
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
	writes, err := gateway.NewWritePolicy(os.Getenv("KING_WRITE_ENVIRONMENTS"), os.Getenv("KING_WRITE_RESOURCES"))
	if err != nil {
		log.Fatal(err)
	}
	recovery, err := gateway.NewWritePolicy(os.Getenv("KING_AUDIT_RECOVERY_ENVIRONMENTS"), os.Getenv("KING_AUDIT_RECOVERY_RESOURCES"))
	if err != nil {
		log.Fatal("invalid KING_AUDIT_RECOVERY_RESOURCES: expected comma-separated environment:resource pairs")
	}
	ctx := context.Background()
	db, err := store.Open(ctx, os.Getenv("KING_DATABASE_URL"))
	if err != nil {
		log.Fatal("invalid King database configuration")
	}
	defer db.Close()
	audit := gateway.AuditPolicy{
		Read:      strings.Split(os.Getenv("KING_AUDIT_READ_ENVIRONMENTS"), ","),
		Reconcile: strings.Split(os.Getenv("KING_AUDIT_RECONCILE_ENVIRONMENTS"), ","),
		Writes:    writes,
		Recovery:  recovery,
	}
	var governance store.Governance
	config := auth.Config{
		Capabilities: func(env store.Environment) []string {
			if env.Enterprise {
				return audit.Capabilities(env.Slug)
			}
			caps := []string{"services.read", "routes.read", "plugins.read", "consumers.read", "status.read", "certificates.read", "ca_certificates.read", "snis.read", "keys.read", "key-sets.read", "vaults.read"}
			caps = append(caps, writes.Capabilities(env.Slug)...)
			caps = append(caps, audit.Capabilities(env.Slug)...)
			if gateway.DemoEnabled(env) {
				caps = append(caps, "king-demo.read")
			}
			return caps
		},
		Gateway: func(w http.ResponseWriter, r *http.Request, hash []byte, t store.TargetAccess) {
			enabled := gateway.DemoEnabled(t.Environment)
			prefix := t.Prefix()
			if strings.HasPrefix(r.URL.Path, prefix+"/governance") {
				gateway.GovernanceHTTP(w, r, hash, t, db, key, governance)
				return
			}
			if strings.HasPrefix(r.URL.Path, prefix+"/audit-events") {
				audit.Serve(w, r, hash, t, db, key)
				return
			}
			if t.Enterprise {
				if !gateway.WorkspaceRequest(w, r, t) {
					return
				}
			}
			if r.URL.Path == prefix+"/capabilities" {
				writes.CapabilitiesHTTP(w, r, t, enabled)
				return
			}
			path := strings.TrimPrefix(r.URL.Path, prefix+"/admin")
			if r.Method == "GET" && strings.HasPrefix(path, "/iam-native/") {
				writes.ReadNativeIAM(w, r, t, key)
				return
			}
			if r.Method == "GET" && path == "/iam" {
				writes.ReadIAM(w, r, t)
				return
			}
			if r.Method == "GET" || strings.HasPrefix(path, "/schemas/") {
				writes.Read(w, r, t)
				return
			}
			writes.Write(w, r, hash, t, db, writes.PreviewKey(key, t.Slug, enabled))
		},
		Origin:       os.Getenv("KING_ORIGIN"),
		Issuer:       os.Getenv("KING_OIDC_ISSUER"),
		ClientID:     os.Getenv("KING_OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("KING_OIDC_CLIENT_SECRET"),
		Key:          key,
		Local:        os.Getenv("KING_LOCAL") == "true",
		LoginTTL:     duration("KING_LOGIN_TTL", 5*time.Minute),
		SessionTTL:   duration("KING_SESSION_TTL", 8*time.Hour),
		IdleTTL:      duration("KING_IDLE_TTL", 30*time.Minute),
	}
	governance = governanceConfig(ctx, db, &config)
	handler, err := auth.New(ctx, db, config)
	if err != nil {
		log.Fatal(err)
	}
	if err := db.RetirePreviews(ctx); err != nil {
		log.Fatal("cannot retire outstanding previews")
	}
	go cleanup(db)
	// Preserve the exact API path for policy checks.
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" || r.Method != http.MethodGet {
			handler.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ready(ctx); err != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	})
	server := http.Server{
		Addr: listen, Handler: api,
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
