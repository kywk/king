package gateway

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
)

func routeEndpoints(v any) bool {
	rows, ok := v.([]any)
	if !ok || len(rows) == 0 {
		return false
	}
	for _, row := range rows {
		endpoint, ok := row.(writeObject)
		if !ok || endpoint["ip"] == nil && endpoint["port"] == nil {
			return false
		}
		for k, value := range endpoint {
			switch k {
			case "ip":
				if value == nil {
					continue
				}
				ip, _ := value.(string)
				addr, err := netip.ParseAddr(ip)
				if err != nil || addr.Zone() != "" {
					if _, err := netip.ParsePrefix(ip); err != nil {
						return false
					}
				}
			case "port":
				if value == nil {
					continue
				}
				if !writeNumber(value) {
					return false
				}
				port, _ := value.(json.Number).Int64()
				if port < 1 || port > 65535 {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

func (op writeOperation) routeSupported(before writeObject, flavor string) bool {
	if op.method == "DELETE" {
		return true
	}
	field := func(key string) any {
		if v, ok := op.body[key]; ok {
			return v
		}
		return before[key]
	}
	if _, changed := op.body["headers"]; changed {
		old, _ := before["headers"].(writeObject)
		for key := range old {
			if sensitiveReadKey.MatchString(key) {
				return false
			}
		}
	}
	if field("expression") != nil || op.body["priority"] != nil {
		if flavor != "expressions" || field("expression") == nil || field("priority") == nil {
			return false
		}
		for _, key := range []string{"paths", "methods", "hosts", "headers", "sources", "destinations", "snis"} {
			if field(key) != nil {
				return false
			}
		}
		return op.body["regex_priority"] == nil && op.body["path_handling"] == nil
	}
	if field("sources") != nil || field("destinations") != nil {
		if !writeEnum("traditional", "traditional_compatible", "expressions")(flavor) {
			return false
		}
		protocols, _ := field("protocols").([]any)
		if len(protocols) == 0 || field("headers") != nil {
			return false
		}
		for _, protocol := range protocols {
			if !writeEnum("tcp", "tls", "udp")(protocol) {
				return false
			}
		}
	}
	return true
}

func routeExpression(v any) bool { return writeString(v) && strings.TrimSpace(v.(string)) != "" }

// A transfer is a standalone PATCH. The submitted snapshot retains the
// precondition for preview binding, but Kong receives only relation fields.
func (op writeOperation) transfer(ctx context.Context, c connector, plan *writePlan, from any) error {
	if op.method != "PATCH" || op.kind != "routes" && op.kind != "plugins" {
		return writeInvalid
	}
	_, service := op.body["service"]
	_, route := op.body["route"]
	if !service || (op.kind == "routes" && len(op.body) != 1) ||
		(op.kind == "plugins" && (!route || len(op.body) != 2)) {
		return writeInvalid
	}
	scope := func(obj writeObject) string {
		for _, k := range []string{"service", "route"} {
			if id := writeRef(obj, k); id != "" {
				return k + ":" + id
			}
		}
		return "global"
	}
	if from != scope(plan.before) {
		return writeConflict
	}
	if from == scope(op.body) || op.kind == "routes" && op.body["service"] == nil {
		return writeInvalid
	}
	path := "/plugins"
	for _, k := range []string{"service", "route"} {
		if id := writeRef(op.body, k); id != "" {
			parent, err := c.lookup(ctx, k+"s", id, false)
			if err != nil {
				return err
			}
			if parent.data["id"] != id {
				return writeConflict
			}
			plan.scope["new_"+k] = parent.data
			path = "/" + k + "s/" + id + "/plugins"
		}
	}
	if op.kind == "plugins" {
		return op.pluginAbsent(ctx, c, path, writePluginName(op.body, plan.before))
	}
	return nil
}
