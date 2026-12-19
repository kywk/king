package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Token decoding rejects duplicate keys (including escaped equivalents) at any depth.
func writeDecode(raw []byte) (writeObject, bool) {
	if !utf8.Valid(raw) {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value func(int) (any, bool)
	value = func(depth int) (any, bool) {
		if depth > 32 {
			return nil, false
		}
		t, err := d.Token()
		if err != nil {
			return nil, false
		}
		switch t {
		case json.Delim('{'):
			obj := writeObject{}
			for d.More() {
				k, err := d.Token()
				name, ok := k.(string)
				if err != nil || !ok {
					return nil, false
				}
				if _, exists := obj[name]; exists {
					return nil, false
				}
				v, ok := value(depth + 1)
				if !ok {
					return nil, false
				}
				obj[name] = v
			}
			t, err = d.Token()
			return obj, err == nil && t == json.Delim('}')
		case json.Delim('['):
			a := []any{}
			for d.More() {
				v, ok := value(depth + 1)
				if !ok {
					return nil, false
				}
				a = append(a, v)
			}
			t, err = d.Token()
			return a, err == nil && t == json.Delim(']')
		default:
			return t, true
		}
	}
	v, ok := value(0)
	obj, isObject := v.(writeObject)
	_, err := d.Token()
	return obj, ok && isObject && err == io.EOF
}

var writeIDPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:-]{0,255}$`)

func writeIdentifier(v any) bool { s, ok := v.(string); return ok && writeIDPattern.MatchString(s) }
func writeString(v any) bool {
	s, ok := v.(string)
	return ok && !strings.ContainsRune(s, 0) && !strings.Contains(strings.ToUpper(s), "[REDACTED]") && !strings.Contains(s, "***") && !strings.Contains(s, "•••")
}
func writeBool(v any) bool { _, ok := v.(bool); return ok }
func writeNumber(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	i, err := n.Int64()
	return err == nil && i >= 0
}
func writeStrings(v any) bool {
	a, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range a {
		if !writeString(x) {
			return false
		}
	}
	return true
}
func writeRelation(v any) bool {
	obj, ok := v.(writeObject)
	return ok && len(obj) == 1 && writeIdentifier(obj["id"])
}
func writeNullable(check func(any) bool) func(any) bool {
	return func(v any) bool { return v == nil || check(v) }
}
func writeEnum(values ...string) func(any) bool {
	return func(v any) bool { s, ok := v.(string); return ok && slices.Contains(values, s) }
}

type writeSchema map[string]func(any) bool

var writeFields = map[string]writeSchema{
	"iam":             iamFields,
	"workspaces":      {"name": writeIdentifier},
	"keys":            keyFields,
	"key-sets":        setFields,
	"vaults":          vaultFields,
	"certificates":    tlsCertificateFields,
	"ca_certificates": tlsCAFields,
	"snis":            tlsSNIFields,
	"upstreams":       upstreamFields, "targets": targetFields,
	"consumers": consumerFields,
	"services": {
		"name": writeNullable(writeIdentifier), "enabled": writeBool, "tags": writeNullable(writeStrings),
		"host": func(v any) bool { return writeString(v) && v != "" && !strings.ContainsAny(v.(string), "@/?# ") },
		"port": writeNumber, "protocol": writeEnum("http", "https", "grpc", "grpcs", "tcp", "tls", "udp", "tls_passthrough", "ws", "wss"),
		"path": writeNullable(writeString), "retries": writeNumber, "connect_timeout": writeNumber, "read_timeout": writeNumber, "write_timeout": writeNumber,
		"tls_verify": writeNullable(writeBool), "tls_verify_depth": writeNullable(writeNumber), "ca_certificates": writeNullable(writeStrings), "client_certificate": writeNullable(writeRelation),
	},
	"routes": {
		"name": writeIdentifier, "tags": writeNullable(writeStrings), "service": writeNullable(writeRelation),
		"protocols": writeStrings, "methods": writeNullable(writeStrings), "hosts": writeNullable(writeStrings), "paths": writeNullable(writeStrings), "snis": writeNullable(writeStrings),
		"strip_path": writeBool, "preserve_host": writeBool, "regex_priority": writeNumber, "path_handling": writeEnum("v0", "v1"),
		"request_buffering": writeBool, "response_buffering": writeBool, "https_redirect_status_code": writeNumber,
		"headers": writeNullable(func(v any) bool {
			h, ok := v.(writeObject)
			if !ok {
				return false
			}
			for k, a := range h {
				if !writeIdentifier(k) || sensitiveReadKey.MatchString(k) || !writeStrings(a) || len(a.([]any)) == 0 {
					return false
				}
			}
			return true
		}),
		"sources": writeNullable(routeEndpoints), "destinations": writeNullable(routeEndpoints),
		"expression": routeExpression, "priority": writeNumber,
	},
	"plugins": {
		"name": func(v any) bool { name, ok := v.(string); return ok && writeConfigs[name] != nil }, "enabled": writeBool, "tags": writeNullable(writeStrings), "protocols": writeStrings,
		"service": writeNullable(writeRelation), "route": writeNullable(writeRelation), "consumer": writeNullable(writeRelation),
		"instance_name": writeNullable(writeIdentifier), "ordering": func(v any) bool { return v == nil },
	},
}
var writeCORSMethod = writeEnum("GET", "HEAD", "PUT", "PATCH", "POST", "DELETE", "OPTIONS", "TRACE", "CONNECT")

var writeConfigs = map[string]writeSchema{
	"cors": {
		"origins": writeNullable(writeStrings), "headers": writeNullable(writeStrings), "exposed_headers": writeNullable(writeStrings),
		"methods": writeNullable(func(v any) bool {
			methods, ok := v.([]any)
			for _, method := range methods {
				if !writeCORSMethod(method) {
					return false
				}
			}
			return ok
		}),
		"max_age": writeNullable(writeNumber), "credentials": writeBool, "private_network": writeBool, "preflight_continue": writeBool,
	},
	"basic-auth": {"hide_credentials": writeBool, "anonymous": writeNullable(writeIdentifier), "realm": writeNullable(writeString)},
	"rate-limiting": {
		"second": writeNullable(writeNumber), "minute": writeNullable(writeNumber), "hour": writeNullable(writeNumber), "day": writeNullable(writeNumber), "month": writeNullable(writeNumber), "year": writeNullable(writeNumber),
		"policy": writeEnum("local", "cluster"), "limit_by": writeEnum("consumer", "credential", "ip", "service", "header", "path"),
		"fault_tolerant": writeBool, "hide_client_headers": writeBool, "header_name": writeNullable(writeString), "path": writeNullable(writeString),
		"error_code": writeNumber, "error_message": writeString, "sync_rate": func(v any) bool { return v == json.Number("-1") || writeNumber(v) },
	},
	"king-demo": {"message": writeString, "labels": writeStrings, "token": writeString},
}

func writePluginName(body, before writeObject) string {
	name, _ := before["name"].(string)
	if name == "" {
		name, _ = body["name"].(string)
	}
	return name
}

func (op writeOperation) validate(before writeObject) bool {
	name := writePluginName(op.body, before)
	if op.kind == "plugins" && (writeConfigs[name] == nil || !releasedSettings(name, before) || before["consumer_group"] != nil) {
		return false
	}
	if op.kind == "plugins" && op.method == "POST" && !validProvisioning(name, op.body) {
		return false
	}
	for k, v := range op.body {
		if op.kind == "plugins" && k == "config" {
			cfg, ok := v.(writeObject)
			if !ok {
				return false
			}
			for field, val := range cfg {
				check := writeConfigs[name][field]
				if check == nil || !check(val) {
					return false
				}
			}
			continue
		}
		check := writeFields[op.kind][k]
		if check == nil || !check(v) {
			return false
		}
	}
	if op.kind == "plugins" && op.body["name"] != nil && op.body["name"] != name {
		return false
	}
	if secretKind(op.kind) {
		return op.validSecret(before)
	}
	if tlsKind(op.kind) {
		return op.validTLS()
	}
	if op.kind == "targets" {
		return op.method != "POST" || op.body["target"] != nil
	}
	if op.kind == "consumers" {
		return true
	}
	if op.kind == "services" {
		return op.method != "POST" || op.body["host"] != nil
	}
	return op.method != "POST" || writeIdentifier(op.body["name"])
}

// Project only typed fields. Never copy arbitrary nested objects from Kong.
func writeProject(kind string, obj writeObject) writeObject {
	if secretKind(kind) {
		return secretProject(kind, obj)
	}
	if tlsKind(kind) {
		return tlsProject(kind, obj)
	}
	if spec, ok := credentials[kind]; ok {
		return credentialProjection(spec, obj)
	}
	out := writeObject{}
	for k, check := range writeFields[kind] {
		if v, ok := obj[k]; ok && check(v) && k != "headers" {
			out[k] = v
		}
	}
	if writeIdentifier(obj["id"]) {
		out["id"] = obj["id"]
	}
	if kind == "plugins" {
		name, _ := obj["name"].(string)
		if cfg, ok := obj["config"].(writeObject); ok {
			safe := writeObject{}
			for k, check := range writeConfigs[name] {
				if v, ok := cfg[k]; ok && !privateField(k) && check(v) {
					safe[k] = v
				}
			}
			out["config"] = safe
		}
	}
	return out
}

// Kong supplies these defaults even for local and cluster counters. Never
// forward Redis connection details or silently discard a custom connection.
func writeRedisDefault(k string, v any) bool {
	if k == "redis" {
		fields, ok := v.(writeObject)
		if !ok {
			return false
		}
		for key, value := range fields {
			if !redisFieldDefault(key, value) {
				return false
			}
		}
		return true
	}
	field, ok := strings.CutPrefix(k, "redis_")
	return ok && redisFieldDefault(field, v)
}

func redisFieldDefault(k string, v any) bool {
	switch k {
	case "host", "username", "password", "server_name":
		return v == nil
	case "port":
		return v == json.Number("6379")
	case "timeout":
		return v == json.Number("2000")
	case "database":
		return v == json.Number("0")
	case "ssl", "ssl_verify":
		return v == false
	}
	return false
}
