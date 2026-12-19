package gateway

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRouteAdvancedFields(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{`{"name":"r","protocols":["tcp"],"sources":[{"ip":"10.0.0.0/8","port":null}],"destinations":[{"ip":"::1","port":443}]}`, true},
		{`{"name":"r","expression":"http.path == \"/api\"","priority":7}`, true},
		{`{"name":"r","headers":{"X-Team":["a","b"]}}`, true},
		{`{"name":"r","sources":[{"ip":"bad"}]}`, false},
		{`{"name":"r","protocols":["http"],"sources":[{"ip":"::1"}]}`, false},
		{`{"name":"r","priority":8}`, false},
		{`{"name":"r","expression":"true","priority":8,"hosts":["example.org"]}`, false},
		{`{"name":"r","sources":[{"port":65536}]}`, false},
		{`{"name":"r","destinations":[{"port":80,"extra":1}]}`, false},
	} {
		body, _ := writeDecode([]byte(tc.raw))
		op := writeOperation{kind: "routes", method: "POST", body: body}
		if body["expression"] != nil && op.routeSupported(nil, "traditional_compatible") {
			t.Error("expression accepted with incompatible router")
		}
		if (op.validate(nil) && op.routeSupported(nil, "expressions")) != tc.valid {
			t.Errorf("unexpected validation for %s", tc.raw)
		}
	}
}

func TestExplicitParentTransfer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plugins/p":
			fmt.Fprint(w, `{"id":"p","name":"cors","service":{"id":"s"}}`)
		case "/plugins/g":
			fmt.Fprint(w, `{"id":"g","name":"cors"}`)
		case "/routes/r":
			fmt.Fprint(w, `{"id":"r","service":{"id":"s"}}`)
		case "/services/s", "/services/n":
			fmt.Fprintf(w, `{"id":%q}`, r.URL.Path[len("/services/"):])
		case "/schemas/plugins/cors":
			fmt.Fprint(w, `{"fields":[{}]}`)
		case "/plugins", "/services/n/plugins":
			fmt.Fprint(w, `{"data":[]}`)
		case "/routes/r/plugins":
			fmt.Fprint(w, `{"data":[{"name":"cors","route":{"id":"r"}}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := connector{base: server.URL, origin: server.URL, header: "Authorization", secret: "test-only"}
	for _, tc := range []struct {
		kind, id, raw string
		want          error
	}{
		{"plugins", "p", `{"king_from_scope":"service:s","service":null,"route":null}`, nil},
		{"plugins", "g", `{"king_from_scope":"global","service":{"id":"n"},"route":null}`, nil},
		{"plugins", "p", `{"king_from_scope":"service:s","service":null,"route":{"id":"r"}}`, writeConflict},
		{"plugins", "p", `{"king_from_scope":"global","service":null,"route":null}`, writeConflict},
		{"plugins", "p", `{"service":null}`, writeInvalid},
		{"routes", "r", `{"king_from_scope":"service:s","service":{"id":"n"}}`, nil},
	} {
		body, _ := writeDecode([]byte(tc.raw))
		op := writeOperation{kind: tc.kind, method: "PATCH", ref: tc.id, body: body}
		plan, err := op.resolve(t.Context(), c)
		if err != tc.want || err == nil && (body["king_from_scope"] != nil || len(plan.diff(op)) == 0) {
			t.Errorf("%s: %v, want %v", tc.raw, err, tc.want)
		}
	}
}
