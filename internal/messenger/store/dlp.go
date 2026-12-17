package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepHiddenWords keeps what a message hidden by a rule said, for whoever
// looks its alert over.
const stepHiddenWords = `
ALTER TABLE dlp_alerts ADD COLUMN found TEXT NOT NULL DEFAULT '';
ALTER TABLE dlp_alerts ADD COLUMN text TEXT NOT NULL DEFAULT '';
ALTER TABLE dlp_alerts ADD COLUMN blocks TEXT NOT NULL DEFAULT '';
CREATE INDEX dlp_alerts_message ON dlp_alerts(conversation, ts);
`

// DLPRule looks for what shouldn't be written in messages.
type DLPRule struct {
	ID, Org, Name string
	// Conditions are what it looks for and where, as JSON.
	Conditions string
	// Action is "alert" or "tombstone" (the message is hidden).
	Action               string
	Enabled              bool
	CreatedBy, UpdatedAt int64
	Alerts               int
}

// KeepDLPRule makes one or changes one.
func (w *Writer) KeepDLPRule(one DLPRule, at time.Time) error {
	_, err := w.exec(`INSERT INTO dlp_rules (id, org, name, conditions, action, enabled, created_by, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?8)
		ON CONFLICT (id) DO UPDATE SET name = ?3, conditions = ?4, action = ?5, enabled = ?6, updated_at = ?8 WHERE org = ?2`,
		one.ID, one.Org, one.Name, one.Conditions, one.Action, one.Enabled, one.CreatedBy, at.Unix())
	return err
}

// ErrAlertsWaiting is a rule whose hidden messages still wait to be looked
// over: their words are kept with their alerts alone.
var ErrAlertsWaiting = errors.New("messenger store: alerts waiting")

// stepHiddenWhole keeps the whole of what a hidden message had — its
// attachments and metadata beside its words —, so restoring it brings all
// back.
const stepHiddenWhole = `
ALTER TABLE dlp_alerts ADD COLUMN attachments TEXT NOT NULL DEFAULT '';
ALTER TABLE dlp_alerts ADD COLUMN metadata TEXT NOT NULL DEFAULT '';
CREATE INDEX dlp_alerts_hiding ON dlp_alerts(rule) WHERE resolved_at IS NULL AND action_taken = 'tombstone';
`

// DropDLPRule takes one away with its alerts — never while a message it hid
// waits to be looked over, asked in the same write.
func (w *Writer) DropDLPRule(org, id string) error {
	var waiting bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM dlp_alerts WHERE rule = ? AND resolved_at IS NULL AND action_taken = 'tombstone')`, id).Scan(&waiting); err != nil {
		return err
	}
	if waiting {
		return ErrAlertsWaiting
	}
	if _, err := w.exec(`DELETE FROM dlp_alerts WHERE rule IN (SELECT id FROM dlp_rules WHERE org = ? AND id = ?)`, org, id); err != nil {
		return err
	}
	result, err := w.exec(`DELETE FROM dlp_rules WHERE org = ? AND id = ?`, org, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// DLPRules are an organization's, with how many alerts wait on each.
func (store *Store) DLPRules(ctx context.Context, org string) ([]DLPRule, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, org, name, conditions, action, enabled, ifnull(created_by, 0), updated_at,
			(SELECT count(*) FROM dlp_alerts WHERE rule = r.id AND resolved_at IS NULL)
		FROM dlp_rules AS r WHERE org = ? ORDER BY created_at, id`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []DLPRule{}
	for rows.Next() {
		one := DLPRule{}
		if err := rows.Scan(&one.ID, &one.Org, &one.Name, &one.Conditions, &one.Action, &one.Enabled, &one.CreatedBy, &one.UpdatedAt, &one.Alerts); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// DLPAlert is a message a rule found something in.
type DLPAlert struct {
	ID               int64
	Rule, RuleName   string
	Conversation, TS int64
	User             int64
	// Found is what was found, all but its end covered; Text, Blocks,
	// Attachments and Metadata are what the message had when it was hidden.
	Found, Text, Blocks   string
	Attachments, Metadata string
	Action                string
	CreatedAt             int64
	ResolvedBy            int64
	ResolvedAt            int64
}

// AddDLPAlert notes one.
func (w *Writer) AddDLPAlert(one DLPAlert) error {
	_, err := w.exec(`INSERT INTO dlp_alerts (rule, conversation, ts, user, created_at, action_taken, found, text, blocks, attachments, metadata)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		one.Rule, one.Conversation, one.TS, one.User, one.CreatedAt, one.Action, one.Found, one.Text, one.Blocks, one.Attachments, one.Metadata)
	return err
}

// DLPAlerts are an organization's, the latest first, before one (0 for the
// latest), those waiting alone or all.
func (store *Store) DLPAlerts(ctx context.Context, org string, waiting bool, before int64, limit int) ([]DLPAlert, error) {
	rows, err := store.db.QueryContext(ctx, dlpAlertColumns+` WHERE r.org = ?1 AND (?2 = 0 OR a.resolved_at IS NULL) AND (?3 = 0 OR a.id < ?3) ORDER BY a.id DESC LIMIT ?4`, org, waiting, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []DLPAlert{}
	for rows.Next() {
		one, err := scanDLPAlert(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

const dlpAlertColumns = `SELECT a.id, a.rule, r.name, ifnull(a.conversation, 0), ifnull(a.ts, 0), ifnull(a.user, 0), a.found, a.text, a.blocks,
	a.attachments, a.metadata, a.action_taken, a.created_at, ifnull(a.resolved_by, 0), ifnull(a.resolved_at, 0)
	FROM dlp_alerts AS a JOIN dlp_rules AS r ON r.id = a.rule`

func scanDLPAlert(scan func(...any) error) (DLPAlert, error) {
	one := DLPAlert{}
	err := scan(&one.ID, &one.Rule, &one.RuleName, &one.Conversation, &one.TS, &one.User, &one.Found, &one.Text, &one.Blocks, &one.Attachments, &one.Metadata,
		&one.Action, &one.CreatedAt, &one.ResolvedBy, &one.ResolvedAt)
	return one, err
}

// DLPAlertByID is one of an organization's, ErrNotFound for none.
func (store *Store) DLPAlertByID(ctx context.Context, org string, id int64) (DLPAlert, error) {
	one, err := scanDLPAlert(store.db.QueryRowContext(ctx, dlpAlertColumns+` WHERE r.org = ? AND a.id = ?`, org, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// ResolveDLPAlert notes one was looked over; what it kept of the message
// goes.
func (w *Writer) ResolveDLPAlert(id, by int64, action string, at time.Time) error {
	_, err := w.exec(`UPDATE dlp_alerts SET resolved_by = ?, resolved_at = ?, action_taken = ?, text = '', blocks = '' WHERE id = ? AND resolved_at IS NULL`, by, at.Unix(), action, id)
	return err
}
