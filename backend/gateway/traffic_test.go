package gateway

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"king/backend/store"
)

func TestTargetHealthRechecksPreviewScopeAndRejectsUnsupportedActions(t *testing.T) {
	hits := 0
	state := "HEALTHY"
	failures := 1
	upstream := "u"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /":
			fmt.Fprint(w, `{"version":"3.9.5","configuration":{"database":"postgres","role":"traditional"}}`)
		case "GET /schemas/targets":
			fmt.Fprint(w, `{"fields":[{"target":{"type":"string"}}]}`)
		case "GET /upstreams/u":
			fmt.Fprintf(w, `{"id":"u","healthchecks":{"passive":{"unhealthy":{"http_failures":%d}}}}`, failures)
		case "GET /upstreams/u/targets/a":
			fmt.Fprintf(w, `{"id":"a","upstream":{"id":%q},"target":"a:80","weight":100}`, upstream)
		case "GET /upstreams/u/health":
			fmt.Fprintf(w, `{"data":[{"id":"a","upstream":{"id":"u"},"health":%q,"data":{"token":"private"}}]}`, state)
		case "PUT /upstreams/u/targets/a/unhealthy":
			hits++
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	t.Setenv("KING_SECRET_TEST_WRITE", "test-only")
	db := &writeTestDB{target: store.TargetAccess{Environment: store.Environment{Slug: "prod", IsProduction: true}, BaseURL: server.URL, SecretRef: "KING_SECRET_TEST_WRITE"}}
	p, _ := NewWritePolicy("prod", "prod:targets")
	const path = "/upstreams/u/targets/a/unhealthy"
	send := func(method, url, body, proof string, status int) writeObject {
		t.Helper()
		r := httptest.NewRequest(method, "/api/environments/prod"+url, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-King-Preview", proof)
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "test")
		p.Write(w, r, nil, db.target, db, []byte("key"))
		if w.Code != status || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		data, _ := writeDecode(w.Body.Bytes())
		return data
	}
	send("PUT", "/admin"+path, "", "", 428)
	send("PUT", "/admin"+path, "{}", "id", 400)
	send("PUT", "/admin/targets/a/unhealthy", "", "id", 400)
	send("PUT", "/admin/upstreams/u/targets/a/reset", "", "id", 400)
	const body = `{"method":"PUT","path":"` + path + `"}`
	failures = 0
	send("POST", "/previews", body, "", 403)
	failures = 1
	upstream = "other"
	send("POST", "/previews", body, "", 409)
	upstream = "u"
	preview := send("POST", "/previews", body, "", 200)
	if preview["diff"].([]any)[0].(writeObject)["after"] != "UNHEALTHY" {
		t.Fatal("missing health diff")
	}
	proof := preview["previewId"].(string)
	state = "UNHEALTHY"
	send("PUT", "/admin"+path, "", proof, 409)
	state = "HEALTHY"
	send("PUT", "/admin"+path, "", proof, 204)
	send("PUT", "/admin"+path, "", proof, 409)
	if hits != 1 || db.outcome != "succeeded" {
		t.Fatal(hits, db.outcome)
	}
}

func TestTrafficRejectsHiddenFieldsAndInvalidWeight(t *testing.T) {
	for _, body := range []string{`{"weight":65536}`, `{"weight":-1}`, `{"health":"HEALTHY"}`, `{"target":"user:pass@host:80"}`} {
		if validTrafficValidation("targets", []byte(body)) {
			t.Fatal(body)
		}
	}
	raw := []byte(`{"healthchecks":{"active":{"headers":{"Authorization":["private"]},"healthy":{"interval":5}}}}`)
	obj, _ := writeDecode(raw)
	safe := trafficEntity("upstreams", obj)
	if safe["king_read_only"] != true || validTrafficValidation("upstreams", raw) || strings.Contains(fmt.Sprint(safe), "private") || !strings.Contains(fmt.Sprint(safe), "interval") {
		t.Fatal("incorrect header projection")
	}
}
