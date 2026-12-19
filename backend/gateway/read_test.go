package gateway

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"king/backend/store"
)

const readPrefix = "/api/environments/dev/admin"

func TestDemoRequiresVerifiedVersion(t *testing.T) {
	for _, metadata := range []any{true, readObject{"version": "2.0.0"}} {
		if readPluginLoaded(readObject{"king-demo": metadata}, "king-demo") {
			t.Fatal("accepted unverified demo version")
		}
	}
}

func TestReadProjectsRegisteredOperations(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gateway-test" || r.Header.Get("Cookie") != "" || r.Header.Get("X-CSRF-Token") != "" {
			t.Error("unexpected upstream headers")
		}
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `{"version":"3.9","configuration":{"role":"traditional","pg_password":"hidden"},"plugins":{"available_on_server":{"cors":true,"key-auth":true,"oauth2":{"version":"3.9.5"},"basic-auth":false,"king-demo":{"priority":0,"version":"1.0.0"}}}}`)
		case "/schemas/plugins/cors":
			fmt.Fprint(w, `{"fields":[{"config":{"fields":[{"credentials":{"type":"boolean","default":false}}]}}]}`)
		case "/plugins/p1":
			fmt.Fprint(w, `{"name":"cors","config":{"headers":["Authorization"],"private_network":false,"token":"hidden"}}`)
		case "/schemas/plugins/king-demo":
			fmt.Fprint(w, `{"fields":[{"token":{"type":"string","default":"hidden"}},{"message":{"default":"hello"}}]}`)
		case "/services/orders/routes":
			fmt.Fprintf(w, `{"data":[{"name":"orders"}],"offset":"a+/=","next":"http://%s/services/orders/routes?offset=a%%2B%%2F%%3D"}`, r.Host)
		case "/routes/r/plugins":
			fmt.Fprint(w, `{"data":[{"name":"king-demo","config":{"token":"hidden","labels":["blue"],"message":"hello"}}],"next":null}`)
		case "/keys/item", "/key-sets/item", "/vaults/item":
			fmt.Fprint(w, `{"id":"item","name":"env","prefix":"test","pem":{"private_key":"hidden"},"jwk":"hidden","config":{"password":"hidden"}}`)
		case "/keys/denied":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"message":"hidden"}`)
		case "/consumers":
			fmt.Fprint(w, `{"data":[{"username":"tester","custom_id":"external","credentials":["hidden"]}]}`)
		case "/consumers/c":
			fmt.Fprint(w, `{"username":"tester","credentials":["hidden"]}`)
		case "/services":
			fmt.Fprint(w, `{"data":[],"next":"https://other.test/services?offset=1"}`)
		case "/services/redirect":
			http.Redirect(w, r, "/", 302)
		case "/schemas/services/validate", "/schemas/routes/validate", "/schemas/plugins/validate":
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("invalid validation request")
			}
			w.WriteHeader(400)
			fmt.Fprint(w, `{"code":2,"message":"schema violation","fields":{"name":"required field missing","token":"hidden"}}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer server.Close()
	target := store.TargetAccess{Environment: store.Environment{Slug: "dev"}, BaseURL: server.URL, SecretRef: "KING_SECRET_TEST_READ"}
	t.Setenv(target.SecretRef, "gateway-test")
	for _, tc := range []struct {
		demoEnvs, method, path string
		status                 int
		want                   string
	}{
		{"other", "GET", "/", 200, `"available_on_server":{"cors":true,"key-auth":true,"oauth2":true}`},
		{"other", "GET", "/plugins/enabled", 200, `{"enabled_plugins":["cors","key-auth","oauth2"]}`},
		{"other", "GET", "/schemas/plugins/king-demo", 404, "NOT_FOUND"},
		{"other", "GET", "/king-demo/info", 404, "NOT_FOUND"},
		{"other", "GET", "/routes/r/plugins", 200, `"data":[]`},
		{"dev", "GET", "", 200, `"edition":"community"`},
		{"dev", "GET", "/plugins/enabled", 200, `{"enabled_plugins":["cors","key-auth","king-demo","oauth2"]}`},
		{"dev", "GET", "/schemas/plugins/cors", 200, `"default":false`},
		{"dev", "GET", "/plugins/p1", 200, `"headers":["Authorization"],"private_network":false`},
		{"dev", "GET", "/schemas/plugins/king-demo", 200, `"default":"hello"`},
		{"dev", "GET", "/schemas/plugins/unloaded", 404, "NOT_FOUND"},
		{"dev", "GET", "/services/orders/routes?size=25", 200, readPrefix + "/services/orders/routes?offset=a%2B%2F%3D"},
		{"dev", "GET", "/routes/r/plugins", 200, `"labels":["blue"],"message":"hello"`},
		{"dev", "GET", "/keys/item", 200, `"private_present":true`},
		{"dev", "GET", "/key-sets/item", 200, `"name":"env"`},
		{"dev", "GET", "/vaults/item", 200, `"sample":false`},
		{"dev", "GET", "/keys/denied", 403, "UPSTREAM_FORBIDDEN"},
		{"dev", "GET", "/consumers", 200, "external"},
		{"dev", "GET", "/consumers/c", 200, "tester"},
		{"dev", "GET", "/services", 502, "UPSTREAM_ERROR"},
		{"dev", "GET", "/services/redirect", 502, "UPSTREAM_ERROR"},
		{"dev", "POST", "/schemas/services/validate", 400, `"code":2`},
		{"dev", "POST", "/schemas/routes/validate", 400, "required field missing"},
		{"dev", "POST", "/schemas/plugins/validate", 400, `"requestId":"req-1"`},
		{"dev", "GET", "/services/a%2Fb", 400, "INVALID_REQUEST"},
		{"dev", "GET", "/services?size=1&size=2", 400, "INVALID_REQUEST"},
		{"dev", "GET", "/consumers/c/key-auth", 404, "NOT_FOUND"},
		{"dev", "POST", "/services", 404, "NOT_FOUND"},
	} {
		t.Run(tc.demoEnvs+"/"+tc.method+tc.path, func(t *testing.T) {
			t.Setenv("KING_DEMO_ENVIRONMENTS", tc.demoEnvs)
			body := ""
			if tc.method == "POST" {
				body = "{}"
			}
			req := httptest.NewRequest(tc.method, readPrefix+tc.path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer browser")
			req.Header.Set("Cookie", "session=test")
			req.Header.Set("X-CSRF-Token", "test")
			w := httptest.NewRecorder()
			w.Header().Set("X-Request-Id", "req-1")
			Read(w, req, target)
			got := w.Body.String()
			if w.Code != tc.status || !strings.Contains(got, tc.want) || strings.Contains(got, "hidden") || strings.Contains(got, server.URL) {
				t.Fatalf("got %d %s", w.Code, got)
			}
		})
	}
}
