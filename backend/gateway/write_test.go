package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"king/backend/store"
)

type writeTestDB struct {
	intent  store.Intent
	target  store.TargetAccess
	saved   *store.Proof
	fail    string
	outcome string
}

func (db *writeTestDB) Target(context.Context, []byte, string) (store.TargetAccess, error) {
	return db.target, nil
}
func (db *writeTestDB) WithResourceLock(ctx context.Context, _ string, f func(context.Context) error) error {
	return f(ctx)
}
func (db *writeTestDB) SavePreview(_ context.Context, _ store.Write, p store.Proof) (time.Time, error) {
	db.saved = &p
	return time.Now().Add(120 * time.Second), nil
}
func (db *writeTestDB) BeginWrite(_ context.Context, _ store.Write, p *store.Proof, intent store.Intent) error {
	db.intent = intent
	if db.fail == "intent" {
		return errors.New("unavailable")
	}
	if !reflect.DeepEqual(p, db.saved) {
		return store.ErrConflict
	}
	db.saved = nil
	return nil
}
func (db *writeTestDB) RecordResult(_ context.Context, _, outcome string) error {
	if db.fail == "result" && outcome == "succeeded" {
		return errors.New("unavailable")
	}
	db.outcome = outcome
	return nil
}

func TestWritePreviewBindsSecretAndAuditsOnce(t *testing.T) {
	var writes atomic.Int32
	var schemaChanged atomic.Bool
	t.Setenv("KING_DEMO_ENVIRONMENTS", "prod,other")
	const old = `{"id":"p1","name":"king-demo","config":{"token":"private-old","message":"old","labels":["a"]}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-only" && r.Header.Get("Authorization") != "Bearer rotated-test" || r.Header.Get("X-King-Preview") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected forwarded headers")
		}
		if r.URL.Path == "/" {
			fmt.Fprint(w, `{"version":"3.9.5","plugins":{"available_on_server":{"king-demo":{"version":"1.0.0"}}},"configuration":{"database":"postgres"}}`)
			return
		}
		if r.URL.Path == "/schemas/plugins/king-demo" {
			fmt.Fprintf(w, `{"fields":[{"config":{"type":"record","required":%t}}]}`, schemaChanged.Load())
			return
		}
		if r.Method == "GET" {
			fmt.Fprint(w, old)
			return
		}
		writes.Add(1)
		var body writeObject
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		cfg, _ := body["config"].(writeObject)
		if cfg["token"] != "private-old" || cfg["message"] != "new" {
			t.Error("omitted secret not preserved")
		}
		fmt.Fprint(w, old)
	}))
	defer server.Close()
	t.Setenv("KING_SECRET_TEST_WRITE", "test-only")
	db := &writeTestDB{target: store.TargetAccess{Environment: store.Environment{Slug: "prod", IsProduction: true}, BaseURL: server.URL, SecretRef: "KING_SECRET_TEST_WRITE"}}
	demo := false
	send := func(method, path, body, preview string, status int) writeObject {
		t.Helper()
		r := httptest.NewRequest(method, "/api/environments/"+db.target.Slug+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Cookie", "test=1")
		r.Header.Set("X-King-Preview", preview)
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "test")
		policy := WritePolicy{environments: []string{db.target.Slug}}
		policy.Write(w, r, []byte("session"), db.target, db, policy.PreviewKey([]byte("key"), db.target.Slug, demo))
		if w.Code != status || strings.Contains(w.Body.String(), "private-") {
			t.Fatalf("unexpected status %d or leaked token, expected %d", w.Code, status)
		}
		data, _ := writeDecode(w.Body.Bytes())
		return data
	}
	const patch = "/admin/plugins/p1"
	const body = `{"config":{"message":"new"}}`
	preview := func(payload string) writeObject {
		return send("POST", "/previews", `{"method":"PATCH","path":"/plugins/p1","body":`+payload+"}", "", 200)
	}
	changed := preview(`{"config":{"token":"private-new"}}`)
	if changed["diff"].([]any)[0].(writeObject)["after"] != "[REDACTED]" {
		t.Fatal("missing marker")
	}
	send("PATCH", patch, `{"config":{"token":"private-other"}}`, changed["previewId"].(string), 409)
	id := preview(body)["previewId"].(string)
	t.Setenv("KING_DEMO_ENVIRONMENTS", "other")
	send("POST", "/previews", `{"method":"PATCH","path":"/plugins/p1","body":`+body+"}", "", 403)
	send("PATCH", patch, body, id, 403)
	t.Setenv("KING_DEMO_ENVIRONMENTS", "prod,other")
	t.Setenv(db.target.SecretRef, "rotated-test")
	send("PATCH", patch, body, id, 409)
	t.Setenv(db.target.SecretRef, "test-only")
	demo = true
	send("PATCH", patch, body, id, 409)
	demo = false
	schemaChanged.Store(true)
	send("PATCH", patch, body, id, 409)
	schemaChanged.Store(false)
	db.target.Slug = "other"
	send("PATCH", patch, body, id, 409)
	db.target.Slug = "prod"
	db.fail = "intent"
	send("PATCH", patch, body, id, 503)
	if writes.Load() != 0 {
		t.Fatal("sent before audit")
	}
	db.fail = "result"
	if send("PATCH", patch, body, id, 502)["kingCode"] != "WRITE_OUTCOME_UNKNOWN" || db.outcome != "unknown" {
		t.Fatal("lost result not reported")
	}
	send("PATCH", patch, body, id, 409)
	if writes.Load() != 1 {
		t.Fatal("unexpected write count")
	}
}

func TestWriteCORSConfig(t *testing.T) {
	body, ok := writeDecode([]byte(`{"name":"cors","config":{"origins":["*"],"headers":["Authorization"],"methods":["GET"],"exposed_headers":null,"credentials":false,"private_network":false,"max_age":600,"preflight_continue":true}}`))
	op := writeOperation{kind: "plugins", method: "POST", body: body}
	if !ok || !op.validate(nil) || writeProject("plugins", body)["name"] != "cors" {
		t.Fatal("valid CORS plugin rejected")
	}
}

func TestWriteRejectsAmbiguousOrUnregisteredConfig(t *testing.T) {
	for _, raw := range []string{
		`{"name":"cors","config":{"headers":{"Authorization":"hidden"}}}`,
		`{"name":"cors","config":{"methods":["INVALID"]}}`,
		`{"name":"king-demo","config":{"token":"[REDACTED]"}}`,
		`{"name":"king-demo","config":{"labels":[1]}}`,
		`{"name":"basic-auth","config":{"hide_credentials":true,"hide_credentials":false}}`,
		`{"name":"rate-limiting","config":{"redis_password":"test"}}`,
	} {
		body, ok := writeDecode([]byte(raw))
		if ok && (writeOperation{kind: "plugins", method: "POST", body: body}).validate(nil) {
			t.Fatal("unsafe config accepted")
		}
	}
}
