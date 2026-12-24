package store

import (
	"errors"
	"strings"
)

// What others gave someone invited, beside what they wrote to them (Claim
// and the mentions ClaimInvitee rewrites): while invited they are a person
// of the workspace by their own ID, so whatever names them holds that ID —
// by their number where a row is theirs, by their ID in the words and
// settings that name them. As they come, each of these is the person's
// (claimInviteePlaces); for those who came before it was so, the same is
// done once for all of them (stepInviteesClaimed). One list says where.

// inviteeRow is a place that holds someone by their number (by their ID,
// where byID). Where one row may not stand twice (unique), the person's and
// the invited one's become one: the columns that make them the same, and
// what of the invited one's the person's takes on (merge, over p and i).
type inviteeRow struct {
	table, column string
	unique        bool
	same          []string
	merge         string
	byID          bool
	// arrival is moved only as someone comes, with the canvas's document that
	// names them, rewritten then (not here).
	arrival bool
}

// inviteeRows: a canvas or list given them, a thread they were called into
// and follow, what their activity holds, a list item given them or followed
// for them, a workflow they manage or one waiting on them, a role, a hold,
// an app they help make, a notice kept for after their hours, and the
// canvases that call on them.
var inviteeRows = []inviteeRow{
	{table: "file_access", column: "user", unique: true, same: []string{"file"},
		merge: `access = iif(i.access = 'write', 'write', p.access), comments = max(p.comments, i.comments)`},
	{table: "thread_subscriptions", column: "user", unique: true, same: []string{"conversation", "thread_ts"},
		merge: `subscribed = max(p.subscribed, i.subscribed), last_read = max(p.last_read, i.last_read)`},
	{table: "activity", column: "user"},
	{table: "list_assignees", column: "user", unique: true, same: []string{"item"}},
	{table: "list_item_follows", column: "user", unique: true, same: []string{"item"}},
	{table: "workflow_people", column: "user", unique: true, same: []string{"workflow"}, merge: `manages = max(p.manages, i.manages)`},
	{table: "workflow_runs", column: "waiting_user"},
	{table: "admin_roles", column: "user", unique: true, same: []string{"org", "role", "scope"}},
	{table: "legal_hold_custodians", column: "user", unique: true, same: []string{"hold"}},
	{table: "app_collaborators", column: "user", unique: true, same: []string{"app"}},
	{table: "off_hours_due", column: "user", unique: true, merge: `at = min(p.at, i.at)`},
	{table: "canvas_mentions", column: "user", unique: true, same: []string{"file", "section"}, byID: true, arrival: true},
}

// inviteeWord is where words name someone by their ID: a table's columns,
// those of its rows that can still name them (where), and when a row was
// written, in seconds, where it keeps it (since): their ID stood nowhere
// before they were invited.
type inviteeWord struct {
	table   string
	columns []string
	where   string
	since   string
	// later is a place made after stepInviteesClaimed ran: it isn't there yet
	// as that step runs, and held nothing of anyone then.
	later bool
}

// inviteeWords: what is yet to be sent — drafts, scheduled messages,
// reminders —, to-dos, settings that list people (VIPs among them), list
// items and their history, a list's views and columns (the person a column
// starts with), workflows and the runs still going, profile fields and file
// comments.
var inviteeWords = []inviteeWord{
	{table: "drafts", columns: []string{"text", "blocks"}, where: "deleted_at IS NULL"},
	{table: "scheduled_messages", columns: []string{"text", "blocks", "attachments"}, where: "sent_ts IS NULL AND deleted_at IS NULL"},
	{table: "todos", columns: []string{"title", "notes"}, since: "updated_at"},
	{table: "reminders", columns: []string{"text"}, where: "deleted_at IS NULL AND completed_at IS NULL"},
	{table: "channel_reminders", columns: []string{"text"}},
	{table: "user_prefs", columns: []string{"value"}},
	{table: "list_items", columns: []string{"cells"}, since: "updated_at"},
	{table: "list_item_changes", columns: []string{"cells"}, since: "at"},
	{table: "list_items_gone", columns: []string{"rows"}, later: true},
	{table: "lists", columns: []string{"views", "columns"}},
	{table: "workflows", columns: []string{"draft", "published"}},
	{table: "workflow_runs", columns: []string{"state"}, where: "status IN ('running', 'waiting')"},
	{table: "profile_values", columns: []string{"value"}},
	{table: "file_comments", columns: []string{"text", "blocks"}},
	{table: "scheduled_comments", columns: []string{"text", "blocks"}, later: true},
}

// sameAs matches the person's row (p) to the invited one's (i).
func (row inviteeRow) sameAs() string {
	match := ""
	for _, column := range row.same {
		match += " AND p." + column + " = i." + column
	}
	return match
}

// claim moves one invited person's rows (?1) to the person (?2).
func (row inviteeRow) claim() []string {
	moves := []string{}
	if row.merge != "" {
		moves = append(moves, `UPDATE `+row.table+` AS p SET `+row.merge+` FROM `+row.table+` AS i
			WHERE i.`+row.column+` = ?1 AND p.`+row.column+` = ?2`+row.sameAs())
	}
	if !row.unique {
		return append(moves, `UPDATE `+row.table+` SET `+row.column+` = ?2 WHERE `+row.column+` = ?1`)
	}
	return append(moves, `UPDATE OR IGNORE `+row.table+` SET `+row.column+` = ?2 WHERE `+row.column+` = ?1`,
		`DELETE FROM `+row.table+` WHERE `+row.column+` = ?1 AND ?2 = ?2`)
}

// backfill moves the rows of everyone in claimed_invitees.
func (row inviteeRow) backfill() string {
	old, now := "old", "new"
	if row.byID {
		old, now = "old_id", "new_id"
	}
	moved := ""
	if row.merge != "" {
		moved += `UPDATE ` + row.table + ` AS p SET ` + row.merge + ` FROM ` + row.table + ` AS i JOIN temp.claimed_invitees AS c ON i.` + row.column + ` = c.` + old + `
	WHERE p.` + row.column + ` = c.` + now + row.sameAs() + ";\n"
	}
	update := "UPDATE "
	if row.unique {
		update = "UPDATE OR IGNORE "
	}
	moved += update + row.table + ` SET ` + row.column + ` = (SELECT c.` + now + ` FROM temp.claimed_invitees AS c WHERE c.` + old + ` = ` + row.table + `.` + row.column + `)
	WHERE ` + row.column + ` IN (SELECT ` + old + ` FROM temp.claimed_invitees);` + "\n"
	if row.unique {
		moved += `DELETE FROM ` + row.table + ` WHERE ` + row.column + ` IN (SELECT ` + old + ` FROM temp.claimed_invitees);` + "\n"
	}
	return moved
}

// claim rewrites one invited person's ID (?1) as the person's (?2), in
// what was written since they were invited (?3).
func (word inviteeWord) claim() string {
	set, named := []string{}, []string{}
	for _, column := range word.columns {
		set = append(set, column+` = replace(`+column+`, ?1, ?2)`)
		named = append(named, `instr(`+column+`, ?1) > 0`)
	}
	where := ""
	if word.where != "" {
		where = word.where + " AND "
	}
	if word.since != "" {
		where += word.since + " >= ?3 AND "
	}
	return `UPDATE ` + word.table + ` SET ` + strings.Join(set, ", ") + ` WHERE ` + where + `(` + strings.Join(named, " OR ") + `)`
}

// backfill rewrites the IDs of everyone in claimed_invitees, one after
// another in the same words.
func (word inviteeWord) backfill() string {
	set, named := []string{}, []string{}
	for _, column := range word.columns {
		at := word.table + "." + column
		set = append(set, column+` = (WITH RECURSIVE r(n, w) AS (SELECT 0, `+at+`
		UNION ALL SELECT c.n, replace(r.w, c.old_id, c.new_id) FROM r JOIN temp.claimed_invitees AS c ON c.n = r.n + 1)
		SELECT w FROM r ORDER BY n DESC LIMIT 1)`)
		named = append(named, `instr(`+at+`, c.old_id) > 0`)
	}
	where := ""
	if word.where != "" {
		where = word.where + " AND "
	}
	since := ""
	if word.since != "" {
		since = ` AND ` + word.table + `.` + word.since + ` >= c.since`
	}
	return `UPDATE ` + word.table + ` SET ` + strings.Join(set, ",\n\t") + `
	WHERE ` + where + `EXISTS (SELECT 1 FROM temp.claimed_invitees AS c WHERE (` + strings.Join(named, " OR ") + `)` + since + `);` + "\n"
}

// stepInviteesClaimed gives those who came by an invitation before an
// arrival gave them all of it what still named the invited one, as
// claimInviteePlaces does as one comes: each place once, everyone in it
// together. Where both stand in one place they become one, and a second
// run finds nothing to do. A canvas's document keeps the ID it was written
// with: its words are rewritten only as one comes.
var stepInviteesClaimed = func() string {
	sql := `DROP TABLE IF EXISTS temp.claimed_invitees;
CREATE TEMP TABLE claimed_invitees AS SELECT row_number() OVER (ORDER BY iv.invitee) AS n, iv.invitee AS old, iv.accepted_by AS new,
	o.id AS old_id, p.id AS new_id, o.created_at AS since
	FROM invites AS iv JOIN users AS o ON o.pk = iv.invitee JOIN users AS p ON p.pk = iv.accepted_by
	WHERE iv.invitee IS NOT NULL AND iv.accepted_by IS NOT NULL AND iv.invitee != iv.accepted_by AND o.id != '' AND p.id != '';
`
	for _, row := range inviteeRows {
		if !row.arrival {
			sql += row.backfill()
		}
	}
	for _, word := range inviteeWords {
		if !word.later {
			sql += word.backfill()
		}
	}
	return sql + "DROP TABLE temp.claimed_invitees;\n"
}()

// claimInviteePlaces gives the person (to, by their ID) what names someone
// invited (from) beside what they wrote to them, and answers the canvases
// that call on them, by their IDs: a canvas's words are its shared
// document's, rewritten as it is edited (not here).
func (w *Writer) claimInviteePlaces(invitee, person int64, from, to string, since int64) ([]string, error) {
	// An ID is made whole and never a part of another's: the words name them
	// by it alone.
	if from == "" || to == "" {
		return nil, errors.New("messenger: an invited person without an ID")
	}
	canvases, err := w.texts(`SELECT DISTINCT f.id FROM canvas_mentions AS m JOIN files AS f ON f.pk = m.file WHERE m.user = ?`, from)
	if err != nil {
		return nil, err
	}
	for _, row := range inviteeRows {
		old, now := any(invitee), any(person)
		if row.byID {
			old, now = from, to
		}
		for _, move := range row.claim() {
			if _, err := w.exec(move, old, now); err != nil {
				return nil, err
			}
		}
	}
	for _, word := range inviteeWords {
		args := []any{from, to}
		if word.since != "" {
			args = append(args, since)
		}
		if _, err := w.exec(word.claim(), args...); err != nil {
			return nil, err
		}
	}
	return canvases, nil
}
