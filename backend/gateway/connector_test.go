package gateway

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"king/backend/store"
)

func TestAdminCredentialsStayOnApprovedPath(t *testing.T) {
	for _, tc := range []struct{ auth, header, prefix string }{
		{"", "Authorization", "Bearer "}, {"api_key", "X-API-Key", ""}, {"user_token", "Kong-Admin-Token", ""},
	} {
		t.Run(tc.header, func(t *testing.T) {
			const secret = "test-credential"
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get(tc.header) != tc.prefix+secret || r.Header.Get("Cookie") != "" || strings.Contains(r.RequestURI, secret) {
					t.Error("wrong credential placement")
				}
				for _, name := range []string{"Authorization", "X-API-Key", "Kong-Admin-Token", "apikey"} {
					if name != tc.header && r.Header.Get(name) != "" {
						t.Error("extra credential")
					}
				}
				switch r.Method + " " + r.URL.Path {
				case "GET /admin/v1/services":
					fmt.Fprintf(w, `{"data":[],"next":"http://%s/admin/v1/services?offset=abc"}`, r.Host)
				case "GET /admin/v1/":
					fmt.Fprint(w, `{"version":"3.9.5","configuration":{"database":"postgres"}}`)
				case "GET /admin/v1/services/s1", "GET /admin/v1/services/s2":
					fmt.Fprintf(w, `{"id":%q,"host":"old.test"}`, strings.TrimPrefix(r.URL.Path, "/admin/v1/services/"))
				case "PATCH /admin/v1/services/s2":
					fmt.Fprint(w, `{"id":"s2","host":"new.test"}`)
				case "PATCH /admin/v1/services/s1":
					http.Error(w, secret, 403)
				case "GET /admin/v1/status":
					http.Error(w, secret, 401)
				default:
					t.Error("unexpected endpoint")
					w.WriteHeader(500)
				}
			}))
			defer server.Close()
			target := store.TargetAccess{Environment: store.Environment{Slug: "dev"}, BaseURL: server.URL + "/admin/v1", SecretRef: "KING_SECRET_TEST", Connection: store.Connection{AuthType: tc.auth}}
			if tc.auth == "api_key" {
				target.HeaderName = tc.header
			}
			t.Setenv(target.SecretRef, secret)
			db := &writeTestDB{target: target}
			for _, step := range []struct {
				method, path string
				status       int
				want         string
			}{
				{"GET", "/services?offset=start", 200, readPrefix + "/services?offset=abc"},
				{"PATCH", "/services/s2", 200, "new.test"},
				{"PATCH", "/services/s1", 403, "UPSTREAM_FORBIDDEN"},
				{"GET", "/status", 502, "UPSTREAM_AUTH_FAILED"},
			} {
				w := httptest.NewRecorder()
				w.Header().Set("X-Request-Id", "test")
				body := ""
				if step.method == "PATCH" {
					body = `{"host":"new.test"}`
				}
				r := httptest.NewRequest(step.method, readPrefix+step.path, strings.NewReader(body))
				r.Header.Set("Cookie", "browser")
				r.Header.Set("Authorization", "browser")
				if step.method == "GET" {
					Read(w, r, target)
				} else {

					r.Header.Set("Content-Type", "application/json")
					WritePolicy{environments: []string{"dev"}}.Write(w, r, nil, target, db, nil)
				}
				if w.Code != step.status || !strings.Contains(w.Body.String(), step.want) || strings.Contains(w.Body.String(), secret) {
					t.Fatalf("unexpected %s result %d", step.path, w.Code)
				}
			}
			if calls.Load() != 8 || db.outcome != "failed" {
				t.Fatal("unexpected retry or audit outcome")
			}
		})
	}
}
