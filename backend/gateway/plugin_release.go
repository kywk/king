package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Pin the complete 3.9.5 subschema (encoding/json with sorted object keys).
// Removing an entry withdraws its fields, capabilities and pending writes.
type pluginRelease struct {
	digest string
	fields writeSchema
}

var botLiteral = regexp.MustCompile(`^[a-zA-Z0-9 _/-]{1,128}$`)

func botRules(v any) bool {
	rules, ok := v.([]any)
	if !ok || len(rules) > 100 {
		return false
	}
	for _, rule := range rules {
		s, _ := rule.(string)
		if !botLiteral.MatchString(s) || strings.TrimSpace(s) == "" {
			return false
		}
	}
	return true
}

var pluginReleases = map[string]pluginRelease{
	"bot-detection": {"4b77f4c500a5d78a92d0cb87e4cfafcc779f2b0961a8ab5b349df7b23acd9f0c", writeSchema{"allow": botRules, "deny": botRules}},
	"correlation-id": {"58fcd5bdf39d9d36b7fb42415b43582600ae6864c5cc992f858d1445205e14d4", writeSchema{
		"header_name": writeEnum("Kong-Request-ID", "X-Correlation-ID", "X-Request-ID"), "generator": writeEnum("uuid", "uuid#counter"), "echo_downstream": writeBool}},
	"request-size-limiting": {"56045d8fcbb183a319e69a2c95538b71f28a9e43f3e5794ad6783a918bd22944", writeSchema{
		"allowed_payload_size": func(v any) bool {
			if !writeNumber(v) {
				return false
			}
			n, _ := v.(json.Number).Int64()
			return n > 0 && n <= 2147483647
		},
		"size_unit": writeEnum("bytes", "kilobytes", "megabytes"), "require_content_length": writeBool}},
}

func init() {
	for name, r := range pluginReleases {
		writeConfigs[name] = r.fields
		var keys []string
		for k := range r.fields {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		readConfigKeys[name] = strings.Join(keys, " ")
	}
}

func releasedSchema(name string, schema writeObject) bool {
	r, ok := pluginReleases[name]
	if !ok {
		return true
	}
	// Kong materializes string constraints after the first validation.
	fields, _ := schema["fields"].([]any)
	for _, raw := range fields {
		field, _ := raw.(writeObject)
		protocols, _ := field["protocols"].(writeObject)
		elements, _ := protocols["elements"].(writeObject)
		if elements["required"] == true && elements["len_min"] == json.Number("1") {
			delete(elements, "required")
			delete(elements, "len_min")
		}
	}
	b, err := json.Marshal(schema)
	return err == nil && fmt.Sprintf("%x", sha256.Sum256(b)) == r.digest
}

func releasedVersion(available any, name string) bool {
	_, strict := pluginReleases[name]
	if !strict && name != "cors" && name != "rate-limiting" && credentialKind(name) == "" {
		return readPluginLoaded(available, name)
	}
	entries, _ := available.(writeObject)
	meta, _ := entries[name].(writeObject)
	if !strict && meta == nil {
		return readPluginLoaded(available, name)
	}
	version, _ := meta["version"].(string)
	_, ok := LookupOSSPlugin(name, version)
	return ok
}

func releasedConsumer(name string) bool {
	_, ok := pluginReleases[name]
	p, known := LookupOSSPlugin(name, OSSPluginVersion)
	return ok && known && p.Scopes&PluginConsumer != 0
}

func releasedSettings(name string, before writeObject) bool {
	r, ok := pluginReleases[name]
	if !ok || before == nil {
		return true
	}
	cfg, ok := before["config"].(writeObject)
	if !ok || len(cfg) != len(r.fields) {
		return false
	}
	for k, check := range r.fields {
		if !check(cfg[k]) {
			return false
		}
	}
	return true
}

type inventoryEntry struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Loaded  bool   `json:"loaded"`
	Fields  string `json:"fields,omitempty"`
	Extra   bool   `json:"extra,omitempty"`
}

func pluginInventory(root writeObject, c connector) []inventoryEntry {
	plugins, _ := root["plugins"].(writeObject)
	available := plugins["available_on_server"]
	entries, _ := available.(writeObject)
	var rows []inventoryEntry
	known := map[string]bool{}
	add := func(name string, extra bool) {
		if known[name] || !readName.MatchString(name) || !readSafe(name, c.secret, c.origin) {
			return
		}
		known[name] = true
		meta, _ := entries[name].(writeObject)
		version, _ := meta["version"].(string)
		if !readName.MatchString(version) || !readSafe(version, c.secret, c.origin) {
			version = ""
		}
		rows = append(rows, inventoryEntry{name, version, readPluginLoaded(available, name), readConfigKeys[name], extra})
	}
	for _, p := range OSSPluginCatalog() {
		add(p.Name, false)
	}
	for name := range entries {
		add(name, true)
	}
	list, _ := available.([]any)
	for _, value := range list {
		name, _ := value.(string)
		add(name, true)
	}
	slices.SortFunc(rows, func(a, b inventoryEntry) int { return strings.Compare(a.Name, b.Name) })
	return rows
}

// Follow only validated offsets on the original collection. Never dereference next.
func (op writeOperation) pluginAbsent(ctx context.Context, c connector, path, name string) error {
	seen := map[string]bool{}
	page := path
	for {
		res, err := c.call(ctx, "GET", page, nil, "")
		if err != nil {
			return err
		}
		rows, ok := res.data["data"].([]any)
		if res.status != 200 || !ok {
			return writeUpstream
		}
		for _, raw := range rows {
			row, ok := raw.(writeObject)
			if !ok || !writeIdentifier(row["name"]) {
				return writeUpstream
			}
			if row["name"] != name {
				continue
			}
			same := true
			for _, key := range []string{"consumer", "route", "service"} {
				id := writeRef(row, key)
				if row[key] != nil && !writeIdentifier(id) {
					return writeUpstream
				}
				if id != writeRef(op.body, key) {
					same = false
				}
			}
			if same {
				return writeConflict
			}
		}
		if res.data["offset"] == nil && res.data["next"] == nil {
			return nil
		}
		offset, _ := res.data["offset"].(string)
		if !validReadOffset(offset) || seen[offset] {
			return writeUpstream
		}
		seen[offset] = true
		page = path + "?offset=" + url.QueryEscape(offset)
	}
}
