package gateway

import (
	"os"
	"slices"
	"strings"

	"king/backend/store"
)

// DemoEnabled only limits the fixture. It never grants plugin writes.
func DemoEnabled(env store.Environment) bool {
	return !env.Enterprise && env.Slug != "" && slices.Contains(strings.Split(os.Getenv("KING_DEMO_ENVIRONMENTS"), ","), env.Slug)
}

// Remove the demo from the request-local Gateway inventory before projection.
func removeDemo(root readObject) {
	plugins, _ := root["plugins"].(readObject)
	for _, key := range []string{"available_on_server", "enabled_in_cluster"} {
		switch entries := plugins[key].(type) {
		case readObject:
			delete(entries, "king-demo")
		case []any:
			plugins[key] = slices.DeleteFunc(entries, func(entry any) bool { return entry == "king-demo" })
		}
	}
}

func (op readOperation) excludeDemo(obj readObject) bool {
	switch {
	case op.path == "/" || op.path == "/plugins/enabled":
		removeDemo(obj)
	case op.resource == "plugins" && op.list:
		if rows, ok := obj["data"].([]any); ok {
			obj["data"] = slices.DeleteFunc(rows, func(row any) bool {
				plugin, _ := row.(readObject)
				return plugin["name"] == "king-demo"
			})
		}
	case op.resource == "plugins":
		return obj["name"] != "king-demo"
	}
	return true
}
