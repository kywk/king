package gateway

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"
)

func trafficKind(kind string) bool { return kind == "targets" || kind == "upstreams" }

func trafficRead(op readOperation, parts []string) (readOperation, bool) {
	op.resource = "upstreams"
	op.list = len(parts)%2 == 1
	switch len(parts) {
	case 1, 2:
		return op, true
	case 3, 4:
		op.resource = parts[2]
		return op, op.resource == "targets" || op.resource == "health" && op.list
	}
	return op, false
}

var hashMode = writeEnum("none", "consumer", "ip", "header", "cookie", "path", "query_arg", "uri_capture")
var upstreamFields = writeSchema{
	"name": writeIdentifier, "algorithm": writeEnum("round-robin", "consistent-hashing", "least-connections", "latency"),
	"slots": writeNumber, "tags": writeNullable(writeStrings), "host_header": writeNullable(writeString),
	"hash_on": hashMode, "hash_fallback": hashMode, "hash_on_header": writeNullable(writeString), "hash_fallback_header": writeNullable(writeString),
	"hash_on_cookie": writeNullable(writeString), "hash_on_cookie_path": writeString,
	"hash_on_query_arg": writeNullable(writeString), "hash_fallback_query_arg": writeNullable(writeString),
	"hash_on_uri_capture": writeNullable(writeString), "hash_fallback_uri_capture": writeNullable(writeString),
	"healthchecks": validChecks, "client_certificate": writeNullable(writeRelation),
}
var targetFields = writeSchema{
	"target": validAddress, "weight": func(v any) bool {
		if !writeNumber(v) {
			return false
		}
		n, _ := v.(json.Number).Int64()
		return n <= 65535
	}, "tags": writeNullable(writeStrings), "upstream": writeRelation,
}

func validAddress(v any) bool {
	s, ok := v.(string)
	if !ok || len(s) > 256 {
		return false
	}
	if !strings.Contains(s, ":") {
		return writeIdentifier(s) && len(s) <= 251
	}
	host, port, e := net.SplitHostPort(s)
	n, err := strconv.ParseUint(port, 10, 16)
	return e == nil && err == nil && n > 0 && (writeIdentifier(host) && !strings.Contains(host, ":") || net.ParseIP(host) != nil)
}

func checkFields(v any, schema writeSchema) bool {
	obj, ok := v.(writeObject)
	if !ok {
		return false
	}
	for k, val := range obj {
		if schema[k] == nil || !schema[k](val) {
			return false
		}
	}
	return true
}

func validChecks(v any) bool {
	statuses := func(v any) bool {
		a, ok := v.([]any)
		for _, n := range a {
			if !writeNumber(n) {
				return false
			}
		}
		return ok
	}
	group := func(active bool) func(any) bool {
		return func(v any) bool {
			healthy := writeSchema{"successes": writeNumber, "http_statuses": statuses}
			unhealthy := writeSchema{"timeouts": writeNumber, "tcp_failures": writeNumber, "http_failures": writeNumber, "http_statuses": statuses}
			fields := writeSchema{"type": writeEnum("tcp", "http", "https", "grpc", "grpcs"),
				"healthy":   func(v any) bool { return checkFields(v, healthy) },
				"unhealthy": func(v any) bool { return checkFields(v, unhealthy) }}
			if active {
				healthy["interval"] = writeNumber
				unhealthy["interval"] = writeNumber
				fields["timeout"] = writeNumber
				fields["concurrency"] = writeNumber
				fields["http_path"] = func(v any) bool { return writeString(v) && !strings.ContainsAny(v.(string), "?#") }
				fields["https_sni"] = writeNullable(writeString)
				fields["https_verify_certificate"] = writeBool
				fields["headers"] = func(v any) bool {
					switch h := v.(type) {
					case nil:
						return true
					case []any:
						return len(h) == 0
					case writeObject:
						return len(h) == 0
					}
					return false
				}
			}
			return checkFields(v, fields)
		}
	}
	return checkFields(v, writeSchema{"threshold": writeNumber, "active": group(true), "passive": group(false)})
}

func validTrafficValidation(kind string, raw []byte) bool {
	obj, ok := writeDecode(raw)
	return ok && checkFields(obj, writeFields[kind])
}

// Use the same typed allowlist for reads and write results. Never return probe headers.
func trafficEntity(kind string, obj readObject) readObject {
	if kind == "health" {
		kind = "targets"
	}
	raw, _ := json.Marshal(obj)
	entity, _ := writeDecode(raw)
	restricted := kind == "upstreams" && !editableUpstream(entity)
	if checks, ok := entity["healthchecks"].(writeObject); ok {
		active, _ := checks["active"].(writeObject)
		delete(active, "headers")
	}
	out := writeProject(kind, entity)
	if restricted {
		out["king_read_only"] = true
	}
	for _, k := range []string{"created_at", "updated_at"} {
		if n, ok := entity[k].(json.Number); ok {
			out[k] = n
		}
	}
	if kind == "targets" && writeEnum("HEALTHY", "UNHEALTHY", "HEALTHCHECKS_OFF", "DNS_ERROR")(obj["health"]) {
		out["health"] = obj["health"]
	}
	return out
}

func editableUpstream(obj writeObject) bool {
	return writeNullable(writeRelation)(obj["client_certificate"]) && validChecks(obj["healthchecks"])
}

func (out *capabilityList) trafficCapabilities(ctx context.Context, c connector, kind string) bool {
	if trafficSchema(ctx, c, kind) == nil {
		out.Limitations = append(out.Limitations, "SCHEMA_UNAVAILABLE")
		return false
	}
	if kind == "targets" {
		out.Operations = append(out.Operations, operation{ID: "targets.healthy"}, operation{ID: "targets.unhealthy"})
	}
	return true
}

func trafficSchema(ctx context.Context, c connector, kind string) writeObject {
	res, err := c.call(ctx, "GET", "/schemas/"+kind, nil, "")
	fields, _ := res.data["fields"].([]any)
	if err != nil || res.status != 200 || len(fields) == 0 {
		return nil
	}
	return res.data
}

func (op writeOperation) trafficPlan(ctx context.Context, c connector) (writePlan, error) {
	plan := writePlan{path: "/" + op.kind, scope: writeObject{}}
	if !op.validate(nil) {
		return plan, writeInvalid
	}
	schema := trafficSchema(ctx, c, op.kind)
	if schema == nil {
		return plan, &writeError{403, "SCHEMA_UNAVAILABLE"}
	}
	plan.scope["schema"] = schema
	if op.kind == "upstreams" {
		if err := op.resolveClientTLS(ctx, c, &plan); err != nil {
			return plan, err
		}
	}
	key := "name"
	if op.kind == "targets" {
		key = "target"
		parent, err := c.lookup(ctx, "upstreams", op.parentRef, false)
		if err != nil {
			return plan, err
		}
		id := parent.data["id"].(string)
		if op.body["upstream"] != nil && writeRef(op.body, "upstream") != id {
			return plan, writeInvalid
		}
		plan.scope["upstream"] = parent.data
		plan.path = "/upstreams/" + id + "/targets"
	}
	if op.method == "POST" {
		ref := op.body[key].(string)
		if key == "target" && !strings.Contains(ref, ":") {
			ref += ":8000"
			op.body[key] = ref
		}
		// Audit resource IDs exclude IPv6 brackets.
		plan.id = strings.NewReplacer("[", "", "]", "").Replace(ref)
		existing, err := c.call(ctx, "GET", plan.path+"/"+ref, nil, "")
		if err != nil {
			return plan, err
		}
		switch existing.status {
		case 404:
			return plan, nil
		case 200:
			return plan, writeConflict
		default:
			return plan, writeUpstream
		}
	}
	res, err := c.lookup(ctx, plan.path[1:], op.ref, false)
	if err != nil {
		return plan, err
	}
	plan.id = res.data["id"].(string)
	plan.before, plan.etag = res.data, res.etag
	if op.kind == "targets" {
		parent := plan.scope["upstream"].(writeObject)
		if writeRef(plan.before, "upstream") != parent["id"] {
			return plan, writeConflict
		}
		if op.healthAction != "" {
			state, err := targetHealth(ctx, c, parent, plan.id)
			if err != nil {
				return plan, err
			}
			plan.scope["health"] = state
		}
	} else if op.method == "PATCH" && !editableUpstream(plan.before) {
		return plan, writeConflict
	}
	plan.path += "/" + plan.id
	if op.healthAction != "" {
		plan.path += "/" + op.healthAction
	}
	return plan, nil
}

func targetHealth(ctx context.Context, c connector, parent writeObject, id string) (string, error) {
	checks, _ := parent["healthchecks"].(writeObject)
	enabled := false
	for _, path := range []string{"active.healthy.interval", "active.unhealthy.interval", "passive.unhealthy.tcp_failures", "passive.unhealthy.http_failures", "passive.unhealthy.timeouts"} {
		var v any = checks
		for _, key := range strings.Split(path, ".") {
			o, _ := v.(writeObject)
			v = o[key]
		}
		if n, ok := v.(json.Number); ok {
			if i, _ := n.Float64(); i > 0 {
				enabled = true
			}
		}
	}
	if !enabled {
		return "", &writeError{403, "HEALTH_UNAVAILABLE"}
	}
	res, err := c.call(ctx, "GET", "/upstreams/"+parent["id"].(string)+"/health?size=1000", nil, "")
	if err != nil {
		return "", err
	}
	rows, _ := res.data["data"].([]any)
	for _, row := range rows {
		obj, _ := row.(writeObject)
		if res.status == 200 && obj["id"] == id && writeRef(obj, "upstream") == parent["id"] && writeEnum("HEALTHY", "UNHEALTHY")(obj["health"]) {
			return obj["health"].(string), nil
		}
	}
	return "", writeConflict
}
