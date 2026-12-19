package gateway

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"king/backend/store"
)

func TestWritePolicyCapabilities(t *testing.T) {
	for _, tc := range []struct {
		resources, slug string
		want            []string
	}{
		{"", "dev", []string{"services.write", "routes.write", "plugins.write"}},
		{"dev:consumers,dev:upstreams,dev:targets", "dev", []string{"consumers.write", "upstreams.write", "targets.write"}},
		{"dev:services,prod:plugins,dev:routes", "dev", []string{"services.write", "routes.write"}},
		{"prod:plugins", "dev", nil},
		{"uat:plugins", "uat", nil},
	} {
		p, err := NewWritePolicy("dev,prod", tc.resources)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Capabilities(tc.slug); !slices.Equal(got, tc.want) {
			t.Errorf("%q for %s: got %v, want %v", tc.resources, tc.slug, got, tc.want)
		}
	}
}

func TestWritePolicyRejectsInvalidEntries(t *testing.T) {
	for _, raw := range []string{"dev", ":services", "DEV:routes", "dev:", "dev:credentials", "dev:routes:plugins", "dev:services,", "dev:services, prod:plugins"} {
		if _, err := NewWritePolicy("dev", raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestWritePolicyChecksNestedKindForPreviewAndSubmit(t *testing.T) {
	target := store.TargetAccess{Environment: store.Environment{Slug: "prod", IsProduction: true}}
	for _, tc := range []struct{ path, body string }{
		{"/previews", `{"method":"POST","path":"/services/example/plugins","body":{"name":"cors"}}`},
		{"/admin/services/example/plugins", `{"name":"cors"}`},
	} {
		request := func() *http.Request {
			r := httptest.NewRequest("POST", "/api/environments/prod"+tc.path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			if tc.path != "/previews" {
				r.Header.Set("X-King-Preview", "preview")
			}
			return r
		}
		for _, rule := range []struct{ env, resources string }{
			{"prod", "prod:services"}, {"dev", "prod:plugins"},
		} {
			p, err := NewWritePolicy(rule.env, rule.resources)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			p.Write(w, request(), nil, target, nil, nil)
			if w.Code != 403 {
				t.Errorf("%s with %v: got %d", tc.path, rule, w.Code)
			}
		}
		p, err := NewWritePolicy("prod", "prod:plugins")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.writeParse(request(), target); err != nil {
			t.Errorf("%s denied child permission: %v", tc.path, err)
		}
	}
}
