package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"king/backend/store"
)

type writePlan struct {
	id, path, etag string
	before, scope  writeObject
}

func (c connector) lookup(ctx context.Context, kind, ref string, absent bool) (writeResponse, error) {
	res, err := c.call(ctx, "GET", "/"+kind+"/"+ref, nil, "")
	if err != nil {
		return res, err
	}
	if res.status == 404 {
		if absent {
			return writeResponse{}, nil
		}
		return res, &writeError{404, "NOT_FOUND"}
	}
	if res.status != 200 || !writeIdentifier(res.data["id"]) || (res.data["id"] != ref && res.data["name"] != ref && !(kind == "plugins" && res.data["instance_name"] == ref)) {
		return res, writeUpstream
	}
	if absent {
		return res, writeConflict
	}
	return res, nil
}

func writeRef(obj writeObject, k string) string {
	rel, _ := obj[k].(writeObject)
	id, _ := rel["id"].(string)
	return id
}

// Only accept an absence proof from a complete collection at the requested scope.
func (op writeOperation) pluginAbsent(ctx context.Context, c connector, path string, name string) error {
	res, err := c.call(ctx, "GET", path, nil, "")
	if err != nil {
		return err
	}
	rows, ok := res.data["data"].([]any)
	if res.status != 200 || !ok || res.data["next"] != nil || res.data["offset"] != nil {
		return writeUpstream
	}
	for _, row := range rows {
		p, ok := row.(writeObject)
		if !ok || !writeIdentifier(p["name"]) {
			return writeUpstream
		}
		if p["name"] == name && writeRef(p, "consumer") == writeRef(op.body, "consumer") && writeRef(p, "route") == writeRef(op.body, "route") && writeRef(p, "service") == writeRef(op.body, "service") {
			return writeConflict
		}
	}
	return nil
}

func (op writeOperation) resolve(ctx context.Context, c connector) (writePlan, error) {
	if op.kind == "workspaces" {
		return op.workspacePlan(ctx, c)
	}
	if trafficKind(op.kind) {
		return op.trafficPlan(ctx, c)
	}
	plan := writePlan{path: "/" + op.kind, scope: writeObject{}}
	if op.ref != "" {
		res, err := c.lookup(ctx, op.kind, op.ref, false)
		if err != nil {
			if e, ok := err.(*writeError); ok && e.status == 404 && !op.preview && op.requirePreview {
				return plan, writeConflict
			}
			return plan, err
		}
		plan.before, plan.etag = res.data, res.etag
		plan.id = res.data["id"].(string)
		plan.path += "/" + plan.id
	}
	if op.kind == "plugins" && (plan.before["consumer_group"] != nil || op.body["consumer_group"] != nil) {
		return plan, writeInvalid
	}
	from, moving := op.body["king_from_scope"]
	delete(op.body, "king_from_scope")
	if op.kind == "consumers" {
		if err := op.checkConsumer(ctx, c, plan); err != nil {
			return plan, err
		}
	}
	if !op.validConsumerScope(plan.before, moving) || !op.validate(plan.before) || op.kind == "plugins" && plan.before["service"] != nil && plan.before["route"] != nil {
		return plan, writeInvalid
	}
	if op.kind == "services" {
		if err := op.resolveClientTLS(ctx, c, &plan); err != nil {
			return plan, err
		}
	}
	if secretKind(op.kind) {
		if err := op.resolveSecret(ctx, c, &plan); err != nil {
			return plan, err
		}
	}
	if tlsKind(op.kind) {
		if err := op.resolveTLS(ctx, c, &plan); err != nil {
			return plan, err
		}
	}
	for _, k := range []string{"service", "route", "consumer"} {
		kind := k + "s"
		current := writeRef(plan.before, k)
		if plan.before[k] != nil && !writeIdentifier(current) {
			return plan, writeUpstream
		}
		ref := current
		if op.method == "POST" {
			ref = writeRef(op.body, k)
		}
		if op.parent == kind {
			ref = op.parentRef
		}
		if ref == "" && !moving && op.ref != "" && op.body[k] != nil {
			return plan, writeInvalid
		}
		if ref == "" {
			continue
		}
		parent, err := c.lookup(ctx, kind, ref, false)
		if err != nil {
			return plan, err
		}
		id := parent.data["id"].(string)
		plan.scope[k] = parent.data
		if op.ref != "" && current != id {
			return plan, writeConflict
		}
		if _, provided := op.body[k]; provided && !moving && writeRef(op.body, k) != id {
			return plan, writeInvalid
		}
		if op.method == "POST" {
			op.body[k] = writeObject{"id": id}
			if op.parent == kind {
				plan.path = "/" + kind + "/" + id + "/" + op.kind
			}
		}
	}
	if op.kind == "plugins" && writeRef(op.body, "route") != "" && writeRef(op.body, "service") != "" {
		return plan, writeInvalid
	}
	if moving {
		if err := op.transfer(ctx, c, &plan, from); err != nil {
			return plan, err
		}
	}
	if op.method == "POST" {
		if op.generatedID != "" {
			plan.id = op.generatedID
			op.body["id"] = plan.id
		} else {
			plan.id, _ = op.body["name"].(string)
			if plan.id == "" {
				return plan, writeInvalid
			}
		}
		if op.kind == "plugins" {
			if err := op.pluginAbsent(ctx, c, plan.path, plan.id); err != nil {
				return plan, err
			}
			for _, k := range []string{"service", "route", "consumer"} {
				if id := writeRef(op.body, k); id != "" {
					plan.id += ":" + k + ":" + id
				}
			}
			if len(plan.id) > 256 {
				return plan, writeInvalid
			}
		} else if _, err := c.lookup(ctx, op.kind, plan.id, true); err != nil {
			return plan, err
		}
	}
	if op.kind == "plugins" && op.method == "PATCH" && op.body["config"] != nil {
		cfg := op.body["config"].(writeObject)
		old, ok := plan.before["config"].(writeObject)
		if !ok {
			return plan, writeInvalid
		}
		// Kong can replace config as a unit. Only restore validated, known values.
		name := writePluginName(op.body, plan.before)
		for k, v := range old {
			_, provided := cfg[k]
			if v == nil || (provided && name != "rate-limiting") {
				continue
			}
			check := writeConfigs[name][k]
			if name == "rate-limiting" && writeRedisDefault(k, v) {
				continue
			}
			if check == nil || !check(v) {
				return plan, writeInvalid
			}
			if !provided {
				cfg[k] = v
			}
		}
	}
	if op.kind == "plugins" {
		schema := pluginSchema(ctx, c, writePluginName(op.body, plan.before))
		if schema == nil {
			return plan, &writeError{403, "SCHEMA_UNAVAILABLE"}
		}
		if plan.scope["consumer"] != nil && !consumerPlugin(writePluginName(op.body, plan.before), schema) {
			return plan, &writeError{403, "UNSUPPORTED_PLUGIN"}
		}
		plan.scope["schema"] = schema
	}
	return plan, nil
}

// Derive a stable UUID from the random preview nonce without exposing the nonce.
// Both phases check absence by this ID and Kong enforces it on POST.
func newCreateID(kind, nonce string) string {
	b := sha256.Sum256([]byte("king." + strings.TrimSuffix(kind, "s") + ".v1." + nonce))
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func writePreviewID() string {
	var b [32]byte
	rand.Read(b[:])
	return "p_" + base64.RawURLEncoding.EncodeToString(b[:])
}

func (p writePlan) proof(key []byte, id string, auth store.Write, op writeOperation, secret string) *store.Proof {
	mac := func(domain string, values ...any) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte("king.preview.v1." + domain))
		_ = json.NewEncoder(h).Encode(values)
		return h.Sum(nil)
	}
	return &store.Proof{
		KeyVersion: base64.RawURLEncoding.EncodeToString(mac("key")[:12]),
		IDHash:     mac("id", id),
		RequestMAC: mac("request", auth, secret, op.method, op.path, p.path, p.id, op.submitted, op.body),
		BeforeMAC:  mac("before", p.before, p.scope, p.etag),
	}
}

func (p writePlan) diff(op writeOperation) []writeObject {
	if isGroup(op.kind) {
		return p.groupDiff(op)
	}
	if op.healthAction != "" {
		return []writeObject{{"op": "replace", "path": "/health", "before": p.scope["health"], "after": strings.ToUpper(op.healthAction)}}
	}
	changes := []writeObject{}
	var walk func(string, writeObject, writeObject)
	walk = func(prefix string, before, after writeObject) {
		fields := after
		if op.method == "DELETE" {
			fields = before
		}
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			path := prefix + "/" + k
			a, exists := before[k]
			b, present := after[k]
			if exists == present && reflect.DeepEqual(a, b) {
				continue
			}
			if path == "/config" && op.kind != "vaults" {
				old, _ := a.(writeObject)
				next, _ := b.(writeObject)
				walk(path, old, next)
				continue
			}
			if prefix == "" && k != "id" && writeFields[op.kind][k] == nil {
				continue
			}
			if prefix == "/config" && writeConfigs[writePluginName(op.body, p.before)][k] == nil {
				continue
			}
			change := writeObject{"path": path, "op": "replace"}
			if !exists {
				change["op"] = "add"
			} else {
				change["before"] = p.visible(op, prefix, k, a)
			}
			if !present {
				change["op"] = "remove"
			} else {
				change["after"] = p.visible(op, prefix, k, b)
			}
			changes = append(changes, change)
		}
	}
	walk("", p.before, op.body)
	return changes
}

func (p writePlan) visible(op writeOperation, prefix, k string, v any) any {
	if tlsKind(op.kind) && k == "cert" {
		return tlsMetadata(v)
	}
	if k == "key" || k == "jwk" || k == "pem" || op.kind == "vaults" && k == "config" {
		return "[REDACTED]"
	}
	check := writeFields[op.kind][k]
	if k == "id" {
		check = writeIdentifier
	}
	if prefix == "/config" {
		check = writeConfigs[writePluginName(op.body, p.before)][k]
	}
	if k == "token" || (k == "headers" && prefix != "/config") || check == nil || !check(v) {
		return "[REDACTED]"
	}
	return v
}
