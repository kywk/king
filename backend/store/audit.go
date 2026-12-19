package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// A new deployment (including a write freeze or rollback) retires outstanding
// confirmations across all replicas. Sessions and historical events are untouched.
func (s *Store) RetirePreviews(ctx context.Context) error {
	_, err := s.db.Exec(ctx, "UPDATE preview SET used_at=clock_timestamp() WHERE used_at IS NULL")
	return err
}

type AuditFilter struct {
	RequestID  string
	Start, End *time.Time
	Before     int64
}

type AuditEntry struct {
	ID           int64      `json:"-"`
	RequestID    string     `json:"requestId"`
	PrincipalID  string     `json:"principalId"`
	WorkspaceID  *string    `json:"workspaceId"`
	Revision     int64      `json:"revision"`
	Action       string     `json:"action"`
	ResourceID   string     `json:"resourceId"`
	OccurredAt   time.Time  `json:"occurredAt"`
	Result       *string    `json:"result"`
	ResultAt     *time.Time `json:"resultAt"`
	Reconciled   *string    `json:"reconciled"`
	ReconciledAt *time.Time `json:"reconciledAt"`
	Reason       *string    `json:"reason"`
	EvidenceRef  *string    `json:"evidenceRef"`
	Unresolved   bool       `json:"unresolved"`
}

const AuditPageSize = 25

// A NULL workspace represents either OSS or an explicitly granted global resource.
func (w Write) authorizeAudit(ctx context.Context, tx pgx.Tx) (authorization, []string, error) {
	var target TargetAccess
	a, err := w.loadAuthorization(ctx, tx, &target)
	if err != nil {
		return a, nil, err
	}
	if !target.Enterprise || w.WorkspaceID != "" {
		if !target.Allows("") {
			return a, nil, ErrForbidden
		}
		return a, []string{""}, nil
	}
	var globals []string
	for _, kind := range []string{"workspaces", "ca_certificates"} {
		if target.Allows(kind) {
			globals = append(globals, kind)
		}
	}
	if len(globals) == 0 {
		return a, nil, ErrForbidden
	}
	return a, globals, nil
}

// Page by intent so later results never get separated from their request.
// Missing results are actionable only after the 15s write and both 2s result deadlines.
const auditFrom = ` FROM audit_event i
 LEFT JOIN audit_event r ON r.request_id=i.request_id AND r.phase='result' AND r.workspace_id IS NOT DISTINCT FROM i.workspace_id
 AND r.global_resource IS NOT DISTINCT FROM i.global_resource AND r.environment_id=i.environment_id AND r.principal_id=i.principal_id
 LEFT JOIN audit_event c ON c.request_id=i.request_id AND c.phase='reconciled' AND c.workspace_id IS NOT DISTINCT FROM i.workspace_id
 AND c.global_resource IS NOT DISTINCT FROM i.global_resource AND c.environment_id=i.environment_id AND c.principal_id=i.principal_id
 WHERE i.phase='intent' AND i.workspace_id IS NOT DISTINCT FROM NULLIF($8,'')::uuid
 AND coalesce(i.global_resource,'')=ANY($9::text[]) AND i.environment_id=$1 AND i.principal_id=$2`
const unresolved = `c.event_id IS NULL AND (r.outcome='unknown' OR
 (r.event_id IS NULL AND i.occurred_at < clock_timestamp()-interval '20 seconds'))`

func (s *Store) OwnAudit(ctx context.Context, w Write, f AuditFilter) (entries []AuditEntry, err error) {
	err = s.withPolicy(ctx, false, func(tx pgx.Tx) error {
		a, globals, e := w.authorizeAudit(ctx, tx)
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT i.event_id,i.request_id,i.principal_id::text,i.workspace_id::text,i.revision,i.action,i.resource_id,i.occurred_at,
 r.outcome,r.occurred_at,c.outcome,c.occurred_at,c.reason,c.evidence_ref, COALESCE(`+unresolved+`,false)`+auditFrom+`
 AND ($3='' OR i.request_id=$3) AND ($4::timestamptz IS NULL OR i.occurred_at >= $4)
 AND ($5::timestamptz IS NULL OR i.occurred_at < $5) AND ($6::bigint=0 OR i.event_id<$6)
 ORDER BY i.event_id DESC LIMIT $7`, a.environmentID, a.principalID, f.RequestID, f.Start, f.End, f.Before, AuditPageSize+1, w.WorkspaceID, globals)
		if e != nil {
			return e
		}
		entries, e = pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
		return e
	})
	return
}

type Resolution struct{ Outcome, Reason, EvidenceRef string }

func (s *Store) ResolveOwn(ctx context.Context, w Write, id string, v Resolution, kinds []string) error {
	return s.withPolicy(ctx, false, func(tx pgx.Tx) error {
		a, globals, err := w.authorizeAudit(ctx, tx)
		if err != nil {
			return err
		}
		// Serialize with RecordResult and legacy reconciliation, then take a fresh snapshot.
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(17002,hashtext($1))", id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO audit_event(request_id,principal_id,environment_id,revision,action,resource_id,phase,outcome,reason,evidence_ref,workspace_id,global_resource)
 SELECT i.request_id,i.principal_id,i.environment_id,i.revision,i.action,i.resource_id,'reconciled',$4,$5,$6,i.workspace_id,i.global_resource`+auditFrom+`
 AND i.request_id=$3 AND split_part(i.action,'.',1)=ANY($7::text[]) AND `+unresolved,
			a.environmentID, a.principalID, id, v.Outcome, v.Reason, v.EvidenceRef, kinds, w.WorkspaceID, globals)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrOutcome
		}
		return err
	})
}
