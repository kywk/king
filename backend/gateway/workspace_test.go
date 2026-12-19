package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"king/backend/store"
)

func TestWorkspaceIsolationAndGlobalAdministration(t *testing.T) {
	const a = "11111111-1111-1111-1111-111111111111"
	const b = "22222222-2222-2222-2222-222222222222"
	const first = `{"id":"` + a + `","name":"default"}`
	const second = `{"id":"` + b + `","name":"team","extra":"hidden"}`
	const service = `{"id":"same","name":"same","enabled":true}`
	var deleted atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /":
			fmt.Fprint(w, `{"edition":"enterprise","version":"3.9.5","configuration":{"database":"postgres"}}`)
		case "GET /workspaces/new":
			w.WriteHeader(404)
			fmt.Fprint(w, `{}`)
		case "POST /workspaces", "GET /workspaces/33333333-3333-3333-3333-333333333333":
			fmt.Fprint(w, `{"name":"new","id":"33333333-3333-3333-3333-333333333333"}`)
		case "GET /ca_certificates/ca":
			fmt.Fprint(w, `{"id":"ca"}`)
		case "GET /" + b + "/services":
			fmt.Fprint(w, `{"data":[{"id":"private","ca_certificates":["ca"]}]}`)
		case "GET /workspaces":
			fmt.Fprint(w, `{"data":[`+first+","+second+"]}")
		case "GET /workspaces/" + a:
			fmt.Fprint(w, first)
		case "GET /workspaces/" + b:
			if deleted.Load() {
				w.WriteHeader(404)
				return
			}
			fmt.Fprint(w, second)
		case "GET /" + a + "/services/same", "GET /" + b + "/services/same", "PATCH /" + a + "/services/same":
			fmt.Fprint(w, service)
		case "GET /" + a + "/services":
			if r.URL.Query().Get("size") == "100" {
				fmt.Fprint(w, `{"data":[]}`)
				return
			}
			fmt.Fprint(w, `{"data":[`+service+`],"next":"/`+a+`/services?offset=aa"}`)
		case "DELETE /workspaces/" + b:
			deleted.Store(true)
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected upstream %s %s", r.Method, r.URL)
			w.WriteHeader(500)
		}
	}))
	defer upstream.Close()
	t.Setenv("KING_SECRET_WS", "test-only")
	db := &writeTestDB{target: store.TargetAccess{Environment: store.Environment{Slug: "prod", Enterprise: true, IsProduction: true}, BaseURL: upstream.URL, SecretRef: "KING_SECRET_WS", Grants: b}}
	policy, _ := NewWritePolicy("prod", "prod:services,prod:workspaces,prod:ca_certificates")
	send := func(id, method, path, body, preview string, status int) string {
		t.Helper()
		target := db.target
		target.WorkspaceID = id
		r := httptest.NewRequest(method, target.Prefix()+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if preview != "" {
			r.Header.Set("X-King-Preview", preview)
		}
		if method == "DELETE" {
			r.Header.Set("X-King-Delete-Target", path[strings.LastIndex(path, "/")+1:])
		}
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "request")
		if WorkspaceRequest(w, r, target) {
			if method == "GET" {
				Read(w, r, target)
			} else {
				policy.Write(w, r, nil, target, db, []byte("test"))
			}
		}
		if w.Code != status {
			t.Fatalf("%s got %d %s", path, w.Code, w.Body)
		}
		var data readObject
		_ = json.Unmarshal(w.Body.Bytes(), &data)
		if v, ok := data["previewId"].(string); ok {
			return v
		}
		return w.Body.String()
	}
	if list := send("", "GET", "/workspaces", "", "", 200); strings.Contains(list, a) || strings.Contains(list, "hidden") || !strings.Contains(list, b) {
		t.Fatal(list)
	}
	send(a, "GET", "/admin/services", "", "", 403)
	send("", "GET", "/admin/services", "", "", 403)
	send("", "GET", "/admin/ca_certificates", "", "", 403)
	db.target.Grants = a + "," + b + ",workspaces,ca_certificates"
	send(a, "GET", "/admin/ca_certificates", "", "", 403)
	if page := send(a, "GET", "/admin/services", "", "", 200); !strings.Contains(page, "/workspaces/"+a+"/admin/services?offset=aa") {
		t.Fatal(page)
	}
	proof := send(a, "POST", "/previews", `{"method":"PATCH","path":"/services/same","body":{"enabled":false}}`, "", 200)
	send(b, "PATCH", "/admin/services/same", `{"enabled":false}`, proof, 409)
	send(a, "PATCH", "/admin/services/same", `{"enabled":false}`, proof, 200)
	proof = send("", "POST", "/previews", `{"method":"DELETE","path":"/ca_certificates/ca"}`, "", 200)
	send("", "DELETE", "/admin/ca_certificates/ca", "", proof, 409)
	proof = send("", "POST", "/previews", `{"method":"POST","path":"/workspaces","body":{"name":"new"}}`, "", 200)
	send("", "POST", "/admin/workspaces", `{"name":"new"}`, proof, 200)
	send("", "POST", "/previews", `{"method":"DELETE","path":"/workspaces/`+a+`"}`, "", 403)
	proof = send("", "POST", "/previews", `{"method":"DELETE","path":"/workspaces/`+b+`"}`, "", 200)
	send("", "DELETE", "/admin/workspaces/"+b, "", proof, 204)
}
