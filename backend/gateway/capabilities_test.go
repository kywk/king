package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"king/backend/store"
)

func TestCapabilitiesIntersectPolicyAndGateway(t *testing.T) {
	t.Setenv("KING_SECRET_TEST_CAPS", "fixture")
	auth := map[string]string{"basic-auth": "basic-auth", "key-auth": "key-auth", "hmac-auth": "hmac-auth", "jwt": "jwt", "oauth2": "oauth2", "acl": "acls"}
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
					available := writeObject{"cors": tc.loaded, "unknown": true, "ldap-auth": true, "king-demo": writeObject{"version": "1.0.0"}}
					for name := range auth {
						available[name] = tc.loaded
						if tc.loaded && name != "key-auth" {
							available[name] = writeObject{"version": OSSPluginVersion}
						}
					}
					_ = json.NewEncoder(w).Encode(writeObject{"version": tc.version, "configuration": writeObject{"database": tc.database, "role": tc.role}, "plugins": writeObject{"available_on_server": available}})
					return
				}
				plugin, ok := strings.CutPrefix(r.URL.Path, "/schemas/plugins/")
				if !ok || !tc.writable || !tc.loaded || (plugin != "cors" && auth[plugin] == "") {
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
			if slices.ContainsFunc(result.Plugins, func(row inventoryEntry) bool { return row.Name == "king-demo" }) {
				t.Fatal("disabled demo in inventory")
			}
			ids := map[string]bool{}
			for _, op := range result.Operations {
				ids[op.ID] = true
				if op.Plugin != "" {
					if (op.Plugin != "cors" && auth[op.Plugin] == "") || !slices.Equal(op.Scopes, []string{"global", "route", "service"}) {
						t.Fatal(op)
					}
					ids[op.Plugin+"/"+op.ID] = true
				} else if kind, action, _ := strings.Cut(op.ID, "."); credentials[kind].plugin != "" && action != "list" && action != "get" && !slices.Equal(op.Scopes, []string{"consumer"}) {
					t.Fatal(op)
				}
			}
			for plugin, kind := range auth {
				if tc.plugins && !slices.ContainsFunc(result.Plugins, func(row inventoryEntry) bool {
					return row.Name == plugin && row.Loaded && !row.Extra && row.Fields != "" && !strings.Contains(row.Fields, "provision_key")
				}) {
					t.Error(plugin)
				}
				if ids[kind+".list"] != tc.loaded || ids[kind+".get"] != tc.loaded {
					t.Error(kind)
				}
				for _, action := range []string{"create", "update", "delete"} {
					if ids[kind+"."+action] != tc.plugins || ids[plugin+"/plugins."+action] != tc.plugins {
						t.Error(plugin, action)
					}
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
			if !ids["health.list"] || !ids["status.read"] {
				t.Fatal(result)
			}
			if ids["routes.create"] || ids["upstreams.update"] || ids["targets.create"] || ids["snis.delete"] || ids["king-demo.read"] || ids["plugins.create"] != tc.plugins || (tc.limitation != "" && !slices.Contains(result.Limitations, tc.limitation)) {
				t.Fatal(result)
			}
		})
	}
}
