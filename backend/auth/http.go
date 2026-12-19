package auth

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"king/backend/store"
)

type repository interface {
	SaveLogin(context.Context, store.Login) error
	TakeLogin(context.Context, []byte, []byte) (store.Login, error)
	CreateSession(context.Context, string, string, []byte, string, time.Time) error
	Session(context.Context, []byte) (store.Session, error)
	Logout(context.Context, []byte) error
	SetPageSize(context.Context, []byte, int) error
	Environments(context.Context, []byte) ([]store.Environment, error)
	Target(context.Context, []byte, string) (store.TargetAccess, error)
}

const sessionCookie = "__Host-king_session"

func setCookie(w http.ResponseWriter, name, value string, expires time.Time) {
	c := &http.Cookie{Name: name, Value: value, Expires: expires, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func cookieValue(r *http.Request, name string) string {
	cookies := r.CookiesNamed(name)
	if len(cookies) != 1 {
		return ""
	}
	return cookies[0].Value
}

func (h *handler) signature(purpose, value string) string {
	return base64.RawURLEncoding.EncodeToString(mac(h.Key, purpose, value))
}

// The signed idle deadline can move, but the store key and CSRF token stay stable.
func (h *handler) issueSession(w http.ResponseWriter, token string, expires time.Time) {
	payload := token + "." + strconv.FormatInt(time.Now().Add(h.IdleTTL).UnixMilli(), 10)
	setCookie(w, sessionCookie, payload+"."+h.signature("idle", payload), expires)
}

func (h *handler) sessionToken(r *http.Request) string {
	parts := strings.Split(cookieValue(r, sessionCookie), ".")
	if len(parts) != 3 || !hmac.Equal([]byte(parts[2]), []byte(h.signature("idle", parts[0]+"."+parts[1]))) {
		return ""
	}
	until, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().UnixMilli() >= until {
		return ""
	}
	return parts[0]
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]string{"message": http.StatusText(status), "kingCode": code, "requestId": w.Header().Get("X-Request-Id")})
}

func storeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrLogin):
		loginFailed(w)
	case errors.Is(err, store.ErrUnauthorized):
		fail(w, 401, "SESSION_EXPIRED")
	case errors.Is(err, store.ErrForbidden):
		fail(w, 403, "FORBIDDEN")
	case errors.Is(err, store.ErrPageSize):
		fail(w, 400, "INVALID_REQUEST")
	default:
		fail(w, 503, "SERVICE_UNAVAILABLE")
	}
}

var gatewayPath = regexp.MustCompile(`^/api/environments/([a-z][a-z0-9-]{0,62})/(?:workspaces/([0-9a-f-]{36})/)?(admin(?:/.*)?|governance(?:/previews)?|previews|capabilities|workspaces|audit-events(?:/[A-Za-z0-9_-]{1,128}/reconciliation)?)$`)

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Request-Id", oauth2.GenerateVerifier())
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	path := r.URL.EscapedPath()
	route := r.Method + " " + path
	switch route {
	case "GET /auth/login":
		h.login(w, r)
		return
	case "GET /auth/callback":
		h.callback(w, r)
		return
	}
	token := h.sessionToken(r)
	if token == "" {
		fail(w, 401, "SESSION_EXPIRED")
		return
	}
	ctx := r.Context()
	hash := mac(h.Key, "session", token)
	s, err := h.db.Session(ctx, hash)
	if err != nil {
		storeError(w, err)
		return
	}
	csrf := h.signature("csrf:"+s.CSRFSecretRef, token)
	if r.Method != "GET" && (len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != h.Origin ||
		len(r.Header.Values("X-CSRF-Token")) != 1 || !hmac.Equal([]byte(r.Header.Get("X-CSRF-Token")), []byte(csrf))) {
		fail(w, 403, "FORBIDDEN")
		return
	}
	if route == "POST /auth/logout" {
		if err := h.db.Logout(ctx, hash); err != nil {
			storeError(w, err)
			return
		}
		setCookie(w, sessionCookie, "", time.Time{})
		w.WriteHeader(204)
		return
	}
	h.issueSession(w, token, s.ExpiresAt)
	switch route {
	case "GET /api/session":
		respond(w, 200, map[string]any{
			"userId":      strconv.FormatInt(s.PrincipalID, 10),
			"displayName": s.DisplayName,
			"role":        "Administrator",
			"csrfToken":   csrf,
			"pageSize":    s.PageSize,
		})
	case "PATCH /api/preferences":
		h.preferences(w, r, hash)
	case "GET /api/environments":
		h.environments(w, r, hash)
	default:
		m := gatewayPath.FindStringSubmatch(path)
		if m == nil || h.Gateway == nil ||
			m[2] != "" && strings.HasPrefix(m[3], "governance") ||
			m[3] == "previews" && r.Method != "POST" ||
			m[3] == "capabilities" && r.Method != "GET" {
			fail(w, 404, "NOT_FOUND")
			return
		}
		target, err := h.db.Target(ctx, hash, m[1])
		if err != nil {
			storeError(w, err)
			return
		}
		target.WorkspaceID = m[2]
		if m[2] != "" && !target.Granted(m[2]) || m[3] == "workspaces" && (!target.Enterprise || m[2] != "" || r.Method != "GET") {
			fail(w, 403, "FORBIDDEN")
			return
		}
		h.Gateway(w, r, hash, target)
	}
}

func (h *handler) preferences(w http.ResponseWriter, r *http.Request, hash []byte) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		fail(w, 415, "INVALID_REQUEST")
		return
	}
	// Read exactly one member, including rejecting duplicate keys and case variants.
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	start, _ := d.Token()
	key, _ := d.Token()
	var size int
	if start != json.Delim('{') || key != "pageSize" || d.Decode(&size) != nil || d.More() {
		fail(w, 400, "INVALID_REQUEST")
		return
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "INVALID_REQUEST")
		return
	}
	if err := h.db.SetPageSize(r.Context(), hash, size); err != nil {
		storeError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h *handler) environments(w http.ResponseWriter, r *http.Request, hash []byte) {
	envs, err := h.db.Environments(r.Context(), hash)
	if err != nil {
		storeError(w, err)
		return
	}
	type entry struct {
		store.Environment
		Capabilities []string `json:"capabilities"`
	}
	data := make([]entry, 0, len(envs))
	for _, env := range envs {
		caps := []string{}
		if h.Gateway != nil && h.Capabilities != nil {
			caps = append(caps, h.Capabilities(env)...)
			if h.CanGovern != nil && h.CanGovern(r.Context(), hash, env.Slug) {
				caps = append(caps, "king.governance")
			}
			slices.Sort(caps)
			caps = slices.Compact(caps)
		}
		data = append(data, entry{env, caps})
	}
	respond(w, 200, map[string]any{"data": data})
}
