package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"king/backend/store"
)

func TestIAMNativeDirectory(t *testing.T) {
	const ws = "11111111-1111-1111-1111-111111111111"
	const other = "22222222-2222-2222-2222-222222222222"
	const root = "/" + ws
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Kong-Admin-Token") != "only-test" {
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `{"edition":"enterprise","version":"3.9.5","configuration":{"database":"postgres"}}`)
			return
		case root + "/admins", root + "/groups", root + "/rbac/users", root + "/rbac/roles":
		default:
			t.Errorf("unexpected target %s", r.URL)
			w.WriteHeader(404)
			return
		}
		if r.URL.RawQuery == "offset=private%2Bcursor&size=25" {
			fmt.Fprint(w, `{"data":[],"next":null}`)
			return
		}
		if r.URL.RawQuery != "size=25" {
			t.Errorf("unexpected query %s", r.URL)
		}
		fmt.Fprintf(w, `{"data":[{"id":%q,"name":"reader","username":"ops","status":4,"enabled":true,"user_token":"private","user_token_ident":"private","email":"private","comment":"private"}],"next":"%s?offset=private%%2Bcursor"}`, other, r.URL.Path)
	}))
	defer upstream.Close()
	t.Setenv("KING_SECRET_IAM", "only-test")
	target := store.TargetAccess{Environment: store.Environment{Slug: "dev", Enterprise: true}, Connection: store.Connection{AuthType: "user_token"}, BaseURL: upstream.URL, SecretRef: "KING_SECRET_IAM", Grants: "iam," + ws + "," + other, WorkspaceID: ws}
	p, _ := NewWritePolicy("dev", "dev:iam")
	get := func(path string, status int) readObject {
		t.Helper()
		r := httptest.NewRequest("GET", target.Prefix()+"/admin/iam-native/"+path, nil)
		w := httptest.NewRecorder()
		p.ReadNativeIAM(w, r, target, []byte("test-key"))
		if w.Code != status || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		var obj readObject
		json.Unmarshal(w.Body.Bytes(), &obj)
		return obj
	}
	caps := httptest.NewRecorder()
	p.CapabilitiesHTTP(caps, httptest.NewRequest("GET", target.Prefix()+"/capabilities", nil), target, false)
	if !strings.Contains(caps.Body.String(), "iam-native.read") || strings.Contains(caps.Body.String(), "iam.create") {
		t.Fatal(caps.Body)
	}
	for _, kind := range []string{"admins", "users", "groups", "roles"} {
		out := get(kind, 200)
		row := out["data"].([]any)[0].(readObject)
		if kind == "admins" && (row["name"] != "ops" || row["status"] != float64(4)) || kind != "admins" && row["name"] != "reader" || kind == "users" && row["enabled"] != true {
			t.Fatal(row)
		}
		cursor := out["cursor"].(string)
		get(kind+"?cursor="+cursor, 200)
	}
	get("admins?all_workspaces=true", 400)
	get("admins?offset=x", 400)
	cursor := get("admins", 200)["cursor"].(string)
	get("roles?cursor="+cursor, 400)
	target.WorkspaceID = other
	get("admins?cursor="+cursor, 400)
	target.WorkspaceID = ""
	get("admins", 403)
	c, _ := newConnector(target)
	if _, err := c.iamSnapshot(t.Context()); err == nil {
		t.Fatal("native upstream accepted as simulation")
	}
	target.WorkspaceID = ws
	target.Grants = ws
	get("admins", 403)
	target.Grants = "iam"
	get("admins", 403)
}

func TestIAMNativeRejectsEscapingPagination(t *testing.T) {
	for _, next := range []string{"https://elsewhere.invalid/ws/admins?offset=x", "/other/admins?offset=x", "/ws/admins?offset=x&all_workspaces=true", "/ws/admins?offset=x&offset=y", "/ws/admins?offset=y"} {
		if _, ok := nativeOffset(readObject{"next": next, "offset": "x"}, "https://gateway.invalid/ws", "/admins"); ok {
			t.Fatal(next)
		}
	}
}
