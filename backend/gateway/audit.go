package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"king/backend/store"
)

type AuditPolicy struct {
	Read, Reconcile []string
	Writes          WritePolicy
	Recovery        WritePolicy
}

// Recovery must never expand the resource list of a write-enabled environment.
func (p AuditPolicy) reconciliationKinds(slug string) []string {
	if !slices.Contains(p.Reconcile, slug) {
		return nil
	}
	policy := p.Writes
	if !slices.Contains(policy.environments, slug) {
		// Unlike normal writes, an empty recovery resource list grants nothing.
		if len(p.Recovery.resources) == 0 {
			return nil
		}
		policy = p.Recovery
	}
	var kinds []string
	for _, kind := range writeKinds {
		if policy.allows(slug, kind) {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func (p AuditPolicy) Capabilities(slug string) []string {
	if !slices.Contains(p.Read, slug) {
		return nil
	}
	result := []string{"audit.read"}
	if len(p.reconciliationKinds(slug)) > 0 {
		result = append(result, "audit.reconcile")
	}
	return result
}

var requestPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
var ticketPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,15}-[0-9]{1,16}$`)

func resolution(w http.ResponseWriter, r *http.Request) (store.Resolution, bool) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		return store.Resolution{}, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	obj, ok := writeDecode(raw)
	outcome, _ := obj["outcome"].(string)
	reason, _ := obj["reason"].(string)
	ref, _ := obj["evidenceRef"].(string)
	// Store only review codes and ticket identifiers, never free-form logs or URLs.
	return store.Resolution{Outcome: outcome, Reason: reason, EvidenceRef: ref}, err == nil && ok && len(obj) == 3 &&
		(outcome == "succeeded" || outcome == "failed") && (reason == "gateway-verified" || reason == "change-record-verified") && ticketPattern.MatchString(ref)
}

func auditCursor(key []byte, w store.Write, f store.AuditFilter) string {
	mac := hmac.New(sha256.New, key)
	_ = json.NewEncoder(mac).Encode([]any{"king.audit.v1", w, f})
	return strconv.FormatInt(f.Before, 10) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func auditFilter(raw string, key []byte, w store.Write) (store.AuditFilter, bool) {
	var f store.AuditFilter
	q, err := url.ParseQuery(raw)
	if err != nil {
		return f, false
	}
	for name, values := range q {
		if len(values) != 1 || values[0] == "" {
			return f, false
		}
		v := values[0]
		switch name {
		case "requestId":
			if !requestPattern.MatchString(v) {
				return f, false
			}
			f.RequestID = v
		case "start", "end":
			t, e := time.Parse(time.RFC3339Nano, v)
			if e != nil {
				return f, false
			}
			if name == "start" {
				f.Start = &t
			} else {
				f.End = &t
			}
		case "cursor":
			id, _, _ := strings.Cut(v, ".")
			f.Before, err = strconv.ParseInt(id, 10, 64)
			if err != nil || f.Before <= 0 {
				return f, false
			}
		default:
			return f, false
		}
	}
	if f.Start != nil && f.End != nil && !f.Start.Before(*f.End) {
		return f, false
	}
	return f, f.Before == 0 || hmac.Equal([]byte(q.Get("cursor")), []byte(auditCursor(key, w, f)))
}

func (p AuditPolicy) Serve(w http.ResponseWriter, r *http.Request, hash []byte, t store.TargetAccess, db *store.Store, key []byte) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"kingCode": code, "requestId": w.Header().Get("X-Request-Id"), "message": http.StatusText(status)})
	}
	caps := p.Capabilities(t.Slug)
	if !slices.Contains(caps, "audit.read") {
		fail(403, "FORBIDDEN")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	auth := store.Write{Scope: store.Scope{WorkspaceID: t.WorkspaceID}, TokenHash: hash, Slug: t.Slug, Revision: t.Revision}
	path := strings.TrimPrefix(r.URL.Path, t.Prefix()+"/audit-events")
	var err error
	switch {
	case r.Method == "GET" && path == "":
		f, ok := auditFilter(r.URL.RawQuery, key, auth)
		if !ok {
			fail(400, "INVALID_REQUEST")
			return
		}
		var entries []store.AuditEntry
		entries, err = db.OwnAudit(ctx, auth, f)
		if err == nil {
			cursor := ""
			if len(entries) > store.AuditPageSize {
				entries = entries[:store.AuditPageSize]
				f.Before = entries[len(entries)-1].ID
				cursor = auditCursor(key, auth, f)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": entries, "next": cursor})
			return
		}
	case r.Method == "POST" && strings.HasSuffix(path, "/reconciliation"):
		if !slices.Contains(caps, "audit.reconcile") {
			fail(403, "FORBIDDEN")
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/"), "/reconciliation")
		v, ok := resolution(w, r)
		if !ok || !requestPattern.MatchString(id) || r.URL.RawQuery != "" {
			fail(400, "INVALID_REQUEST")
			return
		}
		var kinds []string
		for _, kind := range p.reconciliationKinds(t.Slug) {
			if !t.Allows(kind) {
				continue
			}
			kinds = append(kinds, kind)
			if kind == "consumers" {
				for credential := range credentials {
					kinds = append(kinds, credential)
				}
			}
		}
		err = db.ResolveOwn(ctx, auth, id, v, kinds)
		if err == nil {
			w.WriteHeader(204)
			return
		}
	default:
		fail(404, "NOT_FOUND")
		return
	}
	switch {
	case errors.Is(err, store.ErrForbidden):
		fail(403, "FORBIDDEN")
	case errors.Is(err, store.ErrOutcome), errors.Is(err, store.ErrConflict):
		fail(409, "AUDIT_CONFLICT")
	default:
		fail(503, "AUDIT_UNAVAILABLE")
	}
}
