package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type Manifest struct {
	Version      int64
	Environments []EnvironmentSpec
	Principals   []PrincipalSpec
	Grants       []GrantSpec
}
type EnvironmentSpec struct {
	Slug, DisplayName, BaseURL, SecretRef string
	IsProduction, Enabled                 *bool
	Connection
}
type PrincipalSpec struct {
	Subject, DisplayName string
	Disabled             *bool
}
type GrantSpec struct {
	Subject, Slug, Role string
	Revoked             *bool
}
type Target struct {
	BaseURL, SecretRef string
	Connection
}
type Policy struct {
	Issuer  string
	Targets map[string]Target
}
type ImportOptions struct {
	Policy                   Policy
	HasSecret                func(string) bool
	Actor                    string
	Apply, ApproveProduction bool
}

var (
	slugPattern   = regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$")
	secretPattern = regexp.MustCompile("^KING_SECRET_[A-Z0-9_]+$")
	ErrManifest   = errors.New("invalid management manifest or policy")
	ErrVersion    = errors.New("conflicting or stale import version")
	ErrNoAdmin    = errors.New("at least one active administrator required")
	ErrReview     = errors.New("production flag change requires review")
)

// DecodeConfig rejects ambiguous duplicate keys (including case aliases), nulls and trailing data.
func DecodeConfig(data []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if !utf8.Valid(data) || checkValue(d) != nil {
		return ErrManifest
	}
	if _, err := d.Token(); err != io.EOF {
		return ErrManifest
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil {
		return ErrManifest
	}
	return nil
}
func checkValue(d *json.Decoder) error {
	v, err := d.Token()
	if err != nil || v == nil {
		return ErrManifest
	}
	delim, ok := v.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			k, err := d.Token()
			key, ok := k.(string)
			key = strings.ToLower(key)
			if err != nil || !ok || seen[key] {
				return ErrManifest
			}
			seen[key] = true
		}
		if err := checkValue(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
func validIssuer(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(raw, "?#")
}
func present(v string) bool { return strings.TrimSpace(v) != "" && !strings.ContainsRune(v, 0) }

func (m Manifest) validate(o ImportOptions) error {
	if m.Version < 1 || !validIssuer(o.Policy.Issuer) || o.HasSecret == nil || !present(o.Actor) || len(m.Environments)+len(m.Principals)+len(m.Grants) == 0 {
		return ErrManifest
	}
	slugs, subjects, bindings := map[string]bool{}, map[string]bool{}, map[[2]string]bool{}
	for i, e := range m.Environments {
		if slugs[e.Slug] || !slugPattern.MatchString(e.Slug) || !present(e.DisplayName) || e.IsProduction == nil || e.Enabled == nil ||
			!(Target{e.BaseURL, e.SecretRef, e.Connection}).approved(e.Slug, o) {
			return fmt.Errorf("environment %d: %w", i, ErrManifest)
		}
		slugs[e.Slug] = true
	}
	for i, p := range m.Principals {
		if subjects[p.Subject] || !present(p.Subject) || !present(p.DisplayName) || p.Disabled == nil {
			return fmt.Errorf("principal %d: %w", i, ErrManifest)
		}
		subjects[p.Subject] = true
	}
	for i, g := range m.Grants {
		k := [2]string{g.Subject, g.Slug}
		if bindings[k] || !present(g.Subject) || !slugPattern.MatchString(g.Slug) || g.Role != "Administrator" || g.Revoked == nil {
			return fmt.Errorf("grant %d: %w", i, ErrManifest)
		}
		bindings[k] = true
	}
	return nil
}

var dryRun = errors.New("rollback validated changes")

// Import returns a redacted diff. Validate and preview exercise the same transaction as apply.
func (s *Store) Import(ctx context.Context, m Manifest, o ImportOptions) ([]string, error) {
	if err := m.validate(o); err != nil {
		return nil, err
	}
	body, err := json.Marshal(struct {
		Issuer string
		Manifest
	}{o.Policy.Issuer, m})
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(body)
	changes := []string{}
	err = s.withPolicy(ctx, true, func(tx pgx.Tx) error {
		var last int64
		var same bool
		err := tx.QueryRow(ctx, "SELECT version,digest=$1 FROM import_history ORDER BY version DESC LIMIT 1", digest[:]).Scan(&last, &same)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if m.Version == last && same {
			return validateEnabledTargets(ctx, tx, o)
		}
		if m.Version != last+1 {
			return ErrVersion
		}
		issuer := o.Policy.Issuer
		if err := m.syncEnvironments(ctx, tx, o, &changes); err != nil {
			return err
		}
		if err := m.syncAccess(ctx, tx, issuer, &changes); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM active_grant a JOIN principal p ON p.id=a.principal_id WHERE p.issuer=$1)`, issuer).Scan(&active); err != nil {
			return err
		}
		if !active {
			return ErrNoAdmin
		}
		if !o.Apply {
			return dryRun
		}
		_, err = tx.Exec(ctx, `UPDATE session s SET revoked_at=clock_timestamp() WHERE revoked_at IS NULL AND
 NOT EXISTS(SELECT FROM active_grant WHERE principal_id=s.principal_id);
 DELETE FROM preview v USING session s WHERE s.id=v.session_id AND v.used_at IS NULL AND
 NOT EXISTS(SELECT FROM active_grant a JOIN environment e ON e.id=a.environment_id
 WHERE a.principal_id=s.principal_id AND a.environment_id=v.environment_id AND e.revision=v.revision)`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO import_history(version,digest,actor,changes) VALUES($1,$2,$3,$4)", m.Version, digest[:], o.Actor, changes)
		return err
	})
	if err != nil && !errors.Is(err, dryRun) {
		return nil, err
	}
	return changes, nil
}

func (m Manifest) syncEnvironments(ctx context.Context, tx pgx.Tx, o ImportOptions, changes *[]string) error {
	for _, e := range m.Environments {
		var old EnvironmentSpec
		err := tx.QueryRow(ctx, "SELECT display_name,base_url,secret_ref,is_production,enabled,auth_type,header_name,connection_version FROM environment WHERE slug=$1", e.Slug).Scan(&old.DisplayName, &old.BaseURL, &old.SecretRef, &old.IsProduction, &old.Enabled, &old.AuthType, &old.HeaderName, &old.ConnectionVersion)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			*changes = append(*changes, fmt.Sprintf("%s create production=%t enabled=%t", e.Slug, *e.IsProduction, *e.Enabled))
		case err != nil:
			return err
		default:
			fields := []string{}
			if old.DisplayName != e.DisplayName {
				fields = append(fields, "displayName")
			}
			if old.BaseURL != e.BaseURL {
				fields = append(fields, "baseURL")
			}
			if old.SecretRef != e.SecretRef {
				fields = append(fields, "secretRef")
			}
			if e.ConnectionVersion < old.ConnectionVersion {
				return ErrVersion
			}
			if old.Connection != e.Connection {
				fields = append(fields, "connection")
			}
			if *old.Enabled != *e.Enabled {
				fields = append(fields, fmt.Sprintf("enabled=%t", *e.Enabled))
			}
			if *old.IsProduction != *e.IsProduction {
				fields = append(fields, fmt.Sprintf("production=%t review required", *e.IsProduction))
				if o.Apply && !o.ApproveProduction {
					return ErrReview
				}
			}
			if len(fields) == 0 {
				continue
			}
			*changes = append(*changes, e.Slug+" update "+strings.Join(fields, ", "))
		}
		_, err = tx.Exec(ctx, `INSERT INTO environment AS e(slug,display_name,base_url,secret_ref,is_production,enabled,auth_type,header_name,connection_version)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(slug) DO UPDATE SET
 display_name=$2,base_url=$3,secret_ref=$4,is_production=$5,enabled=$6,auth_type=$7,header_name=$8,connection_version=$9,revision=e.revision+1`, e.Slug, e.DisplayName, e.BaseURL, e.SecretRef, *e.IsProduction, *e.Enabled, e.AuthType, e.HeaderName, e.ConnectionVersion)
		if err != nil {
			return err
		}
	}

	return validateEnabledTargets(ctx, tx, o)
}

// Recheck even for grant-only patches and idempotent imports.
func validateEnabledTargets(ctx context.Context, tx pgx.Tx, o ImportOptions) error {
	rows, err := tx.Query(ctx, "SELECT slug,base_url,secret_ref,auth_type,header_name,connection_version FROM environment WHERE enabled")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		var target Target
		if err := rows.Scan(&slug, &target.BaseURL, &target.SecretRef, &target.AuthType, &target.HeaderName, &target.ConnectionVersion); err != nil {
			return err
		}
		if !target.approved(slug, o) {
			return ErrManifest
		}
	}
	return rows.Err()
}

func (m Manifest) syncAccess(ctx context.Context, tx pgx.Tx, issuer string, changes *[]string) error {
	for i, p := range m.Principals {
		tag, err := tx.Exec(ctx, `INSERT INTO principal AS p(issuer,subject,display_name,disabled_at)
 VALUES($1,$2,$3,CASE WHEN $4 THEN now() END)
 ON CONFLICT(issuer,subject) DO UPDATE SET display_name=$3,disabled_at=CASE WHEN $4 THEN coalesce(p.disabled_at,now()) END
 WHERE p.display_name<>$3 OR (p.disabled_at IS NOT NULL)<>$4`, issuer, p.Subject, p.DisplayName, *p.Disabled)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			*changes = append(*changes, fmt.Sprintf("principal[%d] disabled=%t", i, *p.Disabled))
		}
	}
	for i, g := range m.Grants {
		var pid, eid int64
		err := tx.QueryRow(ctx, `SELECT p.id,e.id FROM principal p CROSS JOIN environment e
 WHERE p.issuer=$1 AND p.subject=$2 AND e.slug=$3`, issuer, g.Subject, g.Slug).Scan(&pid, &eid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrManifest
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO grant_binding AS g(principal_id,environment_id,role,revoked_at)
 VALUES($1,$2,$3,CASE WHEN $4 THEN now() END)
 ON CONFLICT(principal_id,environment_id) DO UPDATE SET revoked_at=excluded.revoked_at
 WHERE (g.revoked_at IS NOT NULL)<>$4`, pid, eid, g.Role, *g.Revoked)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			*changes = append(*changes, fmt.Sprintf("grant[%d] %s revoked=%t", i, g.Slug, *g.Revoked))
		}
	}

	return nil
}
