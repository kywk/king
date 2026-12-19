package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"king/backend/store"
)

func TestCapabilitiesIntersectPolicyAndGateway(t *testing.T) {
	t.Setenv("KING_SECRET_TEST_CAPS", "fixture")
	for _, tc := range []struct {
		name, env, version, database, role string
		loaded, schema, writable, plugins  bool
		limitation                         string
	}{
		{"allowed", "dev", "3.9.5", "postgres", "traditional", true, true, true, true, ""},
		{"disabled", "prod", "3.9.5", "postgres", "traditional", true, true, false, false, ""},
		{"version", "dev", "3.9.6", "postgres", "traditional", true, true, false, false, "UNSUPPORTED_GATEWAY"},
		{"db-less", "dev", "3.9.5", "off", "traditional", true, true, false, false, "UNSUPPORTED_GATEWAY"},
		{"role", "dev", "3.9.5", "postgres", "data_plane", true, true, false, false, "UNSUPPORTED_GATEWAY"},
		{"unloaded", "dev", "3.9.5", "postgres", "traditional", false, true, true, false, ""},
		{"schema", "dev", "3.9.5", "postgres", "traditional", true, false, true, false, "SCHEMA_UNAVAILABLE"},
		{"denied", "dev", "", "", "", false, false, false, false, "ROOT_UNAVAILABLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					if tc.version == "" {
						w.WriteHeader(403)
						return
					}
					fmt.Fprintf(w, `{"version":%q,"configuration":{"database":%q,"role":%q},"plugins":{"available_on_server":{"cors":%t,"key-auth":%t,"unknown":true,"king-demo":{"version":"1.0.0"}}}}`, tc.version, tc.database, tc.role, tc.loaded, tc.loaded)
					return
				}
				if !tc.writable || !tc.loaded || (r.URL.Path != "/schemas/plugins/cors" && r.URL.Path != "/schemas/plugins/key-auth") {
					t.Errorf("unexpected probe %s", r.URL.Path)
				}
				if !tc.schema {
					w.WriteHeader(403)
					return
				}
				fmt.Fprint(w, `{"fields":[{"config":{"type":"record"}}]}`)
			}))
			defer server.Close()
			p, err := NewWritePolicy(tc.env, "dev:services,dev:plugins,dev:consumers,dev:certificates,dev:keys,dev:key-sets,dev:vaults")
			if err != nil {
				t.Fatal(err)
			}
			target := store.TargetAccess{Environment: store.Environment{Slug: "dev"}, BaseURL: server.URL, SecretRef: "KING_SECRET_TEST_CAPS"}
			w := httptest.NewRecorder()
			p.CapabilitiesHTTP(w, httptest.NewRequest("GET", "/api/environments/dev/capabilities", nil), target, false)
			var result capabilityList
			if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Scope.Environment != "dev" || result.Revision == "" {
				t.Fatal(w.Body.String())
			}
			ids := map[string]bool{}
			for _, op := range result.Operations {
				ids[op.ID] = true
				if op.ID == "plugins.create" && ((op.Plugin != "cors" && op.Plugin != "key-auth") || !slices.Equal(op.Scopes, []string{"global", "route", "service"})) {
					t.Fatal(op)
				}
			}
			for _, kind := range []string{"services", "consumers", "upstreams", "targets", "certificates", "ca_certificates", "snis", "keys", "key-sets", "vaults"} {
				if !ids[kind+".list"] || !ids[kind+".get"] {
					t.Errorf("missing read operations for %s", kind)
				}
			}
			for _, id := range []string{"services.update", "consumers.delete", "certificates.create", "keys.update", "key-sets.delete", "vaults.create"} {
				if ids[id] != tc.writable {
					t.Errorf("%s = %t, want %t", id, ids[id], tc.writable)
				}
			}
			if !ids["health.list"] || !ids["status.read"] || ids["key-auth.list"] != tc.loaded || ids["key-auth.get"] != tc.loaded || ids["key-auth.create"] != tc.plugins {
				t.Fatal(result)
			}
			if ids["routes.create"] || ids["upstreams.update"] || ids["targets.create"] || ids["snis.delete"] || ids["king-demo.read"] || ids["plugins.create"] != tc.plugins || (tc.limitation != "" && !slices.Contains(result.Limitations, tc.limitation)) {
				t.Fatal(result)
			}
		})
	}
}
