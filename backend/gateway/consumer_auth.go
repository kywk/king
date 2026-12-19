package gateway

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

type credentialSpec struct {
	plugin string
	fields writeSchema
}

var credentialID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func explicitSecret(v any) bool {
	s, ok := v.(string)
	return ok && writeString(s) && strings.TrimSpace(s) != "" && !strings.HasPrefix(s, "{vault://")
}

var credentials = map[string]credentialSpec{
	"basic-auth": {"basic-auth", writeSchema{"username": consumerIdentifier, "password": explicitSecret}},
	"key-auth":   {"key-auth", writeSchema{"key": explicitSecret}},
	"hmac-auth":  {"hmac-auth", writeSchema{"username": consumerIdentifier, "secret": explicitSecret}},
	"jwt":        {"jwt", writeSchema{"key": explicitSecret, "secret": explicitSecret, "algorithm": writeEnum("HS256", "HS384", "HS512")}},
	"oauth2":     {"oauth2", writeSchema{"name": consumerIdentifier, "client_id": consumerIdentifier, "client_secret": explicitSecret, "redirect_uris": func(v any) bool { return writeStrings(v) && len(v.([]any)) > 0 }}},
	"acls":       {"acl", writeSchema{"group": consumerIdentifier}},
}

// Kong also accepts aliases such as API keys. Keep those out of URLs and audit records.
func credentialPath(parts []string) bool {
	return (len(parts) == 3 || len(parts) == 4 && credentialID.MatchString(parts[3])) && parts[0] == "consumers" && credentialID.MatchString(parts[1]) && credentials[parts[2]].plugin != ""
}

func privateField(k string) bool {
	switch k {
	case "password", "secret", "key", "client_secret", "provision_key", "token":
		return true
	}
	return false
}

func credentialProjection(spec credentialSpec, obj readObject) readObject {
	id, _ := obj["id"].(string)
	if !credentialID.MatchString(id) {
		return nil
	}
	out := readObject{"id": id}
	for k, check := range spec.fields {
		if !privateField(k) && check(obj[k]) {
			out[k] = obj[k]
		}
	}
	return out
}

func (op writeOperation) resolveCredential(ctx context.Context, c connector, spec credentialSpec) (writePlan, error) {
	plan := writePlan{path: "/consumers/" + op.parentRef + "/" + op.kind, scope: writeObject{}}
	for k, v := range op.body {
		if spec.fields[k] == nil || !spec.fields[k](v) {
			return plan, writeInvalid
		}
	}
	creating := op.method == "POST"
	if creating && len(op.body) != len(spec.fields) {
		return plan, writeInvalid
	}
	parent, err := c.lookup(ctx, "consumers", op.parentRef, false)
	if err != nil {
		return plan, err
	}
	if parent.data["id"] != op.parentRef {
		return plan, writeConflict
	}
	plan.scope["consumer"] = parent.data
	schema := pluginSchema(ctx, c, spec.plugin)
	if schema == nil {
		return plan, &writeError{403, "SCHEMA_UNAVAILABLE"}
	}
	plan.scope["schema"] = schema
	plan.id = op.ref
	if creating {
		plan.id = op.generatedID
		op.body["id"] = plan.id
	}
	res, err := c.lookup(ctx, plan.path[1:], plan.id, creating)
	if err != nil {
		return plan, err
	}
	if !creating {
		if res.data["id"] != plan.id || writeRef(res.data, "consumer") != op.parentRef {
			return plan, writeConflict
		}
		if op.kind == "jwt" && op.method == "PATCH" && !spec.fields["algorithm"](res.data["algorithm"]) {
			return plan, writeInvalid
		}
		// Kong requires both fields on rotation. Preserve the stored policy.
		if op.kind == "oauth2" && op.body["client_secret"] != nil {
			if !writeBool(res.data["hash_secret"]) {
				return plan, writeInvalid
			}
			op.body["hash_secret"] = res.data["hash_secret"]
		}
		plan.before, plan.etag = res.data, res.etag
		plan.path += "/" + plan.id
	}
	return plan, nil
}

func validProvisioning(name string, body writeObject) bool {
	if name != "oauth2" {
		return true
	}
	cfg, _ := body["config"].(writeObject)
	return explicitSecret(cfg["provision_key"])
}

func init() {
	for kind, spec := range credentials {
		writeFields[kind] = spec.fields
	}
	for name, fields := range map[string]writeSchema{
		"key-auth":  {"key_names": writeStrings, "key_in_header": writeBool, "key_in_query": writeBool, "key_in_body": writeBool, "run_on_preflight": writeBool, "hide_credentials": writeBool},
		"hmac-auth": {"clock_skew": writeNumber, "validate_request_body": writeBool, "enforce_headers": writeNullable(writeStrings), "algorithms": writeStrings, "hide_credentials": writeBool},
		"jwt":       {"uri_param_names": writeStrings, "cookie_names": writeNullable(writeStrings), "header_names": writeStrings, "key_claim_name": writeString, "secret_is_base64": writeBool, "claims_to_verify": writeNullable(writeStrings), "maximum_expiration": writeNumber, "run_on_preflight": writeBool},
		"acl":       {"allow": writeNullable(writeStrings), "deny": writeNullable(writeStrings), "hide_groups_header": writeBool, "always_use_authenticated_groups": writeBool},
		"oauth2":    {"provision_key": explicitSecret, "enable_client_credentials": writeBool, "hide_credentials": writeBool, "token_expiration": writeNumber, "mandatory_scope": writeBool, "scopes": writeNullable(writeStrings), "enable_authorization_code": writeBool, "enable_implicit_grant": writeBool, "enable_password_grant": writeBool, "accept_http_if_already_terminated": writeBool, "global_credentials": writeBool, "auth_header_name": writeString, "refresh_token_ttl": writeNumber, "reuse_refresh_token": writeBool, "pkce": writeString},
	} {
		if name != "acl" {
			fields["anonymous"] = writeNullable(writeIdentifier)
			fields["realm"] = writeNullable(writeString)
		}
		writeConfigs[name] = fields
		var keys []string
		for k := range fields {
			if !privateField(k) {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		readConfigKeys[name] = strings.Join(keys, " ")
	}
}

func credentialKind(plugin string) string {
	for kind, spec := range credentials {
		if spec.plugin == plugin {
			return kind
		}
	}
	return ""
}

func (out *capabilityList) addCredentialReads(root writeObject) {
	for _, name := range manageablePlugins(root) {
		if kind := credentialKind(name); kind != "" {
			out.Operations = append(out.Operations, operation{ID: kind + ".list"}, operation{ID: kind + ".get"})
		}
	}
}

func (out *capabilityList) addCredentialWrites(plugin string) {
	if kind := credentialKind(plugin); kind != "" {
		for _, action := range []string{"create", "update", "delete"} {
			out.Operations = append(out.Operations, operation{ID: kind + "." + action, Scopes: []string{"consumer"}})
		}
	}
}
