package gateway

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

func readFields(obj readObject, keys string) readObject {
	out := readObject{}
	for _, key := range strings.Fields(keys) {
		if value, ok := obj[key]; ok {
			out[key] = value
		}
	}
	return out
}

func readPluginLoaded(available any, name string) bool {
	if name == "king-demo" {
		entries, _ := available.(readObject)
		metadata, _ := entries[name].(readObject)
		return metadata["version"] == "1.0.0"
	}
	switch v := available.(type) {
	case []any:
		for _, entry := range v {
			if entry == name {
				return true
			}
		}
	case readObject:
		// Kong 3.9.5 maps names to metadata, older responses use booleans.
		metadata, ok := v[name].(readObject)
		version, _ := metadata["version"].(string)
		return v[name] == true || ok && version != ""
	}
	return false
}

func supportedGateway(obj readObject) bool {
	cfg, _ := obj["configuration"].(readObject)
	return obj["version"] == "3.9.5" && cfg["database"] == "postgres" && (cfg["role"] == nil || cfg["role"] == "traditional")
}

func manageablePlugins(obj readObject) []string {
	plugins, _ := obj["plugins"].(readObject)
	names := []string{}
	for name := range writeConfigs {
		if releasedVersion(plugins["available_on_server"], name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func readRoot(obj readObject) readObject {
	out := readFields(obj, "version edition")
	out["king_write_supported"] = supportedGateway(obj)
	if edition, _ := out["edition"].(string); edition == "" {
		out["edition"] = "community"
	}
	if cfg, ok := obj["configuration"].(readObject); ok {
		out["configuration"] = readFields(cfg, "database role router_flavor")
	}
	if plugins, ok := obj["plugins"].(readObject); ok {
		p := readObject{}
		flags := readObject{}
		for _, name := range manageablePlugins(obj) {
			flags[name] = true
		}
		p["available_on_server"] = flags
		switch entries := plugins["enabled_in_cluster"].(type) {
		case []any:
			names := []string{}
			for _, item := range entries {
				if name, ok := item.(string); ok && readName.MatchString(name) {
					names = append(names, name)
				}
			}
			p["enabled_in_cluster"] = names
		case readObject:
			enabled := readObject{}
			for name := range entries {
				if readName.MatchString(name) && readPluginLoaded(entries, name) {
					enabled[name] = true
				}
			}
			p["enabled_in_cluster"] = enabled
		}
		out["plugins"] = p
	}
	return out
}

var readEntityKeys = map[string]string{
	"services":  "id name created_at updated_at tags enabled protocol host port path retries connect_timeout read_timeout write_timeout tls_verify tls_verify_depth ca_certificates client_certificate",
	"routes":    "id name created_at updated_at tags service protocols methods hosts paths headers snis sources destinations regex_priority strip_path path_handling preserve_host request_buffering response_buffering https_redirect_status_code expression priority",
	"plugins":   "id name created_at updated_at tags instance_name enabled protocols service route consumer",
	"consumers": "id username custom_id tags created_at updated_at",
}

var readConfigKeys = map[string]string{
	"king-demo":     "message labels",
	"basic-auth":    "hide_credentials anonymous realm",
	"rate-limiting": "second minute hour day month year policy limit_by fault_tolerant hide_client_headers sync_rate header_name path error_code error_message",
	"cors":          "origins methods headers exposed_headers credentials private_network max_age preflight_continue",
}

// Registered plugin settings are scalars or flat arrays, never arbitrary records.
func readFlat(v any) bool {
	switch value := v.(type) {
	case readObject:
		return false
	case []any:
		for _, item := range value {
			if _, ok := item.(string); !ok {
				return false
			}
		}
	}
	return true
}

func readEntity(resource string, obj readObject) readObject {
	if isGroup(resource) {
		return groupProject(resource, obj)
	}
	if secretKind(resource) {
		return secretProject(resource, obj)
	}
	if tlsKind(resource) {
		return tlsProject(resource, obj)
	}
	if trafficKind(resource) || resource == "health" {
		return trafficEntity(resource, obj)
	}
	if spec, ok := credentials[resource]; ok {
		return credentialProjection(spec, obj)
	}
	out := readFields(obj, readEntityKeys[resource])
	for _, key := range []string{"service", "route", "consumer", "client_certificate"} {
		if ref, ok := out[key].(readObject); ok {
			out[key] = readFields(ref, "id")
		}
	}
	if resource == "consumers" {
		for _, key := range []string{"username", "custom_id"} {
			if _, ok := out[key].(string); !ok && out[key] != nil {
				delete(out, key)
			}
		}
	}
	if resource == "plugins" {
		name, _ := obj["name"].(string)
		cfg, _ := obj["config"].(readObject)
		config := readFields(cfg, readConfigKeys[name])
		for k, v := range config {
			if !readFlat(v) {
				delete(config, k)
			}
		}
		out["config"] = config
	}
	if headers, ok := out["headers"].(readObject); ok {
		for key := range headers {
			if sensitiveReadKey.MatchString(key) {
				delete(headers, key)
			}
		}
	}
	return out
}

func (op readOperation) project(obj readObject, base, prefix string) readObject {
	switch {
	case op.path == "/":
		return readRoot(obj)
	case op.path == "/plugins/enabled":
		return readObject{"enabled_plugins": manageablePlugins(obj)}
	case op.path == "/status":
		database, _ := obj["database"].(readObject)
		server, _ := obj["server"].(readObject)
		reachable, ok := database["reachable"].(bool)
		total, valid := server["total_requests"].(float64)
		if !ok || !valid || total < 0 {
			return nil
		}
		return readObject{"database": readObject{"reachable": reachable}, "server": readObject{"total_requests": total}}
	case vaultProbe.MatchString(op.path):
		if obj["resolved"] != true {
			return nil
		}
		return readObject{"resolved": true}
	case op.path == "/king-demo/info":
		if obj["name"] != "king-demo" || obj["version"] != "1.0.0" {
			return nil
		}
		return readFields(obj, "name version")
	case op.validate:
		return readFields(obj, "ok")
	case op.plugin != "":
		schema := readFields(obj, "name fields entity_checks primary_key endpoint_key cache_key")
		op.scrubReadSchema(schema, false)
		return schema
	case !op.list:
		return readEntity(op.resource, obj)
	}
	rows, ok := obj["data"].([]any)
	if !ok {
		return nil
	}
	for i, row := range rows {
		entity, ok := row.(readObject)
		if !ok {
			return nil
		}
		rows[i] = readEntity(op.resource, entity)
	}
	out := readObject{"data": rows, "offset": obj["offset"], "next": nil}
	if offset := obj["offset"]; offset != nil {
		cursor, ok := offset.(string)
		if !ok || !validReadOffset(cursor) {
			return nil
		}
	}
	if obj["next"] != nil {
		raw, ok := obj["next"].(string)
		if !ok || strings.Contains(raw, "#") || strings.HasPrefix(raw, "//") {
			return nil
		}
		baseURL, _ := url.Parse(base)
		expected := baseURL.Path + op.path
		next, err := url.Parse(raw)
		if err != nil || next.User != nil || next.Opaque != "" || next.Path != expected || next.EscapedPath() != expected ||
			(next.IsAbs() && !strings.EqualFold(next.Scheme+"://"+next.Host, baseURL.Scheme+"://"+baseURL.Host)) {
			return nil
		}
		q, ok := readQuery(next.RawQuery)
		if !ok || q.Get("offset") == "" {
			return nil
		}
		out["next"] = prefix + op.path + "?" + q.Encode()
	}
	return out
}

var sensitiveReadKey = regexp.MustCompile(`(?i)secret|passw|passwd|token|key|credential|authorization|cookie|private|certificate|signature|bearer|dsn`)

// Keep field definitions for the form, but never expose secret or record defaults.
func (op readOperation) scrubReadSchema(value any, sensitive bool) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			op.scrubReadSchema(item, sensitive)
		}
	case readObject:
		sensitive = sensitive || v["encrypted"] == true || v["referenceable"] == true || v["sensitive"] == true
		for k, item := range v {
			if k == "default" {
				if sensitive || !readFlat(item) {
					delete(v, k)
				}
			}
			if k == "example" || k == "examples" {
				delete(v, k)
			}
			// CORS flags contain booleans, not credentials or private data.
			field, _ := item.(readObject)
			corsFlag := op.plugin == "cors" && (k == "credentials" || k == "private_network") && writeBool(field["default"])
			op.scrubReadSchema(item, sensitive || sensitiveReadKey.MatchString(k) && !corsFlag)
		}
	}
}

func readSafe(value any, secret, origin string) bool {
	switch v := value.(type) {
	case string:
		return !strings.Contains(v, origin) && v != secret && !(len(secret) >= 8 && strings.Contains(v, secret)) &&
			!strings.Contains(v, "-----BEGIN ") && !strings.HasPrefix(strings.ToLower(v), "bearer ")
	case readObject:
		for key, item := range v {
			if !readSafe(key, secret, origin) || !readSafe(item, secret, origin) {
				return false
			}
		}
	case []any:
		for _, item := range v {
			if !readSafe(item, secret, origin) {
				return false
			}
		}
	}
	return true
}

var readMessage = regexp.MustCompile(`(?i)^(?:not found|invalid (?:input|value|request)|schema violation|validation failed|required field missing|field required|unknown field|expected (?:a |an )?(?:number|integer|string|boolean|array|record)|value must be (?:a |an )?(?:number|integer|string|boolean|array))\.?$`)

func readErrorFields(fields readObject) readObject {
	out := readObject{}
	for key, value := range fields {
		if !readName.MatchString(key) || sensitiveReadKey.MatchString(key) {
			continue
		}
		switch v := value.(type) {
		case string:
			if readMessage.MatchString(v) {
				out[key] = v
			}
		case readObject:
			out[key] = readErrorFields(v)
		}
	}
	return out
}

func readErrorDetails(obj readObject) readObject {
	out := readObject{}
	if msg, ok := obj["message"].(string); ok && readMessage.MatchString(msg) {
		out["message"] = msg
	}
	if fields, ok := obj["fields"].(readObject); ok {
		out["fields"] = readErrorFields(fields)
	}
	switch c := obj["code"].(type) {
	case float64:
		out["code"] = c
	case string:
		if readName.MatchString(c) {
			out["code"] = c
		}
	}
	return out
}

func writeReadError(w http.ResponseWriter, status int, code string, out readObject) {
	if out == nil {
		out = readObject{}
	}
	out["requestId"] = w.Header().Get("X-Request-Id")
	out["kingCode"] = code
	if out["message"] == nil {
		out["message"] = http.StatusText(status)
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(out)
}
