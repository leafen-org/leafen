package store

import "time"

// DeleteApp lets go of an app: its installations end and its tokens with
// them, what it wrote staying as it was.
func (w *Writer) DeleteApp(id string, at time.Time) error {
	if _, err := w.exec(`UPDATE apps SET deleted_at = ? WHERE id = ?`, at.Unix(), id); err != nil {
		return err
	}
	// Its bots stay in the lists of people, deleted, as Slack's do.
	if _, err := w.exec(`UPDATE users SET deactivated_at = ifnull(deactivated_at, ?)
		WHERE pk IN (SELECT bot_user FROM app_installations WHERE app = ? AND bot_user IS NOT NULL)`, at.Unix(), id); err != nil {
		return err
	}
	rows, err := w.tx.QueryContext(w.ctx, `SELECT id FROM app_installations WHERE app = ? AND uninstalled_at IS NULL`, id)
	if err != nil {
		return err
	}
	installations := []string{}
	for rows.Next() {
		var installation string
		if err := rows.Scan(&installation); err != nil {
			rows.Close()
			return err
		}
		installations = append(installations, installation)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, installation := range installations {
		if err := w.Uninstall(installation, at); err != nil {
			return err
		}
	}
	if err := w.dropAppAuths(id); err != nil {
		return err
	}
	if err := w.dropHosted(id); err != nil {
		return err
	}
	_, err = w.exec(`UPDATE tokens SET revoked_at = ? WHERE app = ? AND revoked_at IS NULL`, at.Unix(), id)
	return err
}

// Uninstall ends an installation: its tokens and webhooks stop and its bot
// leaves the channels it was in.
func (w *Writer) Uninstall(id string, at time.Time) error {
	if err := w.stopAppWorkflows(id, at); err != nil {
		return err
	}
	for _, change := range []string{
		`UPDATE app_installations SET uninstalled_at = ?1 WHERE id = ?2 AND uninstalled_at IS NULL`,
		`UPDATE tokens SET revoked_at = ?1 WHERE installation = ?2 AND revoked_at IS NULL`,
		`UPDATE incoming_webhooks SET revoked_at = ?1 WHERE installation = ?2 AND revoked_at IS NULL`,
		`UPDATE bots SET deleted_at = ?1 WHERE installation = ?2`,
	} {
		if _, err := w.exec(change, at.Unix(), id); err != nil {
			return err
		}
	}
	for _, change := range []string{
		`DELETE FROM conversation_members WHERE user = (SELECT bot_user FROM app_installations WHERE id = ?) AND conversation IN (SELECT pk FROM conversations WHERE kind IN ('public', 'private'))`,
		`DELETE FROM event_deliveries WHERE installation = ? AND status = 'pending'`,
		`DELETE FROM app_installation_teams WHERE installation = ?`,
	} {
		if _, err := w.exec(change, id); err != nil {
			return err
		}
	}
	return w.dropPeoplesAuths(id)
}
