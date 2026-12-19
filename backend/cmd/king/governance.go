package main

import (
	"context"
	"log"
	"os"
	"time"

	"king/backend/auth"
	"king/backend/store"
)

func governanceConfig(ctx context.Context, db *store.Store, c *auth.Config) store.Governance {
	var g store.Governance
	if os.Getenv("KING_GOVERNANCE_ENABLED") == "true" {
		data, err := os.ReadFile(os.Getenv("KING_GOVERNANCE_POLICY"))
		if err != nil || store.DecodeConfig(data, &g) != nil || g.Validate(c.Issuer) != nil {
			log.Fatal("invalid governance policy")
		}
		c.CanGovern = func(ctx context.Context, hash []byte, slug string) bool { return db.CanGovern(ctx, g, hash, slug) }
		c.GroupLogin = func(ctx context.Context, issuer, subject string, hash []byte, ref string, expires time.Time, groups []string) error {
			return db.GroupSession(ctx, g, issuer, subject, hash, ref, expires, groups)
		}
	}
	if err := db.CheckGroups(ctx, g); err != nil {
		log.Fatal("cannot verify group sessions")
	}
	return g
}
