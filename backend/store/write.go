package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrConflict = errors.New("stale target or invalid preview")
	ErrOutcome  = errors.New("invalid audit transition")
)

type Proof struct {
	IDHash, RequestMAC, BeforeMAC []byte
	KeyVersion                    string
}

type Write struct {
	Scope
	TokenHash      []byte
	Slug           string
	Revision       int64
	RequirePreview bool
}

type authorization struct {
	sessionID, principalID, environmentID int64
	production                            bool
}

func (w Write) authorize(ctx context.Context, tx pgx.Tx) (authorization, error) {
	var target TargetAccess
	a, err := w.loadAuthorization(ctx, tx, &target)
	if err == nil && (!target.Allows(w.GlobalResource) || target.WriteScope(w.GlobalResource) != w.Scope) {
		return a, ErrForbidden
	}
	return a, err
}

func (w Write) loadAuthorization(ctx context.Context, tx pgx.Tx, target *TargetAccess) (authorization, error) {
	var a authorization
	var rev int64
	err := tx.QueryRow(ctx, `SELECT s.id,s.principal_id,e.id,e.is_production,e.revision`+scopeColumns+accessFrom+
		"AND e.slug=$2 FOR UPDATE OF s", w.TokenHash, w.Slug).Scan(&a.sessionID, &a.principalID, &a.environmentID, &a.production, &rev, &target.Enterprise, &target.Grants)
	target.WorkspaceID = w.WorkspaceID
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrForbidden
	}
	if err == nil && rev != w.Revision {
		return a, ErrConflict
	}
	return a, err
}

func (s *Store) SavePreview(ctx context.Context, w Write, p Proof) (time.Time, error) {
	var expiry time.Time
	err := s.withPolicy(ctx, false, func(tx pgx.Tx) error {
		a, err := w.authorize(ctx, tx)
		if err != nil {
			return err
		}
		if !a.production && !w.RequirePreview {
			return ErrConflict
		}
		return tx.QueryRow(ctx, `INSERT INTO preview(id_hash,session_id,environment_id,revision,key_version,request_mac,before_mac,workspace_id,global_resource)
 VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,'')::uuid,NULLIF($9,'')) RETURNING expires_at`, p.IDHash, a.sessionID, a.environmentID, w.Revision, p.KeyVersion, p.RequestMAC, p.BeforeMAC, w.WorkspaceID, w.GlobalResource).Scan(&expiry)
	})
	return expiry, err
}

type Intent struct{ RequestID, Action, ResourceID string }

// BeginWrite must commit before contacting the Gateway. Proof contains recomputed MACs.
func (s *Store) BeginWrite(ctx context.Context, w Write, p *Proof, i Intent) error {
	return s.withPolicy(ctx, false, func(tx pgx.Tx) error {
		a, err := w.authorize(ctx, tx)
		if err != nil {
			return err
		}
		if (a.production || w.RequirePreview) != (p != nil) {
			return ErrConflict
		}
		if p != nil {
			tag, err := tx.Exec(ctx, `UPDATE preview SET used_at=clock_timestamp()
 WHERE id_hash=$1 AND session_id=$2 AND environment_id=$3 AND revision=$4
 AND workspace_id IS NOT DISTINCT FROM NULLIF($8,'')::uuid AND global_resource IS NOT DISTINCT FROM NULLIF($9,'')
 AND key_version=$5 AND request_mac=$6 AND before_mac=$7 AND used_at IS NULL AND expires_at>clock_timestamp()`,
				p.IDHash, a.sessionID, a.environmentID, w.Revision, p.KeyVersion, p.RequestMAC, p.BeforeMAC, w.WorkspaceID, w.GlobalResource)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return ErrConflict
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_event(request_id,principal_id,environment_id,revision,action,resource_id,phase,outcome,workspace_id,global_resource)
 VALUES($1,$2,$3,$4,$5,$6,'intent','pending',NULLIF($7,'')::uuid,NULLIF($8,''))`, i.RequestID, a.principalID, a.environmentID, w.Revision, i.Action, i.ResourceID, w.WorkspaceID, w.GlobalResource)
		return err
	})
}

func (s *Store) RecordResult(ctx context.Context, requestID, outcome string) error {
	return s.appendOutcome(ctx, requestID, "result", outcome)
}
func (s *Store) Reconcile(ctx context.Context, requestID, outcome string) error {
	return s.appendOutcome(ctx, requestID, "reconciled", outcome)
}
func (s *Store) appendOutcome(ctx context.Context, id, phase, outcome string) error {
	if outcome != "failed" && outcome != "succeeded" && !(phase == "result" && outcome == "unknown") {
		return ErrOutcome
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(17002,hashtext($1))", id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO audit_event(request_id,principal_id,environment_id,revision,action,resource_id,phase,outcome,workspace_id,global_resource)
 SELECT request_id,principal_id,environment_id,revision,action,resource_id,$2,$3,workspace_id,global_resource
 FROM audit_event WHERE request_id=$1 AND phase='intent'
 AND NOT EXISTS(SELECT FROM audit_event WHERE request_id=$1 AND phase<>'intent'
 AND ($2='result' OR outcome<>'unknown'))`, id, phase, outcome)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrOutcome
		}
		return err
	})
}

type Event struct {
	Scope
	EventID                              int64
	RequestID                            string
	PrincipalID, EnvironmentID, Revision int64
	Action, ResourceID, Phase, Outcome   string
	OccurredAt                           time.Time
}

const events = `SELECT coalesce(workspace_id::text,''),coalesce(global_resource,''),event_id,request_id,principal_id,environment_id,revision,action,resource_id,phase,outcome,occurred_at FROM audit_event `

func (s *Store) queryEvents(ctx context.Context, filter string, args ...any) ([]Event, error) {
	rows, err := s.db.Query(ctx, events+filter+" ORDER BY occurred_at,event_id", args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}
func (s *Store) Audit(ctx context.Context, id string) ([]Event, error) {
	return s.queryEvents(ctx, "WHERE request_id=$1", id)
}
func (s *Store) EnvironmentAudit(ctx context.Context, id int64, start, end time.Time) ([]Event, error) {
	return s.queryEvents(ctx, "WHERE environment_id=$1 AND occurred_at>=$2 AND occurred_at<$3", id, start, end)
}
func (s *Store) Unresolved(ctx context.Context, age time.Duration) ([]Event, error) {
	return s.queryEvents(ctx, `i WHERE i.phase='intent' AND i.occurred_at<clock_timestamp()-$1::interval
 AND NOT EXISTS(SELECT FROM audit_event e WHERE e.request_id=i.request_id AND e.outcome IN ('succeeded','failed'))`, age)
}

// WithResourceLock uses a dedicated, non-pooled session so a lock never returns to the pool.
// The caller must honor the deadline in every operation, including upstream I/O.
func (s *Store) WithResourceLock(ctx context.Context, key string, fn func(context.Context) error) error {
	if _, ok := ctx.Deadline(); !ok || !present(key) {
		return errors.New("resource key and deadline required")
	}
	conn, err := pgx.ConnectConfig(ctx, s.db.Config().ConnConfig)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(ctx, "SELECT pg_advisory_lock(17003,hashtext($1))", key); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return fn(ctx)
}
