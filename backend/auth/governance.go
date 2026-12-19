package auth

import (
	"context"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// Read memberships only after callback verification of issuer, audience and nonce.
func (h *handler) createSession(ctx context.Context, id *oidc.IDToken, hash []byte, expires time.Time) error {
	if h.GroupLogin == nil {
		return h.db.CreateSession(ctx, id.Issuer, id.Subject, hash, "v1", expires)
	}
	var membership struct {
		Groups []string `json:"groups"`
	}
	if err := id.Claims(&membership); err != nil {
		return err
	}
	return h.GroupLogin(ctx, id.Issuer, id.Subject, hash, "v1", expires, membership.Groups)
}
