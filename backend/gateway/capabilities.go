package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"king/backend/store"
)

type operation struct {
	ID     string   `json:"id"`
	Plugin string   `json:"plugin,omitempty"`
	Scopes []string `json:"scopes,omitempty"`
}

type capabilityList struct {
	Revision string `json:"revision"`
	Scope    struct {
		Environment string  `json:"environment"`
		WorkspaceID *string `json:"workspaceId"`
	} `json:"scope"`
	Plugins     []inventoryEntry `json:"plugins,omitempty"`
	Operations  []operation      `json:"operations"`
	Limitations []string         `json:"limitations"`
}

// Bind confirmations to the effective deployment policy as well as Target.Revision.
func (p WritePolicy) PreviewKey(key []byte, slug string, demo bool) []byte {
	mac := hmac.New(sha256.New, key)
	_ = json.NewEncoder(mac).Encode([]any{"king.policy.v1", slug, p.Capabilities(slug), demo})
	return mac.Sum(nil)
}

func pluginSchema(ctx context.Context, c connector, name string) writeObject {
	res, err := c.call(ctx, "GET", "/schemas/plugins/"+name, nil, "")
	fields, _ := res.data["fields"].([]any)
	if err != nil || res.status != 200 || len(fields) == 0 || !releasedSchema(name, res.data) || res.data["name"] != nil && res.data["name"] != name {
		return nil
	}
	return res.data
}

// Target has already checked the active Administrator grant for this environment.
func (p WritePolicy) CapabilitiesHTTP(w http.ResponseWriter, r *http.Request, t store.TargetAccess, demo bool) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		writeReadError(w, 400, "INVALID_REQUEST", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	c, err := newConnector(t)
	var root writeResponse
	if err == nil {
		root, err = c.call(ctx, "GET", "/", nil, "")
	}
	out := capabilityList{Limitations: []string{}}
	out.Scope.Environment = t.Slug
	out.Operations = []operation{}
	if t.WorkspaceID != "" {
		out.Scope.WorkspaceID = &t.WorkspaceID
	}
	if t.Allows("workspaces") {
		out.Operations = append(out.Operations, operation{ID: "workspaces.list"})
	}
	for _, kind := range []string{"services", "routes", "plugins", "consumers", "upstreams", "targets", "certificates", "ca_certificates", "snis", "keys", "key-sets", "vaults"} {
		if !t.Allows(kind) {
			continue
		}
		out.Operations = append(out.Operations, operation{ID: kind + ".list"}, operation{ID: kind + ".get"})
	}
	if t.Allows("consumers") {
		out.addCredentialReads(root.data)
	}
	if t.Allows("status") {
		out.Operations = append(out.Operations, operation{ID: "status.read"}, operation{ID: "health.list"})
	}
	if !demo {
		removeDemo(root.data)
	} else {
		out.Operations = append(out.Operations, operation{ID: "king-demo.read"})
	}
	if err == nil && p.nativeIAMAllowed(t, root) {
		out.Operations = append(out.Operations, operation{ID: "iam-native.read"})
	}
	version, _ := root.data["version"].(string)
	switch {
	case err != nil || root.status != 200 || version == "":
		out.Limitations = append(out.Limitations, "ROOT_UNAVAILABLE")
	case !c.supports(root.data):
		out.Limitations = append(out.Limitations, "UNSUPPORTED_GATEWAY")
	default:
		if t.Allows("plugins") {
			out.Plugins = pluginInventory(root.data, c)
		}
		for _, kind := range writeKinds {
			if !t.Allows(kind) || (!p.allows(t.Slug, kind) && !(kind == "plugins" && p.allows(t.Slug, "consumers"))) {
				continue
			}
			if kind == groupKind {
				out.groupCapabilities(ctx, c, root.data)
				continue
			}
			if kind == "iam" {
				out.iamCapabilities(ctx, c)
				continue
			}
			if kind == "workspaces" {
				out.Operations = append(out.Operations, operation{ID: "workspaces.create"}, operation{ID: "workspaces.delete"})
				continue
			}
			add := func(name string, scopes ...string) {
				for _, action := range []string{"create", "update", "delete"} {
					out.Operations = append(out.Operations, operation{ID: kind + "." + action, Plugin: name, Scopes: scopes})
				}
			}
			if trafficKind(kind) && !out.trafficCapabilities(ctx, c, kind) {
				continue
			}
			if kind != "plugins" {
				add("")
				continue
			}
			for _, name := range manageablePlugins(root.data) {
				if !p.allows(t.Slug, "plugins") && credentialKind(name) == "" {
					continue
				}
				schema := pluginSchema(ctx, c, name)
				if schema == nil {
					if len(out.Limitations) == 0 {
						out.Limitations = append(out.Limitations, "SCHEMA_UNAVAILABLE")
					}
					continue
				}
				if p.allows(t.Slug, "consumers") {
					out.addCredentialWrites(name)
				}
				if !p.allows(t.Slug, "plugins") {
					continue
				}
				scopes := []string{"global", "route", "service"}
				if consumerPlugin(name, schema) {
					scopes = append(scopes, "consumer")
				}
				add(name, scopes...)
			}
		}
	}
	digest := sha256.New()
	_ = json.NewEncoder(digest).Encode([]any{t.Revision, p.Capabilities(t.Slug), out})
	out.Revision = hex.EncodeToString(digest.Sum(nil))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
