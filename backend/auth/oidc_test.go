package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"net/http/httptest"
	"net/url"
	"testing"

	"king/backend/store"
)

type loginStore struct {
	fakeStore
	saved store.Login
}

func (s *loginStore) SaveLogin(_ context.Context, l store.Login) error {
	s.saved = l
	return nil
}

func TestLoginReturnScope(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	const plugin = "/dev/plugins/basic-auth/create"
	block, _ := aes.NewCipher(make([]byte, 32))
	seal, _ := cipher.NewGCMWithRandomNonce(block)
	for path, allowed := range map[string]bool{
		"/dev/workspaces/" + id + "/routes/create?serviceId=" + id:  true,
		"/dev/workspaces/default/services":                          false,
		"/dev/workspaces/" + id + "/workspaces/" + id + "/services": false,

		plugin + "?consumerId=" + id:                         false,
		plugin:                                               true,
		plugin + "?routeId=" + id:                            true,
		plugin + "?serviceId=" + id:                          true,
		"/dev/plugins/select?routeId=" + id:                  true,
		"/dev/routes/create?serviceId=" + id:                 true,
		"/dev/routes/create?routeId=" + id:                   false,
		"/dev/services?serviceId=" + id:                      false,
		plugin + "?routeId=" + id + "&routeId=" + id:         false,
		plugin + "?routeId=" + id + "&serviceId=" + id:       false,
		plugin + "?routeId=":                                 false,
		plugin + "?routeId=../prod":                          false,
		plugin + "?redirect=https://example.org":             false,
		plugin + "?routeId=" + id + "#x":                     false,
		"//example.org":                                      false,
		"/dev/upstreams/" + id + "/targets":                  true,
		"/dev/upstreams/" + id + "/edit":                     true,
		"/dev/tls":                                           true,
		"/dev/tls?consumerId=" + id:                          false,
		"/dev/consumers/create":                              true,
		"/dev/consumers/" + id + "/edit":                     true,
		"/dev/plugins/rate-limiting/create?consumerId=" + id: true,
		"/dev/plugins/select?consumerId=" + id:               true,
	} {
		db := &loginStore{}
		h := handler{db: db, seal: seal}
		w := httptest.NewRecorder()
		h.login(w, httptest.NewRequest("GET", "/auth/login?returnTo="+url.QueryEscape(path), nil))
		wantStatus, wantPath := 400, ""
		if allowed {
			wantStatus, wantPath = 302, path
			if slug, ok := returnEnvironment(path); !ok || slug != "dev" {
				t.Errorf("unexpected return environment for %s: %q", path, slug)
			}
		}
		if w.Code != wantStatus || db.saved.ReturnPath != wantPath {
			t.Errorf("%s: status %d, saved %q", path, w.Code, db.saved.ReturnPath)
		}
	}
}
