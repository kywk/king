package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"king/backend/iam"
	"king/backend/store"
)

func TestIAMContract(t *testing.T) {
	const secret = "simulation-only"
	sim := iam.Simulator(secret)
	var revoked, mismatched atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if revoked.Load() && r.URL.Path == "/iam" {
			w.WriteHeader(403)
			return
		}
		if mismatched.Load() && r.URL.Path == "/iam" {
			w.Header().Set("ETag", `"revision"`)
			fmt.Fprint(w, `{"contract":"king-iam-sim-v1","complete":true,"self":"11111111-1111-1111-1111-111111111111","data":[{"id":"11111111-1111-1111-1111-111111111111","kind":"user","name":"other"}]}`)
			return
		}
		sim.ServeHTTP(w, r)
	}))
	defer upstream.Close()
	t.Setenv("KING_SECRET_IAM", secret)
	db := &writeTestDB{target: store.TargetAccess{Environment: store.Environment{Slug: "dev", Enterprise: true}, BaseURL: upstream.URL, SecretRef: "KING_SECRET_IAM", Grants: "iam"}}
	policy, _ := NewWritePolicy("dev", "")
	send := func(method, path, body, proof string, status int) writeObject {
		t.Helper()
		r := httptest.NewRequest(method, db.target.Prefix()+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-King-Preview", proof)
		if method == "DELETE" {
			r.Header.Set("X-King-Delete-Target", strings.TrimPrefix(path, "/admin/iam/"))
		}
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "iam-test")
		if method == "GET" {
			policy.ReadIAM(w, r, db.target)
		} else {
			policy.Write(w, r, nil, db.target, db, []byte("test"))
		}
		if w.Code != status || strings.Contains(w.Body.String(), "king-role") {
			t.Fatalf("%s %s: %d %s", path, body, w.Code, w.Body)
		}
		var out writeObject
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	send("GET", "/admin/iam", "", "", 403)
	policy, _ = NewWritePolicy("dev", "dev:iam")
	db.target.Grants = "workspaces"
	send("GET", "/admin/iam", "", "", 403)
	db.target.Grants = "iam"
	send("POST", "/admin/iam", `{"kind":"user","name":"ops"}`, "", 428)
	preview := func(body string, status int) string {
		t.Helper()
		out := send("POST", "/previews", `{"method":"POST","path":"/iam","body":`+body+`}`, "", status)
		token, _ := out["previewId"].(string)
		return token
	}
	add := func(body string) string {
		t.Helper()
		out := send("POST", "/admin/iam", body, preview(body, 200), 200)
		return out["id"].(string)
	}
	admin := add(`{"kind":"admin","name":"ops"}`)
	mail := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/mailbox", nil)
	req.Header.Set("Authorization", "Bearer "+secret)
	sim.ServeHTTP(mail, req)
	if !strings.Contains(mail.Body.String(), "ops@example.test") {
		t.Fatal("missing invite")
	}
	team := add(`{"kind":"team","name":"ops"}`)
	group := add(`{"kind":"group","name":"staff"}`)
	role := add(`{"kind":"role","name":"reader"}`)
	add(fmt.Sprintf(`{"kind":"membership","source":%q,"target":%q}`, admin, group))
	add(fmt.Sprintf(`{"kind":"mapping","source":%q,"target":%q}`, group, team))
	add(fmt.Sprintf(`{"kind":"grant","source":%q,"target":%q}`, team, role))
	permission := fmt.Sprintf(`{"kind":"permission","source":%q,"endpoint":"/routes","action":"read"}`, role)
	id := add(permission)
	if len(send("GET", "/admin/iam", "", "", 200)["data"].([]any)) != 8 {
		t.Fatal("wrong inventory")
	}
	token := send("POST", "/previews", `{"method":"DELETE","path":"/iam/`+id+`"}`, "", 200)["previewId"].(string)
	send("DELETE", "/admin/iam/"+id, "", token, 204)
	preview(fmt.Sprintf(`{"kind":"grant","source":"10000000-0000-4000-8000-000000000001","target":%q}`, role), 403)
	preview(fmt.Sprintf(`{"kind":"grant","source":%q,"target":"10000000-0000-4000-8000-000000000002"}`, team), 403)
	token = preview(permission, 200)
	mismatched.Store(true)
	send("POST", "/admin/iam", permission, token, 403)
	mismatched.Store(false)
	revoked.Store(true)
	send("POST", "/admin/iam", permission, token, 403)
}
