package store

import (
	"bytes"
	"errors"
	"testing"
)

func testWorkspaceAudit(t *testing.T, s *Store, token []byte) {
	ctx := t.Context()
	const first = "11111111-1111-1111-1111-111111111111"
	const second = "22222222-2222-2222-2222-222222222222"
	_, err := s.db.Exec(ctx, `UPDATE environment SET enterprise_workspaces=true WHERE slug='prod';
 INSERT INTO workspace_grant SELECT principal_id,environment_id,scope FROM active_grant
 JOIN environment ON environment.id=environment_id CROSS JOIN (VALUES ('`+first+`'),('`+second+`')) v(scope) WHERE slug='prod'`)
	if err != nil {
		t.Fatal(err)
	}
	target, err := s.Target(ctx, token, "prod")
	if err != nil || !target.Granted(first) || target.Allows("ca_certificates") {
		t.Fatal("scope", err)
	}
	w := Write{TokenHash: token, Revision: target.Revision, Slug: "prod", Scope: Scope{WorkspaceID: first}}
	p := Proof{bytes.Repeat([]byte{3}, 32), token, token, "v1"}
	if _, err = s.SavePreview(ctx, w, p); err != nil {
		t.Fatal(err)
	}
	i := Intent{"scoped", "services.patch", "same"}
	w.WorkspaceID = second
	if err = s.BeginWrite(ctx, w, &p, i); !errors.Is(err, ErrConflict) {
		t.Fatal("cross-workspace confirmation", err)
	}
	w.WorkspaceID = first
	if err = s.BeginWrite(ctx, w, &p, i); err != nil {
		t.Fatal(err)
	}
	if err = s.RecordResult(ctx, i.RequestID, "unknown"); err != nil {
		t.Fatal(err)
	}
	w.WorkspaceID = ""
	if _, e := s.OwnAudit(ctx, w, AuditFilter{}); !errors.Is(e, ErrForbidden) {
		t.Fatal("missing global grant", e)
	}
	v := Resolution{"succeeded", "verified", "OPS-123"}
	kinds := []string{"services"}
	w.WorkspaceID = second
	if rows, e := s.OwnAudit(ctx, w, AuditFilter{}); e != nil || len(rows) != 0 {
		t.Fatal("cross-workspace query", rows, e)
	}
	if err = s.ResolveOwn(ctx, w, i.RequestID, v, kinds); !errors.Is(err, ErrOutcome) {
		t.Fatal("cross-workspace reconciliation", err)
	}
	w.WorkspaceID = first
	if err = s.ResolveOwn(ctx, w, i.RequestID, v, kinds); err != nil {
		t.Fatal(err)
	}
	rows, err := s.OwnAudit(ctx, w, AuditFilter{})
	if err != nil || len(rows) != 1 || rows[0].WorkspaceID == nil || *rows[0].WorkspaceID != first || rows[0].Reconciled == nil || *rows[0].Reconciled != v.Outcome || rows[0].Unresolved {
		t.Fatal(rows, err)
	}
	events, err := s.Audit(ctx, i.RequestID)
	if err != nil || len(events) != 3 || events[2].Scope != w.Scope || events[0].Scope != w.Scope || events[1].Scope != w.Scope {
		t.Fatal(events, err)
	}
}
