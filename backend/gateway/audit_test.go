package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"king/backend/store"
)

func TestAuditCursorBoundToSessionAndFilters(t *testing.T) {
	w := store.Write{Slug: "dev", TokenHash: []byte("a")}
	key := []byte("test")
	cursor := auditCursor(key, w, store.AuditFilter{Before: 3})
	if f, ok := auditFilter("cursor="+cursor, key, w); !ok || f.Before != 3 {
		t.Fatal("cursor rejected")
	}
	for _, q := range []string{"cursor=" + cursor + "&requestId=x", "cursor=" + cursor + "a", "workspaceId=x", "requestId=a&requestId=b", "start=bad"} {
		if _, ok := auditFilter(q, key, w); ok {
			t.Fatal(q)
		}
	}
	w.WorkspaceID = "11111111-1111-1111-1111-111111111111"
	if _, ok := auditFilter("cursor="+cursor, key, w); ok {
		t.Fatal("workspace replay")
	}
	w.WorkspaceID = ""
	w.TokenHash = []byte("b")
	if _, ok := auditFilter("cursor="+cursor, key, w); ok {
		t.Fatal("session replay")
	}
}

func TestAuditRecoveryRequiresExplicitApproval(t *testing.T) {
	prod := []string{"prod"}
	for _, tc := range []struct {
		envs, resources string
		read, reconcile []string
		want            bool
	}{
		{"", "prod:services", prod, prod, false},
		{"prod", "", prod, prod, false},
		{"dev", "prod:services", prod, prod, false},
		{"prod", "dev:services", prod, prod, false},
		{"prod", "prod:services", nil, prod, false},
		{"prod", "prod:services", prod, nil, false},
		{"prod", "prod:services", prod, prod, true},
	} {
		recovery, err := NewWritePolicy(tc.envs, tc.resources)
		if err != nil {
			t.Fatal(err)
		}
		p := AuditPolicy{Read: tc.read, Reconcile: tc.reconcile, Recovery: recovery}
		if slices.Contains(p.Capabilities("prod"), "audit.reconcile") != tc.want {
			t.Errorf("unexpected capabilities for %+v", tc)
		}
	}
}

func TestAuditAcrossReplicas(t *testing.T) {
	dsn := os.Getenv("KING_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	conn, err := pgx.Connect(ctx, dsn)
	must(err)
	defer conn.Close(ctx)
	schema := fmt.Sprintf("king_audit_%d", time.Now().UnixNano())
	_, err = conn.Exec(ctx, "CREATE SCHEMA "+schema+"; SET search_path TO "+schema)
	must(err)
	defer conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	u, err := url.Parse(dsn)
	must(err)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	a, err := store.Open(ctx, u.String())
	must(err)
	defer a.Close()
	b, err := store.Open(ctx, u.String())
	must(err)
	defer b.Close()
	must(a.Migrate(ctx))

	var sent atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			fmt.Fprint(w, `{"version":"3.9.5","configuration":{"database":"postgres"}}`)
		case r.Method == "GET":
			w.WriteHeader(404)
		default:
			sent.Add(1)
			if sent.Load() == 1 {
				time.Sleep(500 * time.Millisecond)
			}
			var payload writeObject
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(payload)
		}
	}))
	defer upstream.Close()
	t.Setenv("KING_SECRET_QA", "test")
	_, err = conn.Exec(ctx, `INSERT INTO environment(slug,display_name,base_url,is_production,secret_ref,enabled)
 VALUES('prod','Prod',$1,true,'KING_SECRET_QA',true)`, upstream.URL)
	must(err)
	_, err = conn.Exec(ctx, `INSERT INTO principal(issuer,subject,display_name) VALUES('test','a','A'),('test','b','B');
 INSERT INTO grant_binding(principal_id,environment_id,role) VALUES(1,1,'Administrator'),(2,1,'Administrator');`)
	must(err)
	hash := bytes.Repeat([]byte{1}, 32)
	other := bytes.Repeat([]byte{2}, 32)
	for i, h := range [][]byte{hash, other} {
		_, err = conn.Exec(ctx, `INSERT INTO session(token_hash,principal_id,csrf_secret_ref,expires_at) VALUES($1,$2,'ref',now()+interval '1 hour')`, h, i+1)
		must(err)
	}
	target, err := a.Target(ctx, hash, "prod")
	must(err)
	policy, _ := NewWritePolicy("prod", "prod:services")
	key := []byte("test")
	const base = "/api/environments/prod/"
	const body = `{"host":"example.org"}`
	send := func(db *store.Store, id, preview string) *httptest.ResponseRecorder {
		path, data := "admin/services", body
		if preview == "" {
			path, data = "previews", `{"method":"POST","path":"/services","body":`+body+"}"
		}
		r := httptest.NewRequest("POST", base+path, strings.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-King-Preview", preview)
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", id)
		policy.Write(w, r, hash, target, db, key)
		return w
	}
	preview := func() string {
		w := send(a, "preview", "")
		var p struct{ PreviewID string }
		must(json.Unmarshal(w.Body.Bytes(), &p))
		if p.PreviewID == "" {
			t.Fatal(w.Body)
		}
		return p.PreviewID
	}
	old := preview()
	must(b.RetirePreviews(ctx))
	if w := send(a, "old", old); w.Code != 409 {
		t.Fatal(w.Body)
	}
	id := preview()
	// Limit only the synthetic upstream request. The second BFF must acquire
	// the same database lock and reject the consumed preview after the timeout.
	original := adminHTTP
	adminHTTP = &http.Client{Transport: original.Transport, Timeout: 300 * time.Millisecond}
	defer func() { adminHTTP = original }()
	results := make(chan *httptest.ResponseRecorder, 2)
	for i, db := range []*store.Store{a, b} {
		go func() { results <- send(db, fmt.Sprintf("req-%d", i), id) }()
	}
	var requestID string
	for range 2 {
		w := <-results
		if w.Code == 504 && strings.Contains(w.Body.String(), "WRITE_OUTCOME_UNKNOWN") {
			requestID = w.Header().Get("X-Request-Id")
		} else if w.Code != 409 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if requestID == "" || sent.Load() != 1 {
		t.Fatal(requestID, sent.Load())
	}
	audit := AuditPolicy{Read: []string{"prod"}, Reconcile: []string{"prod"}, Writes: policy}
	query := func(db *store.Store, h []byte, payload string, want int) string {
		t.Helper()
		method, path := "GET", "?requestId="+requestID
		if payload != "" {
			method, path = "POST", "/"+requestID+"/reconciliation"
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, base+"audit-events"+path, strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		audit.Serve(w, r, h, target, db, key)
		if w.Code != want {
			t.Fatalf("expected %d, got %d %s", want, w.Code, w.Body)
		}
		return w.Body.String()
	}
	const resolution = `{"outcome":"succeeded","reason":"gateway-verified","evidenceRef":"OPS-123"}`
	if strings.Contains(query(a, other, "", 200), requestID) {
		t.Fatal("cross-user leak")
	}
	query(a, other, resolution, 409)
	query(a, hash, strings.Replace(resolution, "OPS-123", "https://private", 1), 400)
	if !strings.Contains(query(a, hash, "", 200), `"unresolved":true`) {
		t.Fatal("missing unknown")
	}
	audit.Reconcile = nil
	query(a, hash, resolution, 403)
	audit.Reconcile = []string{"prod"}
	query(b, hash, resolution, 204)
	query(a, hash, resolution, 409)
	data := query(a, hash, "", 200)
	if sent.Load() != 1 || !strings.Contains(data, `"result":"unknown"`) || !strings.Contains(data, `"reconciled":"succeeded"`) || !strings.Contains(data, "OPS-123") {
		t.Fatal(data)
	}

	// Simulate complete loss of result storage, including the fallback unknown.
	requestID = "lost-result"
	_, err = conn.Exec(ctx, `ALTER TABLE audit_event ADD CONSTRAINT simulate_failure CHECK
 (request_id <> 'lost-result' OR phase <> 'result')`)
	must(err)
	if w := send(b, requestID, preview()); w.Code != 502 || !strings.Contains(w.Body.String(), "WRITE_OUTCOME_UNKNOWN") {
		t.Fatal(w.Code, w.Body)
	}
	query(a, hash, resolution, 409)
	_, err = conn.Exec(ctx, `UPDATE audit_event SET occurred_at=now()-interval '1 minute' WHERE request_id=$1`, requestID)
	must(err)
	if !strings.Contains(query(a, hash, "", 200), `"unresolved":true`) {
		t.Fatal("missing stale intent")
	}
	policy = WritePolicy{}
	audit.Writes = policy
	query(a, hash, resolution, 403)
	audit.Recovery, err = NewWritePolicy("prod", "prod:routes")
	must(err)
	query(a, hash, resolution, 409)
	audit.Recovery, err = NewWritePolicy("prod", "prod:services")
	must(err)
	audit.Writes, err = NewWritePolicy("prod", "prod:routes")
	must(err)
	query(a, hash, resolution, 409)
	audit.Writes = policy
	query(a, other, resolution, 409)
	for _, token := range []string{"", id} {
		if w := send(a, "frozen", token); w.Code != 403 {
			t.Fatalf("write freeze: got %d %s", w.Code, w.Body)
		}
	}
	query(a, hash, resolution, 204)
	query(b, hash, resolution, 409)
	events, err := b.Audit(ctx, requestID)
	must(err)
	if sent.Load() != 2 || len(events) != 2 || events[0].Phase != "intent" || events[1].Phase != "reconciled" {
		t.Fatal(events)
	}
}
