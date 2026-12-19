package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRejectsAmbiguousImports(t *testing.T) {
	for _, raw := range []string{`{"Version":1,"version":2}`, `{"role":"Viewer"}`, `{"grants":null}`, `{}{}`} {
		if DecodeConfig([]byte(raw), &Manifest{}) == nil {
			t.Fatal(raw)
		}
	}
	m, o := fixture()
	m.Environments = append(m.Environments, m.Environments[0])
	if m.validate(o) == nil {
		t.Fatal("duplicate slug")
	}
	m, o = fixture()
	m.Environments[0].BaseURL = "https://other.test"
	if m.validate(o) == nil {
		t.Fatal("unapproved origin")
	}
}

func fixture() (Manifest, ImportOptions) {
	yes, no := true, false
	prod := EnvironmentSpec{"prod", "Prod", "https://prod.test", "KING_SECRET_PROD", &yes, &yes, Connection{}}
	dev := EnvironmentSpec{"dev", "Dev", "https://dev.test", "KING_SECRET_DEV", &no, &yes, Connection{}}
	m := Manifest{1, []EnvironmentSpec{prod, dev}, []PrincipalSpec{{"a", "Alice", &no}, {"b", "Bob", &no}}, []GrantSpec{
		{"a", "prod", "Administrator", &no}, {"a", "dev", "Administrator", &no}, {"b", "dev", "Administrator", &no},
	}}
	o := ImportOptions{Actor: "test", HasSecret: func(string) bool { return true }, Policy: Policy{"https://issuer.test", map[string]Target{"prod": {prod.BaseURL, prod.SecretRef, prod.Connection}, "dev": {dev.BaseURL, dev.SecretRef, dev.Connection}}}}
	return m, o
}

func TestManagementLifecycle(t *testing.T) {
	dsn := os.Getenv("KING_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set KING_TEST_DATABASE_URL to an isolated PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := Open(ctx, dsn)
	must(err)
	defer db.Close()
	schema := fmt.Sprintf("king_test_%d", time.Now().UnixNano())
	_, err = db.db.Exec(ctx, "CREATE SCHEMA "+schema)
	must(err)
	defer db.db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg := db.db.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	must(err)
	s := &Store{pool}
	defer s.Close()

	bad := fstest.MapFS{"migrations/001.sql": {Data: []byte("CREATE TABLE principal(id int); SELECT 1/0")}}
	if s.migrate(ctx, bad) == nil {
		t.Fatal("migration must fail")
	}
	prior := fstest.MapFS{}
	for _, name := range []string{"001_management.sql", "002_connection.sql", "003_audit.sql"} {
		path := "migrations/" + name
		data, e := migrations.ReadFile(path)
		must(e)
		prior[path] = &fstest.MapFile{Data: data}
	}
	must(s.migrate(ctx, prior))
	must(s.Migrate(ctx))
	must(s.Migrate(ctx))
	var uuidColumns int
	must(s.db.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema()
 AND table_name IN ('preview','audit_event') AND column_name='workspace_id' AND data_type='uuid'`).Scan(&uuidColumns))
	if uuidColumns != 2 {
		t.Fatal("workspace column types")
	}
	m, o := fixture()
	_, err = s.Import(ctx, m, o)
	must(err)
	var n int
	must(s.db.QueryRow(ctx, "SELECT count(*) FROM principal").Scan(&n))
	if n != 0 {
		t.Fatal("dry run committed")
	}
	o.Apply = true
	_, err = s.Import(ctx, m, o)
	must(err)
	diff, err := s.Import(ctx, m, o)
	must(err)
	if len(diff) != 0 {
		t.Fatal(diff)
	}
	m.Principals[0].DisplayName = "changed"
	if _, err = s.Import(ctx, m, o); !errors.Is(err, ErrVersion) {
		t.Fatal(err)
	}

	a, b := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	expiry := time.Now().Add(time.Hour)
	must(s.SaveLogin(ctx, Login{a, b, a, []byte("protected"), "/", expiry}))
	_, err = s.TakeLogin(ctx, a, b)
	must(err)
	if _, err = s.TakeLogin(ctx, a, b); !errors.Is(err, ErrLogin) {
		t.Fatal("login replay", err)
	}
	must(s.CreateSession(ctx, o.Policy.Issuer, "a", a, "ref", expiry))
	must(s.CreateSession(ctx, o.Policy.Issuer, "b", b, "ref", expiry))
	must(s.SetPageSize(ctx, a, 50))
	for token, size := range map[string]int{string(a): 50, string(b): 25} {
		v, err := s.Session(ctx, []byte(token))
		must(err)
		if v.PageSize != size {
			t.Fatal(v.PageSize)
		}
	}
	target, err := s.Target(ctx, a, "prod")
	must(err)
	w := Write{TokenHash: a, Slug: "prod", Revision: target.Revision}
	p := Proof{a, b, a, "v1"}
	_, err = s.SavePreview(ctx, w, p)
	must(err)
	if err = s.BeginWrite(ctx, w, &p, Intent{"bad", "invalid action", "id"}); err == nil {
		t.Fatal("invalid audit accepted")
	}
	peerPool, err := pgxpool.NewWithConfig(ctx, s.db.Config())
	must(err)
	peer := &Store{peerPool}
	defer peer.Close()
	must(peerPool.Ping(ctx))

	// Distinct request IDs keep audit uniqueness from masking preview reuse.
	start := make(chan struct{})
	var wg sync.WaitGroup
	ids := [2]string{"req-a", "req-b"}
	var results [2]error
	for i, client := range []*Store{s, peer} {
		wg.Go(func() {
			<-start
			results[i] = client.BeginWrite(ctx, w, &p, Intent{ids[i], "service.update", "id"})
		})
	}
	close(start)
	wg.Wait()
	winner := 0
	if results[0] != nil {
		winner = 1
	}
	if results[winner] != nil || !errors.Is(results[1-winner], ErrConflict) {
		t.Fatalf("want one success and one preview conflict, got %v", results)
	}
	req := ids[winner]
	must(s.RecordResult(ctx, req, "unknown"))
	pending, err := s.Unresolved(ctx, 0)
	must(err)
	if len(pending) != 1 || pending[0].RequestID != req {
		t.Fatal(pending)
	}
	must(s.Reconcile(ctx, req, "succeeded"))
	events, err := s.Audit(ctx, req)
	must(err)
	if len(events) != 3 {
		t.Fatal(events)
	}

	yes := true
	revoke := Manifest{Version: 2, Grants: m.Grants}
	for i := range revoke.Grants {
		revoke.Grants[i].Revoked = &yes
	}
	if _, err = s.Import(ctx, revoke, o); !errors.Is(err, ErrNoAdmin) {
		t.Fatal("removed last admin", err)
	}
	unused := Proof{b, b, a, "v1"}
	_, err = peer.SavePreview(ctx, w, unused)
	must(err)
	revoke.Grants = revoke.Grants[:1]
	_, err = s.Import(ctx, revoke, o)
	must(err)
	envs, err := s.Environments(ctx, a)
	must(err)
	if len(envs) != 1 || envs[0].Slug != "dev" {
		t.Fatal(envs)
	}
	if _, err = s.Target(ctx, a, "prod"); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	intent := Intent{"revoked", "service.update", "id"}
	if err = peer.BeginWrite(ctx, w, &unused, intent); !errors.Is(err, ErrForbidden) {
		t.Fatal("confirmation after revocation", err)
	}
	revoke.Version++
	revoke.Grants[0].Revoked = new(bool)
	_, err = s.Import(ctx, revoke, o)
	must(err)
	if err = peer.BeginWrite(ctx, w, &unused, intent); !errors.Is(err, ErrConflict) {
		t.Fatal("old preview after grant restoration", err)
	}
	_, err = s.SavePreview(ctx, w, unused)
	must(err)
	prod := m.Environments[0]
	prod.ConnectionVersion++
	o.Policy.Targets["prod"] = Target{prod.BaseURL, prod.SecretRef, prod.Connection}
	_, err = s.Import(ctx, Manifest{Version: 4, Environments: []EnvironmentSpec{prod}}, o)
	must(err)
	rotated, err := s.Target(ctx, a, "prod")
	must(err)
	if rotated.Revision != w.Revision+1 || rotated.ConnectionVersion != 1 {
		t.Fatal("rotation did not advance revision")
	}
	if err = peer.BeginWrite(ctx, w, &unused, intent); !errors.Is(err, ErrConflict) {
		t.Fatal("preview survived rotation", err)
	}
	testWorkspaceAudit(t, s, a)
	must(s.Logout(ctx, a))
	if _, err = s.Session(ctx, a); !errors.Is(err, ErrUnauthorized) {
		t.Fatal(err)
	}
}

func TestConnectionRequiresExactPolicy(t *testing.T) {
	m, o := fixture()
	e := &m.Environments[0]
	e.BaseURL += "/admin/v1"
	e.Connection = Connection{"api_key", "X-API-Key", 1}
	if m.validate(o) == nil {
		t.Fatal("policy mismatch")
	}
	o.Policy.Targets[e.Slug] = Target{e.BaseURL, e.SecretRef, e.Connection}
	if err := m.validate(o); err != nil {
		t.Fatal(err)
	}
	for _, header := range []string{"Host", "Cookie", "Proxy-Authorization", "X-Forwarded-For", "X-King-Preview", "Authorization", "X-API-Key\r\n"} {
		e.HeaderName = header
		o.Policy.Targets[e.Slug] = Target{e.BaseURL, e.SecretRef, e.Connection}
		if m.validate(o) == nil {
			t.Fatal("unsafe header accepted")
		}
	}
	for _, base := range []string{"http://prod.test", "https://prod.test/a/..", "https://prod.test/%2f", "https://user@prod.test", "https://prod.test/?key=x"} {
		if _, _, ok := (Connection{}).Endpoint(base, e.SecretRef); ok {
			t.Fatal(base)
		}
	}
	if _, _, ok := (Connection{}).Endpoint(e.BaseURL, "KING_KEY"); ok {
		t.Fatal("unrelated secret accepted")
	}
}
