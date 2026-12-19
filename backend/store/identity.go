package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrUnauthorized = errors.New("invalid or expired session")
	ErrForbidden    = errors.New("administrator grant required")
	ErrLogin        = errors.New("invalid login transaction")
	ErrPageSize     = errors.New("invalid page size")
)

type Login struct {
	StateHash, BrowserBinding, NonceHash, ProtectedVerifier []byte
	ReturnPath                                              string
	ExpiresAt                                               time.Time
}

func (s *Store) SaveLogin(ctx context.Context, l Login) error {
	tag, err := s.db.Exec(ctx, `INSERT INTO login_transaction(state_hash,browser_binding,nonce_hash,protected_verifier,return_path,expires_at)
 SELECT $1,$2,$3,$4,$5,$6 WHERE $6::timestamptz>clock_timestamp()`, l.StateHash, l.BrowserBinding, l.NonceHash, l.ProtectedVerifier, l.ReturnPath, l.ExpiresAt)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrLogin
	}
	return err
}
func (s *Store) TakeLogin(ctx context.Context, stateHash, binding []byte) (Login, error) {
	var l Login
	var valid bool
	err := s.db.QueryRow(ctx, `DELETE FROM login_transaction WHERE state_hash=$1 AND browser_binding=$2
 RETURNING nonce_hash,protected_verifier,return_path,expires_at,expires_at>clock_timestamp()`, stateHash, binding).Scan(&l.NonceHash, &l.ProtectedVerifier, &l.ReturnPath, &l.ExpiresAt, &valid)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !valid {
		return Login{}, ErrLogin
	}
	return l, err
}

type Session struct {
	ID, PrincipalID            int64
	DisplayName, CSRFSecretRef string
	PageSize                   int
	ExpiresAt                  time.Time
}

func (s *Store) CreateSession(ctx context.Context, issuer, subject string, tokenHash []byte, csrfRef string, expires time.Time) error {
	return s.withPolicy(ctx, false, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO session(principal_id,token_hash,csrf_secret_ref,expires_at)
 SELECT p.id,$3,$4,$5 FROM principal p WHERE p.issuer=$1 AND p.subject=$2 AND $5::timestamptz>clock_timestamp()
 AND EXISTS(SELECT FROM active_grant WHERE principal_id=p.id)`, issuer, subject, tokenHash, csrfRef, expires)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrForbidden
		}
		return err
	})
}

func (s *Store) Session(ctx context.Context, tokenHash []byte) (Session, error) {
	var v Session
	err := s.db.QueryRow(ctx, `UPDATE session s SET last_seen=clock_timestamp()
 FROM principal p LEFT JOIN preference pref ON pref.principal_id=p.id
 WHERE s.principal_id=p.id AND s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp()
 AND EXISTS(SELECT FROM active_grant WHERE principal_id=p.id)
 RETURNING s.id,p.id,p.display_name,s.csrf_secret_ref,coalesce(pref.page_size,25),s.expires_at`, tokenHash).Scan(&v.ID, &v.PrincipalID, &v.DisplayName, &v.CSRFSecretRef, &v.PageSize, &v.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthorized
	}
	return v, err
}

func (s *Store) Logout(ctx context.Context, tokenHash []byte) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, "UPDATE session SET revoked_at=clock_timestamp() WHERE token_hash=$1 AND revoked_at IS NULL RETURNING id", tokenHash).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM preview WHERE session_id=$1 AND used_at IS NULL", id)
		return err
	})
}

const accessFrom = ` FROM session s JOIN active_grant a ON a.principal_id=s.principal_id
 JOIN environment e ON e.id=a.environment_id
 WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp() `

func (s *Store) SetPageSize(ctx context.Context, tokenHash []byte, size int) error {
	switch size {
	case 10, 25, 50, 100:
	default:
		return ErrPageSize
	}
	return s.withPolicy(ctx, false, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO preference(principal_id,page_size) SELECT s.principal_id,$2`+accessFrom+`
 LIMIT 1 FOR UPDATE OF s ON CONFLICT(principal_id) DO UPDATE SET page_size=excluded.page_size`, tokenHash, size)
		if err == nil && tag.RowsAffected() != 1 {
			return ErrUnauthorized
		}
		return err
	})
}

type Environment struct {
	Enterprise   bool   `json:"enterpriseWorkspaces,omitempty"`
	Slug         string `json:"slug"`
	DisplayName  string `json:"displayName"`
	IsProduction bool   `json:"isProduction"`
}
type TargetAccess struct {
	Grants, WorkspaceID string `json:"-"`
	Environment
	ID, Revision       int64 `json:"-"`
	Connection         `json:"-"`
	BaseURL, SecretRef string `json:"-"`
}

func (s *Store) Environments(ctx context.Context, tokenHash []byte) ([]Environment, error) {
	rows, err := s.db.Query(ctx, "SELECT e.enterprise_workspaces,e.slug,e.display_name,e.is_production"+accessFrom+"ORDER BY e.slug", tokenHash)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Environment])
}

func (s *Store) Target(ctx context.Context, tokenHash []byte, slug string) (TargetAccess, error) {
	var t TargetAccess
	err := s.db.QueryRow(ctx, "SELECT e.slug,e.display_name,e.is_production,e.id,e.revision,e.base_url,e.secret_ref,e.auth_type,e.header_name,e.connection_version"+scopeColumns+accessFrom+"AND e.slug=$2", tokenHash, slug).Scan(&t.Slug, &t.DisplayName, &t.IsProduction, &t.ID, &t.Revision, &t.BaseURL, &t.SecretRef, &t.AuthType, &t.HeaderName, &t.ConnectionVersion, &t.Enterprise, &t.Grants)
	if errors.Is(err, pgx.ErrNoRows) {
		return TargetAccess{}, ErrForbidden
	}
	return t, err
}

func (s *Store) CleanupExpired(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `DELETE FROM login_transaction WHERE expires_at<=clock_timestamp();
 DELETE FROM preview WHERE expires_at<=clock_timestamp()`)
	return err
}
