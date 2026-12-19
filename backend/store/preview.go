package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

func (p Proof) save(ctx context.Context, tx pgx.Tx, a authorization, w Write) (time.Time, error) {
	var expiry time.Time
	err := tx.QueryRow(ctx, `INSERT INTO preview(id_hash,session_id,environment_id,revision,key_version,request_mac,before_mac,workspace_id,global_resource)
 VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,'')::uuid,NULLIF($9,'')) RETURNING expires_at`, p.IDHash, a.sessionID, a.environmentID, w.Revision, p.KeyVersion, p.RequestMAC, p.BeforeMAC, w.WorkspaceID, w.GlobalResource).Scan(&expiry)
	return expiry, err
}

func (p Proof) consume(ctx context.Context, tx pgx.Tx, a authorization, w Write) error {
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
	return nil
}
