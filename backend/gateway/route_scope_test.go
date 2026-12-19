package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"king/backend/store"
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

func TestPluginCreateRequiresNameAndTransferUsesExistingName(t *testing.T) {
	const service = "b3b25cde-7fca-4ed5-822c-b78de7de8401"
	const plugin = `{"id":"p","name":"cors","service":null,"route":{"id":"r"}}`
	const move = `{"king_from_scope":"route:r","service":{"id":"` + service + `"},"route":null}`
	var occupied atomic.Bool
	var writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes.Add(1)
			var body writeObject
			if r.Method != "PATCH" || r.URL.Path != "/plugins/p" || json.NewDecoder(r.Body).Decode(&body) != nil ||
				!reflect.DeepEqual(body, writeObject{"service": writeObject{"id": service}, "route": nil}) {
				t.Errorf("unexpected write %s %s %v", r.Method, r.URL.Path, body)
			}
			fmt.Fprintf(w, `{"id":"p","name":"cors","service":{"id":%q},"route":null}`, service)
			return
		}
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `{"version":"3.9.5","plugins":{"available_on_server":{"cors":true}},"configuration":{"database":"postgres"}}`)
		case "/plugins/p":
			fmt.Fprint(w, plugin)
		case "/routes/r":
			fmt.Fprint(w, `{"id":"r"}`)
		case "/services/" + service:
			fmt.Fprintf(w, `{"id":%q,"name":null}`, service)
		case "/services/" + service + "/plugins":
			if occupied.Load() {
				fmt.Fprintf(w, `{"data":[{"name":"cors","service":{"id":%q}}]}`, service)
			} else {
				fmt.Fprint(w, `{"data":[]}`)
			}
		case "/schemas/plugins/cors":
			fmt.Fprint(w, `{"fields":[{}]}`)
		default:
			t.Errorf("unexpected lookup %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("KING_SECRET_TEST_WRITE", "test-only")
	db := &writeTestDB{target: store.TargetAccess{Environment: store.Environment{Slug: "prod", IsProduction: true}, BaseURL: server.URL, SecretRef: "KING_SECRET_TEST_WRITE"}}
	send := func(method, path, body, preview string, status int) writeObject {
		t.Helper()
		r := httptest.NewRequest(method, "/api/environments/prod"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-King-Preview", preview)
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "test")
		policy := WritePolicy{environments: []string{"prod"}}
		policy.Write(w, r, []byte("session"), db.target, db, []byte("key"))
		if w.Code != status {
			t.Fatalf("got %d %s, want %d", w.Code, w.Body, status)
		}
		data, _ := writeDecode(w.Body.Bytes())
		return data
	}
	for _, path := range []string{"/plugins", "/services/" + service + "/plugins", "/routes/r/plugins"} {
		for _, body := range []string{`{"enabled":true}`, `{"name":null}`} {
			send("POST", "/previews", `{"method":"POST","path":"`+path+`","body":`+body+"}", "", 400)
		}
	}
	if db.saved != nil {
		t.Fatal("invalid create saved a preview")
	}
	result := send("POST", "/previews", `{"method":"PATCH","path":"/plugins/p","body":`+move+"}", "", 200)
	want, _ := writeDecode([]byte(`{"diff":[{"path":"/route","op":"replace","before":{"id":"r"},"after":null},{"path":"/service","op":"replace","before":null,"after":{"id":"` + service + `"}}]}`))
	if !reflect.DeepEqual(result["diff"], want["diff"]) {
		t.Fatalf("unexpected scope diff %v", result["diff"])
	}
	id := result["previewId"].(string)
	occupied.Store(true)
	send("PATCH", "/admin/plugins/p", move, id, 409)
	if writes.Load() != 0 {
		t.Fatal("wrote before conflict cleared")
	}
	occupied.Store(false)
	send("PATCH", "/admin/plugins/p", move, id, 200)
	if writes.Load() != 1 || db.outcome != "succeeded" {
		t.Fatal("expected one audited transfer")
	}
}
