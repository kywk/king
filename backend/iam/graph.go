// Package iam defines the isolated simulation contract. IDs are immutable,
// references explicit, names never confer permissions, and no implicit grants exist.
package iam

import (
	"maps"
	"regexp"
)

type Row = map[string]any
type Graph map[string]Row

var slug = regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$")
var idPattern = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

func field(row Row, k string) string { s, _ := row[k].(string); return s }

func (g Graph) valid(row Row) bool {
	name := field(row, "name")
	source, target := field(g[field(row, "source")], "kind"), field(g[field(row, "target")], "kind")
	switch row["kind"] {
	case "team", "group", "admin", "user", "role":
		return len(row) == 3 && slug.MatchString(name)
	case "membership":
		return len(row) == 4 && (source == "user" || source == "admin") && (target == "team" || target == "group")
	case "mapping":
		return len(row) == 4 && source == "group" && target == "team"
	case "grant":
		return len(row) == 4 && (source == "team" || source == "group" || source == "user" || source == "admin") && target == "role"
	case "permission":
		return len(row) == 5 && source == "role" && (row["endpoint"] == "/services" || row["endpoint"] == "/routes") && (row["action"] == "read" || row["action"] == "create")
	}
	return false
}

// Protected includes both ends of every relationship touching King's component.
// A shared role also protects other members, even across group mappings.
func (g Graph) Protected(self string) (map[string]bool, bool) {
	if field(g[self], "kind") != "user" {
		return nil, false
	}
	links := map[string][]string{}
	seen := map[[6]string]bool{}
	for id, row := range g {
		if !idPattern.MatchString(id) || row["id"] != id || !g.valid(row) {
			return nil, false
		}
		key := [6]string{}
		for i, k := range []string{"kind", "name", "source", "target", "endpoint", "action"} {
			key[i] = field(row, k)
		}
		if seen[key] {
			return nil, false
		}
		seen[key] = true
		for _, k := range []string{"source", "target"} {
			if ref := field(row, k); ref != "" {
				links[id] = append(links[id], ref)
				links[ref] = append(links[ref], id)
			}
		}
	}
	marked := map[string]bool{self: true}
	queue := []string{self}
	for i := 0; i < len(queue); i++ {
		for _, id := range links[queue[i]] {
			if !marked[id] {
				marked[id] = true
				queue = append(queue, id)
			}
		}
	}
	return marked, true
}

// Validate the complete graph on both sides. Deleting a referenced vertex
// cannot silently cascade. A new edge cannot bridge into the protected set.
func (g Graph) Change(self, id string, add Row) (Graph, bool) {
	before, ok := g.Protected(self)
	if !ok || before[id] || (g[id] != nil) == (add != nil) {
		return nil, false
	}
	next := maps.Clone(g)
	if add == nil {
		delete(next, id)
	} else {
		next[id] = add
	}
	after, ok := next.Protected(self)
	return next, ok && !after[id] && maps.Equal(before, after)
}
