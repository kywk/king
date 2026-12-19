package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Governance is loaded only from deployment configuration. Managers must also
// hold a live direct grant in the environment hosting the management console.
type Governance struct {
	Issuer   string
	Managers []string
	Targets  map[string]ManagedTarget
}
type ManagedTarget struct {
	Target
	Production       *bool
	Subjects, Groups []string
}

func (g Governance) Validate(issuer string) error {
	if !validIssuer(issuer) || g.Issuer != issuer || len(g.Managers) == 0 || len(g.Targets) == 0 {
		return ErrManifest
	}
	for slug, t := range g.Targets {
		if _, _, ok := t.Endpoint(t.BaseURL, t.SecretRef); !ok || !slugPattern.MatchString(slug) || t.Production == nil {
			return ErrManifest
		}
		for _, list := range [][]string{g.Managers, t.Subjects, t.Groups} {
			seen := map[string]bool{}
			for _, name := range list {
				if !present(name) || seen[name] {
					return ErrManifest
				}
				seen[name] = true
			}
		}
	}
	return nil
}

const managerSQL = `SELECT EXISTS(SELECT FROM session s JOIN principal p ON p.id=s.principal_id
 JOIN active_grant a ON a.principal_id=p.id JOIN environment e ON e.id=a.environment_id
 WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp()
 AND e.slug=$2 AND p.issuer=$3 AND p.subject=ANY($4))`

func (s *Store) CanGovern(ctx context.Context, g Governance, hash []byte, slug string) bool {
	if _, ok := g.Targets[slug]; !ok {
		return false
	}
	var ok bool
	return s.db.QueryRow(ctx, managerSQL, hash, slug, g.Issuer, g.Managers).Scan(&ok) == nil && ok
}

// Retire sessions whose signed group snapshot exceeds the new deployment ceiling.
func (s *Store) CheckGroups(ctx context.Context, g Governance) error {
	allowed := map[string][]string{}
	for slug, t := range g.Targets {
		if len(t.Groups) > 0 {
			allowed[slug] = t.Groups
		}
	}
	_, err := s.db.Exec(ctx, `UPDATE session SET revoked_at=clock_timestamp()
 WHERE revoked_at IS NULL AND NOT (approved_groups <@ $1::jsonb)`, allowed)
	return err
}

func (s *Store) GroupSession(ctx context.Context, g Governance, issuer, subject string, hash []byte, ref string, expires time.Time, groups []string) error {
	if issuer != g.Issuer {
		return ErrForbidden
	}
	approved := map[string][]string{}
	for slug, t := range g.Targets {
		for _, name := range t.Groups {
			if slices.Contains(groups, name) {
				approved[slug] = append(approved[slug], name)
			}
		}
	}
	var allowed bool
	err := s.withPolicy(ctx, true, func(tx pgx.Tx) error {
		var pid int64
		err := tx.QueryRow(ctx, `SELECT id FROM principal WHERE issuer=$1 AND subject=$2 AND disabled_at IS NULL`, issuer, subject).Scan(&pid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE session SET revoked_at=clock_timestamp() WHERE principal_id=$1 AND revoked_at IS NULL AND approved_groups<>$2::jsonb`, pid, approved); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO session(principal_id,token_hash,csrf_secret_ref,expires_at,approved_groups)
 SELECT $1,$2,$3,$4,$5 WHERE $4::timestamptz>clock_timestamp() AND (
 EXISTS(SELECT FROM active_grant WHERE principal_id=$1) OR EXISTS(
 SELECT FROM king_group_rule r JOIN environment e ON e.id=r.environment_id
 WHERE e.enabled AND r.issuer=$6 AND ($5::jsonb -> e.slug) ? r.group_name))`, pid, hash, ref, expires, approved, issuer)
		allowed = tag.RowsAffected() == 1
		return err
	})
	if err == nil && !allowed {
		return ErrForbidden
	}
	return err
}

type Binding struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Granted bool   `json:"granted"`
}
type ManagedEnvironment struct {
	Environment
	Exists   bool      `json:"exists"`
	Enabled  bool      `json:"enabled"`
	Revision int64     `json:"revision"`
	People   []Binding `json:"people"`
	Groups   []Binding `json:"groups"`
}

func (g Governance) list(ctx context.Context, tx pgx.Tx) ([]ManagedEnvironment, error) {
	out := []ManagedEnvironment{}
	for slug, t := range g.Targets {
		e := ManagedEnvironment{Environment: Environment{Slug: slug, IsProduction: *t.Production}}
		var stored Target
		var prod bool
		err := tx.QueryRow(ctx, `SELECT display_name,enabled,revision,is_production,base_url,secret_ref,auth_type,header_name,connection_version FROM environment WHERE slug=$1`, slug).Scan(&e.DisplayName, &e.Enabled, &e.Revision, &prod, &stored.BaseURL, &stored.SecretRef, &stored.AuthType, &stored.HeaderName, &stored.ConnectionVersion)
		if err == nil {
			if prod != *t.Production || stored != t.Target {
				return nil, ErrConflict
			}
			e.Exists = true
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		rows, err := tx.Query(ctx, `SELECT p.id::text,p.display_name, EXISTS(
 SELECT FROM grant_binding b JOIN environment e ON e.id=b.environment_id WHERE e.slug=$1 AND b.principal_id=p.id AND b.revoked_at IS NULL)
 FROM principal p WHERE p.issuer=$2 AND p.subject=ANY($3) AND p.disabled_at IS NULL ORDER BY p.id`, slug, g.Issuer, t.Subjects)
		if err != nil {
			return nil, err
		}
		e.People, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Binding])
		if err != nil {
			return nil, err
		}
		rows, err = tx.Query(ctx, `SELECT name,name,EXISTS(
 SELECT FROM king_group_rule r JOIN environment e ON e.id=r.environment_id
 WHERE e.slug=$1 AND r.issuer=$2 AND r.group_name=name)
 FROM unnest($3::text[]) AS names(name) ORDER BY name`, slug, g.Issuer, t.Groups)
		if err != nil {
			return nil, err
		}
		e.Groups, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Binding])
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

type GovernanceChange struct {
	Slug        string `json:"slug"`
	Kind        string `json:"kind"`
	ID          string `json:"id,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Enabled     *bool  `json:"enabled"`
}
type GovernanceResult struct {
	Data      []ManagedEnvironment `json:"data,omitempty"`
	Diff      *GovernanceChange    `json:"diff,omitempty"`
	ExpiresAt *time.Time           `json:"expiresAt,omitempty"`
	PreviewID string               `json:"previewId,omitempty"`
	RequestID string               `json:"requestId,omitempty"`
}

func (g Governance) change(ctx context.Context, tx pgx.Tx, e ManagedEnvironment, c GovernanceChange) error {
	if c.Enabled == nil {
		return ErrManifest
	}
	on := *c.Enabled
	t := g.Targets[e.Slug]
	if c.Kind == "environment" {
		if c.ID != "" || !present(c.DisplayName) || len(c.DisplayName) > 128 || e.Exists && e.Enabled == on && e.DisplayName == c.DisplayName {
			return ErrManifest
		}
		_, err := tx.Exec(ctx, `INSERT INTO environment AS e(slug,display_name,enabled,is_production,base_url,secret_ref,auth_type,header_name,connection_version)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(slug) DO UPDATE SET display_name=$2,enabled=$3,revision=e.revision+1`, c.Slug, c.DisplayName, on, *t.Production, t.BaseURL, t.SecretRef, t.AuthType, t.HeaderName, t.ConnectionVersion)
		return err
	}
	if !e.Exists || c.DisplayName != "" {
		return ErrManifest
	}
	bindings := e.People
	if c.Kind == "group" {
		bindings = e.Groups
	} else if c.Kind != "person" {
		return ErrManifest
	}
	if !slices.ContainsFunc(bindings, func(b Binding) bool { return b.ID == c.ID && b.Granted != on }) {
		return ErrForbidden
	}
	if c.Kind == "person" {
		pid, err := strconv.ParseInt(c.ID, 10, 64)
		if err != nil {
			return ErrManifest
		}
		_, err = tx.Exec(ctx, `INSERT INTO grant_binding(principal_id,environment_id,role,revoked_at)
 SELECT $1,id,'Administrator',CASE WHEN $3 THEN NULL ELSE now() END FROM environment WHERE slug=$2
 ON CONFLICT(principal_id,environment_id) DO UPDATE SET revoked_at=excluded.revoked_at`, pid, c.Slug, on)
		return err
	}
	sql := `DELETE FROM king_group_rule WHERE issuer=$1 AND group_name=$2 AND environment_id=(SELECT id FROM environment WHERE slug=$3)`
	if on {
		sql = `INSERT INTO king_group_rule(issuer,group_name,environment_id) SELECT $1,$2,id FROM environment WHERE slug=$3`
	}
	_, err := tx.Exec(ctx, sql, g.Issuer, c.ID, c.Slug)
	return err
}

// Govern serializes the preview check, policy mutation, revocation and both
// audit phases with imports. A savepoint runs the identical checks for previews.
func (s *Store) Govern(ctx context.Context, g Governance, w Write, c *GovernanceChange, key []byte, id, requestID string, preview bool) (result GovernanceResult, err error) {
	err = s.withPolicy(ctx, c != nil, func(tx pgx.Tx) error {
		// Governance is environment-wide. The direct manager check below
		// authorizes it independently of Kong workspace resource grants.
		if w.Scope != (Scope{}) {
			return ErrForbidden
		}
		a, err := w.loadAuthorization(ctx, tx, &TargetAccess{})
		if err != nil {
			return err
		}
		var manager bool
		if err = tx.QueryRow(ctx, managerSQL, w.TokenHash, w.Slug, g.Issuer, g.Managers).Scan(&manager); err != nil {
			return err
		}
		if _, ok := g.Targets[w.Slug]; !ok || !manager {
			return ErrForbidden
		}
		data, err := g.list(ctx, tx)
		if err != nil {
			return err
		}
		if c == nil {
			result.Data = data
			return nil
		}
		idx := slices.IndexFunc(data, func(e ManagedEnvironment) bool { return e.Slug == c.Slug })
		if idx < 0 {
			return ErrForbidden
		}
		if id == "" || len(key) == 0 {
			return ErrConflict
		}
		mac := func(domain string, v ...any) []byte {
			h := hmac.New(sha256.New, key)
			h.Write([]byte("king.governance.v1." + domain))
			_ = json.NewEncoder(h).Encode(v)
			return h.Sum(nil)
		}
		proof := Proof{IDHash: mac("id", id), RequestMAC: mac("request", w, g, c), BeforeMAC: mac("before", data), KeyVersion: "governance-v1"}
		if preview {
			if _, err = tx.Exec(ctx, "SAVEPOINT simulate"); err != nil {
				return err
			}
		} else if err = proof.consume(ctx, tx, a, w); err != nil {
			return err
		}
		if err = g.change(ctx, tx, data[idx], *c); err != nil {
			return err
		}
		// Keep a direct recovery path even when the identity provider returns no groups.
		var safe bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM active_grant a JOIN principal p ON p.id=a.principal_id JOIN environment e ON e.id=a.environment_id
 WHERE p.issuer=$1 AND p.subject=ANY($2) AND e.slug=ANY($3))
 AND NOT EXISTS(SELECT FROM environment e WHERE e.slug=$4 AND e.enabled AND NOT EXISTS(
 SELECT FROM active_grant a JOIN principal p ON p.id=a.principal_id WHERE a.environment_id=e.id AND p.issuer=$1))`, g.Issuer, g.Managers, managedSlugs(data), c.Slug).Scan(&safe)
		if err != nil {
			return err
		}
		if !safe {
			return ErrNoAdmin
		}
		if preview {
			if _, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT simulate"); err != nil {
				return err
			}
			result.Diff = c
			result.PreviewID = id
			expiry, err := proof.save(ctx, tx, a, w)
			result.ExpiresAt = &expiry
			return err
		}
		if c.Kind != "environment" {
			if _, err = tx.Exec(ctx, "UPDATE environment SET revision=revision+1 WHERE slug=$1", c.Slug); err != nil {
				return err
			}
		}
		err = retireUnauthorized(ctx, tx)
		if err != nil {
			return err
		}
		action := "king." + c.Kind + ".disable"
		if *c.Enabled {
			action = "king." + c.Kind + ".enable"
		}
		resource := c.Slug
		if c.ID != "" {
			resource += "." + hex.EncodeToString(mac("binding", g.Issuer, c.Kind, c.ID)[:12])
		}
		result.RequestID = requestID
		_, err = tx.Exec(ctx, `INSERT INTO audit_event(request_id,principal_id,environment_id,revision,action,resource_id,phase,outcome)
 VALUES($1,$2,$3,$4,$5,$6,'intent','pending'),($1,$2,$3,$4,$5,$6,'result','succeeded')`, requestID, a.principalID, a.environmentID, w.Revision, action, resource)
		return err
	})
	return
}

func managedSlugs(data []ManagedEnvironment) []string {
	slugs := make([]string, len(data))
	for i, e := range data {
		slugs[i] = e.Slug
	}
	return slugs
}

// Both CLI imports and console changes must evaluate combined access. A
// governance preview may cover a different slug from its hosting environment.
func retireUnauthorized(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `UPDATE session s SET revoked_at=clock_timestamp() WHERE revoked_at IS NULL AND NOT EXISTS(SELECT FROM session_grant WHERE session_id=s.id);
 DELETE FROM preview v USING session s WHERE s.id=v.session_id AND v.used_at IS NULL AND
 (v.key_version='governance-v1' OR s.revoked_at IS NOT NULL OR NOT EXISTS(SELECT FROM session_grant a JOIN environment e ON e.id=a.environment_id WHERE a.session_id=s.id AND e.id=v.environment_id AND e.revision=v.revision))`)
	return err
}
