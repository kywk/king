package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

func (p Proof) save(ctx context.Context, tx pgx.Tx, a authorization, revision int64) (time.Time, error) {
	var expiry time.Time
	err := tx.QueryRow(ctx, `INSERT INTO preview(id_hash,session_id,environment_id,revision,key_version,request_mac,before_mac)
 VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING expires_at`, p.IDHash, a.sessionID, a.environmentID, revision, p.KeyVersion, p.RequestMAC, p.BeforeMAC).Scan(&expiry)
	return expiry, err
}

func (p Proof) consume(ctx context.Context, tx pgx.Tx, a authorization, revision int64) error {
	tag, err := tx.Exec(ctx, `UPDATE preview SET used_at=clock_timestamp()
 WHERE id_hash=$1 AND session_id=$2 AND environment_id=$3 AND revision=$4
 AND key_version=$5 AND request_mac=$6 AND before_mac=$7 AND used_at IS NULL AND expires_at>clock_timestamp()`,
		p.IDHash, a.sessionID, a.environmentID, revision, p.KeyVersion, p.RequestMAC, p.BeforeMAC)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrConflict
	}
	return nil
}
