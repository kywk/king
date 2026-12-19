package gateway

import (
	"context"
	"encoding/json"

	"king/backend/store"
)

const (
	groupKind    = "consumer_groups"
	groupMembers = "consumer_group_members"
	groupPlugins = "consumer_group_plugins"
	groupPlugin  = "rate-limiting-advanced"
)

func isGroup(kind string) bool {
	return kind == groupKind || kind == groupMembers || kind == groupPlugins
}

func groupChild(segment string) string {
	switch segment {
	case "consumers":
		return groupMembers
	case "plugins":
		return groupPlugins
	}
	return ""
}

func groupRead(op readOperation, parts []string) (readOperation, bool) {
	op.resource = groupKind
	op.list = len(parts)%2 == 1
	if len(parts) > 2 {
		op.resource = groupChild(parts[2])
	}
	return op, len(parts) <= 4 && op.resource != ""
}

func (p WritePolicy) groupEnabled(t store.TargetAccess) bool {
	return t.Enterprise && t.Allows(groupKind) && p.allows(t.Slug, groupKind)
}

// Licensed contract fixture. Missing or ambiguous entitlement fails closed.
func (c connector) groupsLicensed(root writeObject) bool {
	features, _ := root["features"].(writeObject)
	return c.enterprise && c.workspace != "" && c.supports(root) && features[groupKind] == true
}

func (c connector) groupSchema(ctx context.Context, root writeObject) writeObject {
	plugins, _ := root["plugins"].(writeObject)
	if !readPluginLoaded(plugins["available_on_server"], groupPlugin) {
		return nil
	}
	schema := pluginSchema(ctx, c, groupPlugin)
	fields, _ := schema["fields"].([]any)
	for _, v := range fields {
		f, _ := v.(writeObject)
		ref, _ := f["consumer_group"].(writeObject)
		_, restricted := ref["eq"]
		if ref["type"] == "foreign" && ref["reference"] == groupKind && !restricted {
			return schema
		}
	}
	return nil
}

func (p WritePolicy) groupReadAllowed(ctx context.Context, c connector, t store.TargetAccess, kind string) bool {
	if !p.groupEnabled(t) {
		return false
	}
	root, err := c.call(ctx, "GET", "/", nil, "")
	return err == nil && root.status == 200 && c.groupsLicensed(root.data) && (kind != groupPlugins || c.groupSchema(ctx, root.data) != nil)
}

func (out *capabilityList) groupCapabilities(ctx context.Context, c connector, root writeObject) {
	if !c.groupsLicensed(root) {
		return
	}
	for _, kind := range []string{groupKind, groupMembers, groupPlugins} {
		if kind == groupPlugins && c.groupSchema(ctx, root) == nil {
			continue
		}
		for _, action := range []string{"list", "get", "create", "update", "delete"} {
			if kind == groupMembers && action == "update" {
				continue
			}
			op := operation{ID: kind + "." + action}
			if kind == groupPlugins {
				op.Plugin = groupPlugin
				op.Scopes = []string{"consumer_group"}
			}
			out.Operations = append(out.Operations, op)
		}
	}
}

// Only one local, per-consumer window is editable. Never copy provider settings.
func windowValue(value any) int {
	items, _ := value.([]any)
	if len(items) != 1 {
		return 0
	}
	switch n := items[0].(type) {
	case json.Number:
		if v, err := n.Int64(); err == nil && v > 0 && v <= 1000000 {
			return int(v)
		}
	case float64:
		if n > 0 && n <= 1000000 && n == float64(int(n)) {
			return int(n)
		}
	}
	return 0
}

func groupLimit(obj writeObject) int {
	cfg, _ := obj["config"].(writeObject)
	if obj["name"] != groupPlugin || cfg["strategy"] != "local" || cfg["identifier"] != "consumer" || windowValue(cfg["window_size"]) != 60 {
		return 0
	}
	return windowValue(cfg["limit"])
}

func groupProject(kind string, obj writeObject) writeObject {
	out := writeObject{}
	if writeIdentifier(obj["id"]) {
		out["id"] = obj["id"]
	}
	if writeIdentifier(obj["name"]) {
		out["name"] = obj["name"]
	}
	if kind == groupMembers {
		for _, key := range []string{"username", "custom_id"} {
			if consumerIdentifier(obj[key]) {
				out[key] = obj[key]
			}
		}
	}
	if kind == groupPlugins {
		if n := groupLimit(obj); n > 0 {
			out["perMinute"] = n
		}
		if writeBool(obj["enabled"]) {
			out["enabled"] = obj["enabled"]
		}
	}
	return out
}

func (op writeOperation) groupPlan(ctx context.Context, c connector, root writeObject) (writePlan, error) {
	p := writePlan{path: op.path, id: op.ref, scope: writeObject{}}
	if !c.groupsLicensed(root) {
		return p, store.ErrForbidden
	}
	if !readSafe(op.body, c.secret, c.origin) {
		return p, writeInvalid
	}
	if op.kind == groupPlugins {
		schema := c.groupSchema(ctx, root)
		if schema == nil {
			return p, store.ErrForbidden
		}
		p.scope["schema"] = schema
	}
	id := op.parentRef
	if op.kind == groupKind {
		id = op.ref
		if op.method != "DELETE" {
			name, _ := op.body["name"].(string)
			if len(op.body) != 1 || !writeIdentifier(name) || !readName.MatchString(name) {
				return p, writeInvalid
			}
			if op.method == "POST" {
				p.id = name
				_, err := c.lookup(ctx, groupKind, name, true)
				return p, err
			}
		}
	}
	group, err := c.lookup(ctx, groupKind, id, false)
	if err != nil {
		return p, err
	}
	if group.data["id"] != id {
		return p, writeConflict
	}
	p.scope["group"] = group.data
	base := groupKind + "/" + id + "/"
	for _, child := range []string{"consumers", "plugins"} {
		rows := map[string]writeObject{}
		err := c.visitTLSReferences(ctx, base+child, func(row writeObject) error {
			key := row["id"].(string)
			if rows[key] != nil {
				return writeUpstream
			}
			rows[key] = row
			return nil
		})
		if err != nil {
			return p, err
		}
		p.scope[child] = rows
	}
	members := p.scope["consumers"].(map[string]writeObject)
	plugins := p.scope["plugins"].(map[string]writeObject)
	switch op.kind {
	case groupKind:
		p.before, p.etag = group.data, group.etag
		if op.method == "DELETE" && len(members)+len(plugins) > 0 {
			return p, &writeError{409, "RESOURCE_IN_USE"}
		}
	case groupMembers:
		if op.method == "POST" {
			member, _ := op.body["consumer"].(string)
			if len(op.body) != 1 || !writeIdentifier(member) {
				return p, writeInvalid
			}
			if members[member] != nil {
				return p, writeConflict
			}
			user, err := c.lookup(ctx, "consumers", member, false)
			if err != nil {
				return p, err
			}
			if user.data["id"] != member {
				return p, writeConflict
			}
			p.scope["member"] = user.data
			p.id = member
		} else {
			p.before = members[op.ref]
			if p.before == nil {
				return p, writeConflict
			}
		}
	case groupPlugins:
		if op.method == "POST" {
			for _, row := range plugins {
				if row["name"] == groupPlugin {
					return p, writeConflict
				}
			}
		} else {
			p.before = plugins[op.ref]
			if p.before == nil || p.before["name"] != groupPlugin || groupLimit(p.before) == 0 || !pureGroupPlugin(p.before, id) {
				return p, writeConflict
			}
		}
		if op.method != "DELETE" {
			cfg, _ := op.body["config"].(writeObject)
			if len(op.body) != 2 || len(cfg) != 4 || groupLimit(op.body) == 0 {
				return p, writeInvalid
			}
		}
	}
	return p, nil
}

func pureGroupPlugin(row writeObject, id string) bool {
	return row["service"] == nil && row["route"] == nil && row["consumer"] == nil && writeRef(row, "consumer_group") == id
}

func (op writeOperation) verifyGroup(ctx context.Context, c connector, p writePlan, res writeResponse) bool {
	path := p.path
	id := p.id
	if op.method == "POST" {
		if op.kind != groupMembers {
			id, _ = res.data["id"].(string)
		}
		if !writeIdentifier(id) {
			return false
		}
		path += "/" + id
	}
	row, err := c.call(ctx, "GET", path, nil, "")
	if err != nil {
		return false
	}
	if op.method == "DELETE" {
		return res.status == 204 && row.status == 404
	}
	if res.status != 200 && res.status != 201 || row.status != 200 || row.data["id"] != id || res.data["id"] != id {
		return false
	}
	switch op.kind {
	case groupKind:
		return row.data["name"] == op.body["name"]
	case groupPlugins:
		return pureGroupPlugin(row.data, op.parentRef) && groupLimit(row.data) == groupLimit(op.body)
	}
	return true
}

func (p writePlan) groupDiff(op writeOperation) []writeObject {
	change := writeObject{"op": "replace", "path": "/" + op.kind}
	if op.method == "POST" {
		change["op"] = "add"
	} else {
		change["before"] = groupProject(op.kind, p.before)
	}
	if op.method == "DELETE" {
		change["op"] = "remove"
	} else {
		change["after"] = groupProject(op.kind, op.body)
	}
	if op.kind == groupMembers && op.method == "POST" {
		change["after"] = writeObject{"id": p.id}
	}
	changes := []writeObject{change}
	if op.parent == groupKind {
		for _, key := range []string{"consumers", "plugins"} {
			count := len(p.scope[key].(map[string]writeObject))
			after := count
			if groupChild(key) == op.kind {
				switch op.method {
				case "POST":
					after++
				case "DELETE":
					after--
				}
			}
			changes = append(changes, writeObject{"op": "replace", "path": "/group/" + key + "/count", "before": count, "after": after})
		}
	}
	return changes
}
