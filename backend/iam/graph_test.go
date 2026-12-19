package iam

import "testing"

func TestIAMRejectsIndirectAndUnresolvedChanges(t *testing.T) {
	id := func(i string) string { return "10000000-0000-4000-8000-00000000000" + i }
	g := Graph{}
	for i, k := range map[string]string{"1": "user", "2": "group", "3": "team", "4": "role", "5": "admin"} {
		g[id(i)] = Row{"id": id(i), "kind": k, "name": k}
	}
	for i, e := range map[string][3]string{"6": {"membership", "1", "2"}, "7": {"mapping", "2", "3"}, "8": {"grant", "3", "4"}, "9": {"grant", "5", "4"}} {
		g[id(i)] = Row{"id": id(i), "kind": e[0], "source": id(e[1]), "target": id(e[2])}
	}
	if _, ok := g.Protected(id("1")); !ok {
		t.Fatal("invalid fixture")
	}
	for key := range g {
		if _, ok := g.Change(id("1"), key, nil); ok {
			t.Fatal(key)
		}
	}
	if _, ok := g.Change(id("1"), id("a"), Row{"id": id("a"), "kind": "permission", "source": id("4"), "action": "read", "endpoint": "/services"}); ok {
		t.Fatal("shared role")
	}
	delete(g, id("2"))
	if _, ok := g.Change(id("1"), id("a"), Row{"id": id("a"), "kind": "user", "name": "other"}); ok {
		t.Fatal("dangling group")
	}
}
