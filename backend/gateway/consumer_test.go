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

func TestConsumerIdentityAndPluginScope(t *testing.T) {
	parent := newCreateID("consumers", t.Name())
	path := "/consumers/" + parent + "/key-auth"
	const existing = `{"id":"c","username":"first","custom_id":"external","credentials":["hidden"]}`
	const plugin = `{"id":"p","name":"rate-limiting","consumer":{"id":"c"},"config":{"minute":60}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /":
			fmt.Fprint(w, `{"version":"3.9.5","configuration":{"database":"postgres"},"plugins":{"available_on_server":{"rate-limiting":true,"key-auth":true}}}`)
		case "GET /consumers/" + parent:
			fmt.Fprintf(w, `{"id":%q}`, parent)
		case "GET /schemas/plugins/key-auth":
			fmt.Fprint(w, `{"fields":[{"config":{"type":"record"}}]}`)
		case "GET " + path, "GET /certificates/missing", "GET /keys/missing":
			w.WriteHeader(404)
			fmt.Fprint(w, `{"code":"hidden"}`)
		case "GET /consumers":
			if r.URL.Query().Get("offset") == "" {
				fmt.Fprint(w, `{"data":[],"offset":"next","next":"/consumers?offset=next"}`)
			} else {
				fmt.Fprint(w, `{"data":[`+existing+`]}`)
			}
		case "GET /consumers/c":
			fmt.Fprint(w, existing)
		case "GET /consumers/b":
			fmt.Fprint(w, `{"id":"b"}`)
		case "GET /consumers/c/plugins":
			fmt.Fprint(w, `{"data":[]}`)
		case "GET /plugins/p":
			fmt.Fprint(w, plugin)
		case "GET /schemas/plugins/rate-limiting":
			fmt.Fprint(w, `{"fields":[{"config":{"type":"record","fields":[{"limit_by":{"one_of":["consumer"]}}]}}]}`)
		case "POST " + path, "POST /consumers", "PATCH /consumers/c", "POST /consumers/c/plugins":
			var body writeObject
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Error("missing body")
			}
			if r.Method == "PATCH" {
				body["id"] = "c"
			}
			if strings.HasSuffix(r.URL.Path, "/plugins") {
				if writeRef(body, "consumer") != "c" {
					t.Error("lost consumer scope")
				}
				body["id"] = "p"
			}
			body["credentials"] = "hidden"
			json.NewEncoder(w).Encode(body)
		case "DELETE /plugins/p", "DELETE /consumers/c":
			w.WriteHeader(204)
		default:
			if r.Method != "GET" || !strings.HasPrefix(r.URL.Path, "/consumers/") {
				t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	t.Setenv("KING_SECRET_TEST_WRITE", "test-only")
	db := &writeTestDB{target: store.TargetAccess{Environment: store.Environment{Slug: "dev"}, BaseURL: server.URL, SecretRef: "KING_SECRET_TEST_WRITE"}}
	policy, _ := NewWritePolicy("dev", "")
	send := func(method, path, body string, status int, want string) {
		t.Helper()
		r := httptest.NewRequest(method, "/api/environments/dev/admin"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "fixture")
		if method == "GET" {
			policy.Read(w, r, db.target)
		} else {
			policy.Write(w, r, nil, db.target, db, nil)
		}
		if w.Code != status || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "hidden") {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	send("POST", path, `{"key":"hidden"}`, 403, "FORBIDDEN")
	policy, _ = NewWritePolicy("dev", "dev:consumers,dev:plugins,dev:consumer_groups")
	send("GET", "/consumer_groups", "", 403, "FORBIDDEN")
	send("POST", "/consumer_groups/g/plugins", `{"name":"rate-limiting-advanced"}`, 403, "FORBIDDEN")
	send("POST", path, `{"key":"hidden"}`, 200, `"id":`)
	if db.intent.RequestID != "fixture" || db.intent.Action != "key-auth.post" || !credentialID.MatchString(db.intent.ResourceID) || db.outcome != "succeeded" {
		t.Fatal("unexpected credential audit record")
	}
	for _, missing := range []string{path, "/certificates/missing", "/keys/missing"} {
		send("GET", missing, "", 404, "NOT_FOUND")
	}
	send("GET", "/consumers/external", "", 200, `"id":"c"`)
	for _, body := range []string{`{"username":"new"}`, `{"custom_id":"new"}`, `{"username":"new","custom_id":"new"}`} {
		send("POST", "/consumers", body, 200, `"id":`)
	}
	send("POST", "/consumers", `{"username":"FIRST"}`, 409, `"username":"already exists"`)
	send("POST", "/consumers", `{"custom_id":"external"}`, 409, `"custom_id":"already exists"`)
	send("PATCH", "/consumers/c", `{"username":null,"custom_id":null}`, 400, "CONSUMER_IDENTITY_REQUIRED")
	send("PATCH", "/consumers/c", `{"username":null}`, 200, `"username":null`)
	send("POST", "/consumers/c/plugins", `{"name":"rate-limiting","config":{"minute":60}}`, 200, `"consumer":{"id":"c"}`)
	send("POST", "/consumers/c/plugins", `{"name":"basic-auth"}`, 400, "INVALID_REQUEST")
	send("PATCH", "/consumers/b/plugins/p", `{"enabled":false}`, 409, "PREVIEW_CONFLICT")
	send("PATCH", "/plugins/p", `{"consumer":null}`, 400, "INVALID_REQUEST")
	send("DELETE", "/consumers/c/plugins/p", "", 204, "")
	send("DELETE", "/consumers/c", "", 204, "")
}
