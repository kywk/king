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
		loaded, schema, services, plugins  bool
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
					fmt.Fprintf(w, `{"version":%q,"configuration":{"database":%q,"role":%q},"plugins":{"available_on_server":{"cors":%t,"unknown":true}}}`, tc.version, tc.database, tc.role, tc.loaded)
					return
				}
				if !tc.services || !tc.loaded || r.URL.Path != "/schemas/plugins/cors" {
					t.Errorf("unexpected probe %s", r.URL.Path)
				}
				if !tc.schema {
					w.WriteHeader(403)
					return
				}
				fmt.Fprint(w, `{"fields":[{"config":{"type":"record"}}]}`)
			}))
			defer server.Close()
			p, err := NewWritePolicy(tc.env, "dev:services,dev:plugins")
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
				if op.ID == "plugins.create" && (op.Plugin != "cors" || !slices.Equal(op.Scopes, []string{"global", "route", "service"})) {
					t.Fatal(op)
				}
			}
			if !ids["services.list"] || ids["routes.create"] || ids["consumers.delete"] || ids["king-demo.read"] || ids["services.update"] != tc.services || ids["plugins.create"] != tc.plugins || (tc.limitation != "" && !slices.Contains(result.Limitations, tc.limitation)) {
				t.Fatal(result)
			}
		})
	}
}
