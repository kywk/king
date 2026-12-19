package gateway

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestOSSPluginCatalogMatchesMatrixAndDeniesAccess(t *testing.T) {
	doc, err := os.ReadFile("../../docs/development/plugin-matrix.md")
	if err != nil {
		t.Fatal(err)
	}
	catalog := OSSPluginCatalog()
	if len(catalog) != 45 || strings.Count(string(doc), "\n| `") != 45 {
		t.Fatal("expected 45 bundled plugins in catalog and matrix")
	}
	scopes := map[PluginScope]string{
		PluginGlobal: "G",
		PluginGlobal | PluginService | PluginRoute:                  "GSR",
		PluginGlobal | PluginService | PluginRoute | PluginConsumer: "GSRC",
	}
	seen := map[string]bool{}
	for _, p := range catalog {
		if seen[p.Name] || p.Name == "" || p.Version != "3.9.5" || scopes[p.Scopes] == "" || p.Risk == "" || p.Dependencies == "" || p.DefaultRead || p.DefaultWrite {
			t.Fatalf("invalid or duplicate baseline: %+v", p)
		}
		seen[p.Name] = true
		row := fmt.Sprintf("| `%s` | %s | %s | %s |", p.Name, scopes[p.Scopes], p.Risk, p.Dependencies)
		if !strings.Contains(string(doc), row) {
			t.Errorf("missing matrix row %s", row)
		}
		if got, ok := LookupOSSPlugin(p.Name, p.Version); !ok || got != p {
			t.Errorf("lookup mismatch for %s", p.Name)
		}
	}
	catalog[0].DefaultWrite = true
	if OSSPluginCatalog()[0].DefaultWrite {
		t.Fatal("catalog mutation leaked")
	}
}

func TestLookupOSSPluginRejectsUnverifiedNamesAndVersions(t *testing.T) {
	for _, tc := range [][2]string{
		{"king-demo", "3.9.5"}, {"", "3.9.5"}, {"ACL", "3.9.5"}, {"acl ", "3.9.5"},
		{"response-rate-limiting", "3.9.5"}, {"acl", ""}, {"acl", "3.9.5.0"}, {"acl", "3.9.6"},
	} {
		if p, ok := LookupOSSPlugin(tc[0], tc[1]); ok || p != (PluginBaseline{}) {
			t.Errorf("unexpected match for %q", tc)
		}
	}
}
