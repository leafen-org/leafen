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
	// Action is "alert", "warn" (whoever wrote it is warned) or "tombstone"
	// (the message is hidden); Notice what a warning says, "" the
	// messenger's own words.
	Action, Notice       string
	Enabled              bool
	CreatedBy, UpdatedAt int64
	Alerts               int
}

// KeepDLPRule makes one or changes one. One that warns is kept as one that
// alerts (the table's first actions) and warns.
func (w *Writer) KeepDLPRule(one DLPRule, at time.Time) error {
	action, warns := one.Action, one.Action == "warn"
	if warns {
		action = "alert"
	}
	_, err := w.exec(`INSERT INTO dlp_rules (id, org, name, conditions, action, enabled, created_by, created_at, updated_at, notice, warns) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?8, ?9, ?10)
		ON CONFLICT (id) DO UPDATE SET name = ?3, conditions = ?4, action = ?5, enabled = ?6, updated_at = ?8, notice = ?9, warns = ?10 WHERE org = ?2`,
		one.ID, one.Org, one.Name, one.Conditions, action, one.Enabled, one.CreatedBy, at.Unix(), one.Notice, warns)
	return err
}

// ErrAlertsWaiting is a rule whose hidden messages still wait to be looked
// over: their words are kept with their alerts alone.
var ErrAlertsWaiting = errors.New("messenger store: alerts waiting")

// stepHiddenWhole keeps the whole of what a hidden message had — its
// attachments and metadata beside its words —, so restoring it brings all
// back.
// stepDLPNotice keeps which rules warn whoever wrote what they find, and
// what they say.
const stepDLPNotice = `
ALTER TABLE dlp_rules ADD COLUMN warns INTEGER NOT NULL DEFAULT 0;
ALTER TABLE dlp_rules ADD COLUMN notice TEXT NOT NULL DEFAULT '';
`

// An alert is looked over for its first 90 days, as Slack's expire: one
// made before since (unix seconds) is gone from the alerts and isn't
// counted — but one whose message or file is still hidden, which only it
// can put back, stays until it is looked over.
const shownAlerts = `(a.created_at >= ? OR (a.resolved_at IS NULL AND a.action_taken = 'tombstone'))`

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

// DLPRules are an organization's, with how many alerts made since wait on
// each.
func (store *Store) DLPRules(ctx context.Context, org string, since int64) ([]DLPRule, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, org, name, conditions, iif(warns, 'warn', action), notice, enabled, ifnull(created_by, 0), updated_at,
			(SELECT count(*) FROM dlp_alerts AS a WHERE rule = r.id AND resolved_at IS NULL AND `+shownAlerts+`)
		FROM dlp_rules AS r WHERE org = ? ORDER BY created_at, id`, since, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []DLPRule{}
	for rows.Next() {
		one := DLPRule{}
		if err := rows.Scan(&one.ID, &one.Org, &one.Name, &one.Conditions, &one.Action, &one.Notice, &one.Enabled, &one.CreatedBy, &one.UpdatedAt, &one.Alerts); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// DLPAlert is a message, a file or a canvas a rule found something in.
type DLPAlert struct {
	ID               int64
	Rule, RuleName   string
	Conversation, TS int64
	// File is the file or the canvas it was found in, 0 for the message's
	// own words.
	File int64
	User int64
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
	_, err := w.exec(`INSERT INTO dlp_alerts (rule, conversation, ts, file, user, created_at, action_taken, found, text, blocks, attachments, metadata)
		VALUES (?, nullif(?, 0), ?, nullif(?, 0), nullif(?, 0), ?, ?, ?, ?, ?, ?, ?)`,
		one.Rule, one.Conversation, one.TS, one.File, one.User, one.CreatedAt, one.Action, one.Found, one.Text, one.Blocks, one.Attachments, one.Metadata)
	return err
}

// DLPRulesOn are the rules that gave an alert of a message.
func (store *Store) DLPRulesOn(ctx context.Context, conversation, ts int64) (map[string]bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT rule FROM dlp_alerts WHERE conversation = ? AND ts = ?`, conversation, ts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := map[string]bool{}
	for rows.Next() {
		rule := ""
		if err := rows.Scan(&rule); err != nil {
			return nil, err
		}
		rules[rule] = true
	}
	return rules, rows.Err()
}

// DLPAlerts are an organization's, the latest first, before one (0 for the
// latest), those waiting alone or all.
func (store *Store) DLPAlerts(ctx context.Context, org string, waiting bool, before, since int64, limit int) ([]DLPAlert, error) {
	rows, err := store.db.QueryContext(ctx, dlpAlertColumns+` WHERE r.org = ? AND (? = 0 OR a.resolved_at IS NULL) AND (? = 0 OR a.id < ?) AND `+shownAlerts+`
		ORDER BY a.id DESC LIMIT ?`, org, waiting, before, before, since, limit)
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

const dlpAlertColumns = `SELECT a.id, a.rule, r.name, ifnull(a.conversation, 0), ifnull(a.ts, 0), ifnull(a.file, 0), ifnull(a.user, 0), a.found, a.text, a.blocks,
	a.attachments, a.metadata, a.action_taken, a.created_at, ifnull(a.resolved_by, 0), ifnull(a.resolved_at, 0)
	FROM dlp_alerts AS a JOIN dlp_rules AS r ON r.id = a.rule`

func scanDLPAlert(scan func(...any) error) (DLPAlert, error) {
	one := DLPAlert{}
	err := scan(&one.ID, &one.Rule, &one.RuleName, &one.Conversation, &one.TS, &one.File, &one.User, &one.Found, &one.Text, &one.Blocks, &one.Attachments, &one.Metadata,
		&one.Action, &one.CreatedAt, &one.ResolvedBy, &one.ResolvedAt)
	return one, err
}

// DLPAlertByID is one of an organization's, ErrNotFound for none.
func (store *Store) DLPAlertByID(ctx context.Context, org string, id, since int64) (DLPAlert, error) {
	one, err := scanDLPAlert(store.db.QueryRowContext(ctx, dlpAlertColumns+` WHERE r.org = ? AND a.id = ? AND `+shownAlerts, org, id, since).Scan)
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
