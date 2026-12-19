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
	if err = s.RecordResult(ctx, i.RequestID, "succeeded"); err != nil {
		t.Fatal(err)
	}
	events, err := s.Audit(ctx, i.RequestID)
	if err != nil || len(events) != 2 || events[0].Scope != w.Scope || events[1].Scope != w.Scope {
		t.Fatal(events, err)
	}
}
