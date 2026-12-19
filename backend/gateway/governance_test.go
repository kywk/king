package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"king/backend/store"
)

func TestGovernanceLifecycle(t *testing.T) {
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
	schema := fmt.Sprintf("governance_%d", time.Now().UnixNano())
	_, err = conn.Exec(ctx, "CREATE SCHEMA "+schema)
	must(err)
	defer conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		if strings.Contains(dsn, "?") {
			dsn += "&"
		} else {
			dsn += "?"
		}
		dsn += "search_path=" + schema
	} else {
		dsn += " search_path=" + schema
	}
	db, err := store.Open(ctx, dsn)
	must(err)
	defer db.Close()
	must(db.Migrate(ctx))
	yes, no := true, false
	const issuer = "https://issuer.test"
	const ref = "KING_SECRET_GOV_TEST"
	t.Setenv(ref, "fixture-value")
	target := store.Target{BaseURL: "https://private.test", SecretRef: ref}
	m := store.Manifest{Version: 1, Environments: []store.EnvironmentSpec{{Slug: "dev", DisplayName: "Dev", BaseURL: target.BaseURL, SecretRef: ref, Enabled: &yes, IsProduction: &no}}, Principals: []store.PrincipalSpec{{Subject: "alice", DisplayName: "A", Disabled: &no}, {Subject: "bob", DisplayName: "B", Disabled: &no}}, Grants: []store.GrantSpec{{Subject: "alice", Slug: "dev", Role: "Administrator", Revoked: &no}}}
	_, err = db.Import(ctx, m, store.ImportOptions{Apply: true, Actor: "test", HasSecret: func(string) bool { return true }, Policy: store.Policy{Issuer: issuer, Targets: map[string]store.Target{"dev": target}}})
	must(err)
	g := store.Governance{Issuer: issuer, Managers: []string{"alice"}, Targets: map[string]store.ManagedTarget{
		"dev":  {Target: target, Production: &no, Subjects: []string{"alice", "bob"}, Groups: []string{"ops"}},
		"prod": {Target: store.Target{BaseURL: "https://prod.test", SecretRef: ref}, Production: &yes, Subjects: []string{"alice"}},
	}}
	must(g.Validate(issuer))
	must(db.CheckGroups(ctx, g))
	alice, bob := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	expires := time.Now().Add(time.Hour)
	must(db.GroupSession(ctx, g, issuer, "alice", alice, "v1", expires, nil))
	if !db.CanGovern(ctx, g, alice, "dev") {
		t.Fatal("missing manager")
	}
	seq := 0
	call := func(hash []byte, body, proof string, status int) store.GovernanceResult {
		t.Helper()
		seq++
		method, path := "GET", "/api/environments/dev/governance"
		if body != "" {
			method = "POST"
		}
		if proof == "preview" {
			path += "/previews"
			proof = ""
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if proof != "" {
			r.Header.Set("X-King-Preview", proof)
		}
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", fmt.Sprintf("req%d", seq))
		access, err := db.Target(ctx, hash, "dev")
		must(err)
		GovernanceHTTP(w, r, hash, access, db, alice, g)
		if w.Code != status {
			t.Fatalf("%s: got %d want %d %s", body, w.Code, status, w.Body)
		}
		for _, v := range []string{ref, "private.test", "fixture-value", "alice", "bob"} {
			if strings.Contains(w.Body.String(), v) {
				t.Fatal("private value returned")
			}
		}
		var out store.GovernanceResult
		must(json.Unmarshal(w.Body.Bytes(), &out))
		return out
	}
	apply := func(body string) {
		t.Helper()
		p := call(alice, body, "preview", 200)
		if p.PreviewID == "" || p.ExpiresAt == nil {
			t.Fatal("no proof")
		}
		result := call(alice, body, p.PreviewID, 200)
		events, err := db.Audit(ctx, result.RequestID)
		must(err)
		if len(events) != 2 || events[1].Outcome != "succeeded" {
			t.Fatal(events)
		}
		call(alice, body, p.PreviewID, 409)
	}
	const rule = `{"slug":"dev","kind":"group","id":"ops","enabled":true}`
	const person = `{"slug":"dev","kind":"person","id":"2","enabled":true}`
	policy := g
	g = store.Governance{}
	call(alice, "", "", 403)
	call(alice, rule, "preview", 403)
	g = policy
	list := call(alice, "", "", 200)
	if len(list.Data) != 2 || len(list.Data[0].People) != 2 {
		t.Fatal(list)
	}
	call(alice, rule, "", 428)
	call(alice, `{"kind":"environment","slug":"dev","baseURL":"https://other.test","enabled":true}`, "preview", 400)
	call(alice, `{"kind":"group","slug":"dev","id":"other","enabled":true}`, "preview", 403)
	call(alice, `{"kind":"person","slug":"dev","id":"1","enabled":false}`, "preview", 409)
	call(alice, `{"kind":"environment","slug":"dev","displayName":"Dev","enabled":false}`, "preview", 409)
	p := call(alice, person, "preview", 200)
	call(alice, rule, p.PreviewID, 409)
	apply(rule)
	call(alice, person, p.PreviewID, 409)
	must(db.GroupSession(ctx, g, issuer, "bob", bob, "v1", expires, []string{"ops"}))
	call(bob, "", "", 403)
	if db.CanGovern(ctx, g, bob, "dev") {
		t.Fatal("group grant gave management rights")
	}
	apply(person)
	revokeRule := strings.Replace(rule, "true", "false", 1)
	apply(revokeRule)
	_, err = db.Session(ctx, bob)
	must(err)
	apply(rule)
	const workspace = "11111111-1111-1111-1111-111111111111"
	_, err = conn.Exec(ctx, "SET search_path TO "+schema+`;
 UPDATE environment SET enterprise_workspaces=true WHERE slug='dev';
 INSERT INTO workspace_grant SELECT principal_id,environment_id,scope FROM active_grant
 CROSS JOIN (VALUES ('`+workspace+`'), ('iam')) AS scopes(scope) WHERE principal_id=2`)
	must(err)
	dev, err := db.Target(ctx, bob, "dev")
	must(err)
	writes, err := NewWritePolicy("dev", "dev:consumer_groups,dev:iam")
	must(err)
	if !dev.Allows("iam") || writes.nativeIAMAccess(dev) {
		t.Fatal("global IAM scope")
	}
	dev.WorkspaceID = workspace
	if !writes.groupEnabled(dev) || !writes.nativeIAMAccess(dev) || dev.Allows("iam") {
		t.Fatal("missing direct workspace grant")
	}
	apply(strings.Replace(person, "true", "false", 1))
	dev, err = db.Target(ctx, bob, "dev")
	must(err)
	if dev.Allows("iam") {
		t.Fatal("group retained revoked IAM access")
	}
	dev.WorkspaceID = workspace
	if dev.Granted(workspace) || writes.groupEnabled(dev) || writes.nativeIAMAccess(dev) {
		t.Fatal("group retained revoked workspace access")
	}
	apply(revokeRule)
	if _, err = db.Session(ctx, bob); err != store.ErrUnauthorized {
		t.Fatal("last group grant revoked but session still active", err)
	}
	apply(person)
	if _, err = db.Session(ctx, bob); err != store.ErrUnauthorized {
		t.Fatal("old session revived", err)
	}
	const create = `{"kind":"environment","slug":"prod","displayName":"Prod","enabled":false}`
	apply(create)
	apply(`{"kind":"person","slug":"prod","id":"1","enabled":true}`)
	apply(strings.Replace(create, "false", "true", 1))
	prod, err := db.Target(ctx, alice, "prod")
	must(err)
	if !prod.IsProduction {
		t.Fatal("production flag")
	}
	proof := store.Proof{IDHash: alice, RequestMAC: bob, BeforeMAC: bob, KeyVersion: "test"}
	write := store.Write{TokenHash: alice, Slug: "prod", Revision: prod.Revision}
	_, err = db.SavePreview(ctx, write, proof)
	must(err)
	apply(create)
	if _, err = db.Target(ctx, alice, "prod"); err != store.ErrForbidden {
		t.Fatal("disabled environment")
	}

	apply(strings.Replace(create, "false", "true", 1))
	prod, err = db.Target(ctx, alice, "prod")
	must(err)
	write.Revision = prod.Revision
	if err = db.BeginWrite(ctx, write, &proof, store.Intent{RequestID: "stale", Action: "test", ResourceID: "test"}); err != store.ErrConflict {
		t.Fatal("preview revived", err)
	}
	apply(rule)
	bobGroup := bytes.Repeat([]byte{3}, 32)
	must(db.GroupSession(ctx, g, issuer, "bob", bobGroup, "v1", expires, []string{"ops"}))
	if _, err = db.Target(ctx, bobGroup, "prod"); err != store.ErrForbidden {
		t.Fatal("dev group gained production access", err)
	}
	must(db.CheckGroups(ctx, store.Governance{}))
	if _, err = db.Session(ctx, bobGroup); err != store.ErrUnauthorized {
		t.Fatal("group session survived governance shutdown", err)
	}
	_, err = db.Session(ctx, alice)
	must(err)
}
