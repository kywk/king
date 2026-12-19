package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"

	"king/backend/store"
)

func GovernanceHTTP(w http.ResponseWriter, r *http.Request, hash []byte, t store.TargetAccess, db *store.Store, key []byte, g store.Governance) {
	w.Header().Set("Content-Type", "application/json")
	requestID := w.Header().Get("X-Request-Id")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"kingCode": code, "requestId": requestID, "message": http.StatusText(status)})
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if !db.CanGovern(ctx, g, hash, t.Slug) {
		fail(403, "FORBIDDEN")
		return
	}
	preview := strings.HasSuffix(r.URL.Path, "/previews")
	if r.URL.RawQuery != "" || r.Method != "POST" && (preview || r.Method != "GET") {
		fail(400, "INVALID_REQUEST")
		return
	}
	var c *store.GovernanceChange
	id := r.Header.Get("X-King-Preview")
	if r.Method == "POST" {
		c = &store.GovernanceChange{}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		if err != nil || media != "application/json" || readErr != nil || len(r.Header.Values("Content-Type")) != 1 || len(r.Header.Values("X-King-Preview")) > 1 || store.DecodeConfig(body, c) != nil || preview && id != "" {
			fail(400, "INVALID_REQUEST")
			return
		}
		if preview {
			id = writePreviewID()
		} else if id == "" {
			fail(428, "PREVIEW_REQUIRED")
			return
		}
		if target, ok := g.Targets[c.Slug]; ok && c.Kind == "environment" && c.Enabled != nil && *c.Enabled && !store.ValidCredential(os.Getenv(target.SecretRef)) {
			fail(503, "TARGET_UNAVAILABLE")
			return
		}
	}
	result, err := db.Govern(ctx, g, store.Write{TokenHash: hash, Slug: t.Slug, Revision: t.Revision, RequirePreview: true}, c, key, id, requestID, preview)
	switch {
	case err == nil:
		_ = json.NewEncoder(w).Encode(result)
	case errors.Is(err, store.ErrForbidden):
		fail(403, "FORBIDDEN")
	case errors.Is(err, store.ErrManifest):
		fail(400, "INVALID_REQUEST")
	case errors.Is(err, store.ErrNoAdmin):
		fail(409, "LAST_ADMIN")
	case errors.Is(err, store.ErrConflict):
		fail(409, "PREVIEW_CONFLICT")
	default:
		fail(503, "AUDIT_UNAVAILABLE")
	}
}
