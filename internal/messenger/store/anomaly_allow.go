package store

import (
	"context"
	"database/sql"
	"errors"
)

// AnomalyAllow is an organization's list of the addresses and networks
// (the Web API's audit anomaly allow list) its anomaly events leave out, as
// JSON ({"trusted_cidr": […], "trusted_asns": […]}), "" for none set.
func (store *Store) AnomalyAllow(ctx context.Context, org string) (string, error) {
	var said string
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(json_extract(settings, '$.anomaly_allow'), '') FROM organizations WHERE id = ?`, org).Scan(&said)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return said, err
}

// SetAnomalyAllow keeps an organization's allow list in place of the one it had.
func (w *Writer) SetAnomalyAllow(org, list string) error {
	_, err := w.exec(`UPDATE organizations SET settings = json_set(settings, '$.anomaly_allow', json(?)) WHERE id = ?`, list, org)
	return err
}
