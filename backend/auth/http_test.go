package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"king/backend/store"
)

type fakeStore struct {
	repository
	revoked bool
	size    int
}

func (f *fakeStore) Session(context.Context, []byte) (store.Session, error) {
	if f.revoked {
		return store.Session{}, store.ErrUnauthorized
	}
	return store.Session{PrincipalID: 7, DisplayName: "Admin", CSRFSecretRef: "private", PageSize: f.size, ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (f *fakeStore) Logout(context.Context, []byte) error { f.revoked = true; return nil }
func (f *fakeStore) SetPageSize(_ context.Context, _ []byte, size int) error {
	f.size = size
	return nil
}
func (f *fakeStore) Environments(context.Context, []byte) ([]store.Environment, error) {
	return []store.Environment{{Slug: "dev", DisplayName: "DEV"}}, nil
}
func (f *fakeStore) Target(_ context.Context, _ []byte, slug string) (store.TargetAccess, error) {
	if slug != "dev" {
		return store.TargetAccess{}, store.ErrForbidden
	}
	return store.TargetAccess{Environment: store.Environment{Slug: slug}, SecretRef: "private"}, nil
}
func (f *fakeStore) TakeLogin(context.Context, []byte, []byte) (store.Login, error) {
	return store.Login{}, store.ErrLogin
}

func TestExpiredCallbackDoesNotIssueSession(t *testing.T) {
	h := handler{db: &fakeStore{}}
	r := httptest.NewRequest("GET", "/auth/callback?code=test&state=expired", nil)
	r.AddCookie(&http.Cookie{Name: loginCookie, Value: "browser"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 || len(w.Result().Cookies()) != 0 || !strings.Contains(w.Body.String(), w.Header().Get("X-Request-Id")) {
		t.Fatal("invalid callback response")
	}
}

func TestSessionProtectsPreferencesAndGateway(t *testing.T) {
	db := &fakeStore{size: 25}
	h := handler{Config: Config{Origin: "https://king.test", IdleTTL: time.Minute}, db: db}
	seed := httptest.NewRecorder()
	h.issueSession(seed, "test", time.Now().Add(time.Hour))
	cookie := seed.Result().Cookies()[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.Domain != "" || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("unsafe cookie")
	}
	origin, csrf := h.Origin, ""
	request := func(method, path, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.AddCookie(cookie)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Request-Id") == "" || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("%s %s unexpected response, status %d", method, path, w.Code)
		}
		return w.Body.String()
	}
	var s struct{ UserID, Role, CSRFToken string }
	if json.Unmarshal([]byte(request("GET", "/api/session", "", 200)), &s) != nil || s.UserID != "7" || s.Role != "Administrator" || s.CSRFToken == "" {
		t.Fatal("invalid session")
	}
	request("POST", "/auth/logout", "", 403)
	csrf = s.CSRFToken
	request("PATCH", "/api/preferences", `{"pageSize":50,"env":"dev"}`, 400)
	request("PATCH", "/api/preferences", `{"pageSize":50}`, 204)
	if db.size != 50 {
		t.Fatal("preference not persisted")
	}
	if !strings.Contains(request("GET", "/api/environments", "", 200), `"capabilities":[]`) {
		t.Fatal("unexpected capabilities")
	}
	request("GET", "/api/environments/dev/admin", "", 404)
	calls := 0
	h.Gateway = func(w http.ResponseWriter, r *http.Request, hash []byte, target store.TargetAccess) {
		calls++
		if target.Slug != "dev" || len(hash) != 32 {
			t.Fatal("invalid target or hash")
		}
		w.WriteHeader(204)
	}
	request("GET", "/api/environments/prod/admin", "", 403)
	request("GET", "/api/environments/prod/capabilities", "", 403)
	request("POST", "/api/environments/dev/capabilities", "", 404)
	request("GET", "/api/environments/dev/capabilities", "", 204)
	request("GET", "/api/environments/dev/audit-events", "", 204)
	request("GET", "/api/environments/dev/governance", "", 204)
	request("POST", "/api/environments/dev/governance/previews", "", 204)
	request("GET", "/api/environments/dev/workspaces/11111111-1111-1111-1111-111111111111/governance", "", 404)
	request("GET", "/api/environments/dev/workspaces/11111111-1111-1111-1111-111111111111/audit-events", "", 403)
	origin = "https://other.test"
	request("POST", "/api/environments/dev/previews", "", 403)
	origin = h.Origin
	request("POST", "/api/environments/dev/previews", "", 204)
	request("POST", "/auth/logout", "", 204)
	request("GET", "/api/environments/dev/admin/", "", 401)
	if calls != 5 {
		t.Fatal("unexpected gateway calls")
	}
}
