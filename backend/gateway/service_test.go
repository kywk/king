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

func TestCreateRechecksPreviewID(t *testing.T) {
	for _, tc := range []struct{ path, body string }{
		{"/services", `{"host":"example.org","name":null}`},
		{"/consumers", `{"custom_id":"external"}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			checkCreatePreviewID(t, tc.path, tc.body)
		})
	}
}

func checkCreatePreviewID(t *testing.T, resource, body string) {
	policy, err := NewWritePolicy("prod", "prod:"+strings.TrimPrefix(resource, "/"))
	if err != nil {
		t.Fatal(err)
	}
	var occupied bool
	var checked string
	var writes int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			fmt.Fprint(w, `{"version":"3.9.5","configuration":{"database":"postgres"}}`)
		case r.Method == "GET" && r.URL.Path == "/consumers":
			fmt.Fprint(w, `{"data":[]}`)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, resource+"/"):
			id := strings.TrimPrefix(r.URL.Path, resource+"/")
			if len(id) != 36 || checked != "" && checked != id {
				t.Errorf("unexpected target %q", id)
			}
			checked = id
			if occupied {
				fmt.Fprintf(w, `{"id":%q}`, id)
			} else {
				w.WriteHeader(404)
			}
		case r.Method == "POST" && r.URL.Path == resource:
			writes++
			var body writeObject
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["id"] != checked || body["name"] != nil {
				t.Errorf("unexpected create %v", body)
			}
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(body)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	t.Setenv("KING_SECRET_TEST_WRITE", "test-only")
	db := &writeTestDB{target: store.TargetAccess{Environment: store.Environment{Slug: "prod", IsProduction: true}, BaseURL: server.URL, SecretRef: "KING_SECRET_TEST_WRITE"}}
	send := func(path, body, preview string, status int) writeObject {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/environments/prod"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-King-Preview", preview)
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "test")
		policy.Write(w, r, []byte("session"), db.target, db, []byte("key"))
		if w.Code != status {
			t.Fatalf("got %d %s, want %d", w.Code, w.Body, status)
		}
		data, _ := writeDecode(w.Body.Bytes())
		return data
	}
	preview := send("/previews", `{"method":"POST","path":"`+resource+`","body":`+body+"}", "", 200)["previewId"].(string)
	occupied = true
	send("/admin"+resource, body, preview, 409)
	occupied = false
	send("/admin"+resource, body, preview, 201)
	if writes != 1 || db.outcome != "succeeded" {
		t.Fatal("expected one audited create")
	}
}
