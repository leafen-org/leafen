package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Who of those brought over is someone here: the people an import brought
// who have no account here, and what they wrote given to whom they are.

// broughtHere are, by ID, the users of the Slack teams brought into a
// workspace (?2, of the organization ?1) — by an import into it (one opened
// before imports were a workspace's counts for each, as the list of imports
// has it), or by a channel of it joined to Slack: what came into another
// workspace of the organization is that one's.
const broughtHere = `SELECT m.target_id FROM import_id_map AS m WHERE m.target_kind = 'user' AND m.source_team IN (
	SELECT source_team FROM import_jobs WHERE org = ?1 AND json_valid(progress) AND ifnull(json_extract(progress, '$.workspace'), '') IN ('', ?2)
	UNION SELECT b.slack_team FROM bridges AS b JOIN conversations AS c ON c.pk = b.conversation WHERE c.org = ?1 AND (c.org_wide = 1
		OR NOT EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk)
		OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace = ?2)))`

// broughtOverWhere keeps, of the users u, those brought over into a
// workspace (?1, ?2 as broughtHere's) who have no account here, with the
// people of other servers met in a shared channel.
const broughtOverWhere = `u.account_id IS NULL AND (u.kind = 'remote' OR u.kind IN ('imported', 'bot') AND u.id IN (` + broughtHere + `)) AND ` + notInvitee

// BroughtOver are the people and bots who wrote what was brought over into
// a workspace and have no account here: their names go with what they wrote.
func (store *Store) BroughtOver(ctx context.Context, workspace Workspace) ([]Person, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`
		FROM users AS u JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?2
		WHERE `+broughtOverWhere+`
		ORDER BY u.pk`, workspace.Org, workspace.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []Person{}
	for rows.Next() {
		person, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, rows.Err()
}

// Unclaimed are the people brought over into a workspace who have no
// account here (Slackbot, brought before it came as the messenger's own, is
// nobody), with how much each wrote: those the workspace's imports had, as
// Slack's own import lists the people of its export.
func (store *Store) Unclaimed(ctx context.Context, workspace Workspace) ([]Person, []int, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`, (SELECT count(*) FROM messages WHERE user = u.pk)
		FROM users AS u JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?2
		WHERE u.kind = 'imported' AND u.id != 'USLACKBOT' AND u.account_id IS NULL AND u.id IN (`+broughtHere+`) AND `+notInvitee+`
		ORDER BY lower(p.real_name)`, workspace.Org, workspace.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	people, wrote := []Person{}, []int{}
	for rows.Next() {
		count := 0
		person, err := scanPerson(func(into ...any) error { return rows.Scan(append(into, &count)...) })
		if err != nil {
			return nil, nil, err
		}
		people, wrote = append(people, person), append(wrote, count)
	}
	return people, wrote, rows.Err()
}

// Claim gives what someone brought over wrote and did to a person here: it
// was them. It does all of it in the one write, for someone with little to
// move — an invited person who came; one brought over, who may have
// written for years, is claimed a few rows a write (ClaimSome).
func (w *Writer) Claim(imported, person int64) error {
	for step := range ClaimSteps {
		for {
			moved, err := w.ClaimSome(step, imported, person, claimedAtOnce)
			if err != nil {
				return err
			}
			if moved < claimedAtOnce {
				break
			}
		}
	}
	return w.ClaimRest(imported, person)
}

// claimedAtOnce is how many rows Claim moves in one statement.
const claimedAtOnce = 500

// ClaimSteps is how many steps a claim moves someone's rows in, one after
// another: what they wrote, what they edited, their reactions, their files,
// the files they shared, their memberships, the conversations they made and
// the messages they pinned.
const ClaimSteps = 8

// ClaimSome moves at most most of the rows a step of a claim moves, and
// says how many it went through: fewer than most once the step is done.
// What it moves is no longer the imported one's, so asking again goes on
// with the rest — in the same write, or another after a stop.
func (w *Writer) ClaimSome(step int, imported, person int64, most int) (int, error) {
	switch step {
	case 0:
		return w.claimMessages(imported, person, most)
	case 1:
		return w.claimed(`UPDATE messages SET edited_by = ?2 WHERE id IN (SELECT id FROM messages WHERE edited_by = ?1 LIMIT ?3)`, imported, person, most)
	case 2:
		// A reaction the person made the same already stays theirs alone.
		return w.claimKeyed(`SELECT conversation, ts, name FROM reactions WHERE user = ?1 LIMIT ?2`,
			`UPDATE OR IGNORE reactions SET user = ?2 WHERE conversation = ?3 AND ts = ?4 AND name = ?5 AND user = ?1`,
			`DELETE FROM reactions WHERE conversation = ?3 AND ts = ?4 AND name = ?5 AND user = ?1 AND ?2 = ?2`, imported, person, most)
	case 3:
		return w.claimed(`UPDATE files SET user = ?2 WHERE pk IN (SELECT pk FROM files WHERE user = ?1 LIMIT ?3)`, imported, person, most)
	case 4:
		return w.claimed(`UPDATE file_shares SET shared_by = ?2
			WHERE (file, conversation, ts) IN (SELECT file, conversation, ts FROM file_shares WHERE shared_by = ?1 LIMIT ?3)`, imported, person, most)
	case 5:
		// A conversation the person is in already has them in it once.
		return w.claimKeyed(`SELECT conversation FROM conversation_members WHERE user = ?1 LIMIT ?2`,
			`UPDATE OR IGNORE conversation_members SET user = ?2 WHERE conversation = ?3 AND user = ?1`,
			`DELETE FROM conversation_members WHERE conversation = ?3 AND user = ?1 AND ?2 = ?2`, imported, person, most)
	case 6:
		return w.claimed(`UPDATE conversations SET created_by = ?2 WHERE pk IN (SELECT pk FROM conversations WHERE created_by = ?1 LIMIT ?3)`,
			imported, person, most)
	case 7:
		return w.claimed(`UPDATE pins SET pinned_by = ?2 WHERE (conversation, ts) IN (SELECT conversation, ts FROM pins WHERE pinned_by = ?1 LIMIT ?3)`,
			imported, person, most)
	}
	return 0, nil
}

// ClaimRest ends a claim: the direct messages of the one brought over are
// the person's, except one with someone the person has a direct message
// with already, which stays beside it — as many as those they wrote to.
func (w *Writer) ClaimRest(imported, person int64) error {
	_, err := w.exec(`UPDATE OR IGNORE dm_pairs SET low = min(?2, CASE WHEN low = ?1 THEN high ELSE low END), high = max(?2, CASE WHEN low = ?1 THEN high ELSE low END)
		WHERE low = ?1 OR high = ?1`, imported, person)
	return errors.Join(err, w.claimAside(imported, person, time.Now()))
}

// Naming are the messages that name someone by their ID anywhere: in their
// words and blocks, in what they forward and in what they tell of
// themselves (who added someone, who was in a call).
func (store *Store) Naming(ctx context.Context, id string) ([]int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id FROM messages WHERE instr(text, ?1) > 0 OR instr(blocks, ?1) > 0 OR instr(attachments, ?1) > 0 OR instr(metadata, ?1) > 0`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := []int64{}
	for rows.Next() {
		var one int64
		if err := rows.Scan(&one); err != nil {
			return nil, err
		}
		messages = append(messages, one)
	}
	return messages, rows.Err()
}

// NameAs has a message name one person where it named another, by their IDs:
// an ID is made whole, never a part of another's.
func (w *Writer) NameAs(message int64, from, to string) error {
	_, err := w.exec(`UPDATE messages SET text = replace(text, ?2, ?3), blocks = replace(blocks, ?2, ?3), attachments = replace(attachments, ?2, ?3),
		metadata = replace(metadata, ?2, ?3) WHERE id = ?1`, message, from, to)
	return err
}

// ClaimBrought ends the claim of someone an import or a channel joined to
// Slack brought: whatever else names them is the person's — a canvas given
// them, a list's item, a channel's topic they set, a group's direct message
// —, and so is whatever Slack's one says from then on, for the
// administrator said who it is. It answers the canvases that name them,
// whose words are their documents' to change.
func (w *Writer) ClaimBrought(imported, person int64) (Claimed, error) {
	claimed := Claimed{Person: person}
	var since int64
	if err := w.row(`SELECT (SELECT id FROM users WHERE pk = ?1), (SELECT id FROM users WHERE pk = ?2), (SELECT created_at FROM users WHERE pk = ?1)`,
		imported, person).Scan(&claimed.From, &claimed.To, &since); err != nil {
		return claimed, err
	}
	for _, move := range []string{
		`UPDATE conversations SET topic_by = ?2 WHERE topic_by = ?1`,
		`UPDATE conversations SET purpose_by = ?2 WHERE purpose_by = ?1`,
		`UPDATE canvases SET edited_by = ?2 WHERE edited_by = ?1`,
		`UPDATE canvas_versions SET edited_by = ?2 WHERE edited_by = ?1`,
		// A group whose people the person has a conversation with already stays
		// beside it.
		`UPDATE OR IGNORE mpim_sets SET fingerprint = (SELECT json_group_array(pk) FROM (SELECT DISTINCT iif(value = ?1, ?2, value) AS pk FROM json_each(mpim_sets.fingerprint) ORDER BY pk))
			WHERE EXISTS (SELECT 1 FROM json_each(mpim_sets.fingerprint) WHERE value = ?1)`,
	} {
		if _, err := w.exec(move, imported, person); err != nil {
			return claimed, err
		}
	}
	if _, err := w.exec(`UPDATE conversations SET topic = replace(topic, ?1, ?2), purpose = replace(purpose, ?1, ?2) WHERE instr(topic, ?1) > 0 OR instr(purpose, ?1) > 0`,
		claimed.From, claimed.To); err != nil {
		return claimed, err
	}
	if _, err := w.exec(`UPDATE import_id_map SET target_id = ?2, decided = 1 WHERE target_kind = 'user' AND target_id = ?1`, claimed.From, claimed.To); err != nil {
		return claimed, err
	}
	canvases, err := w.texts(`SELECT f.id FROM files AS f WHERE f.pk IN (SELECT file FROM canvases WHERE instr(state, CAST(?1 AS BLOB)) > 0
		UNION SELECT canvas FROM canvas_updates WHERE instr(data, CAST(?1 AS BLOB)) > 0)`, claimed.From)
	if err != nil {
		return claimed, err
	}
	claimed.Canvases = canvases
	_, err = w.claimInviteePlaces(imported, person, claimed.From, claimed.To, since)
	return claimed, err
}

// claimed is how many rows a statement of a claim moved.
func (w *Writer) claimed(query string, imported, person int64, most int) (int, error) {
	result, err := w.exec(query, imported, person, most)
	if err != nil {
		return 0, err
	}
	moved, err := result.RowsAffected()
	return int(moved), err
}

// claimKeyed goes through the rows find finds, by their keys (?3 on), each
// moved by move or, where the person has the same row already, taken out by
// drop.
func (w *Writer) claimKeyed(find, move, drop string, imported, person int64, most int) (int, error) {
	rows, err := w.tx.QueryContext(w.ctx, find, imported, most)
	if err != nil {
		return 0, err
	}
	columns, err := rows.Columns()
	if err != nil {
		rows.Close()
		return 0, err
	}
	keys := [][]any{}
	for rows.Next() {
		key := make([]any, len(columns))
		into := make([]any, len(columns))
		for i := range key {
			into[i] = &key[i]
		}
		if err := rows.Scan(into...); err != nil {
			rows.Close()
			return 0, err
		}
		keys = append(keys, key)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	for _, key := range keys {
		args := append([]any{imported, person}, key...)
		result, err := w.exec(move, args...)
		if err != nil {
			return 0, err
		}
		moved, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if moved == 0 {
			if _, err := w.exec(drop, args...); err != nil {
				return 0, err
			}
		}
	}
	return len(keys), nil
}

// claimMessages gives the person some of what the one brought over wrote,
// and puts the person in their place among who replied in the threads
// those are in.
func (w *Writer) claimMessages(imported, person int64, most int) (int, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT id, conversation, thread_ts FROM messages WHERE user = ? LIMIT ?`, imported, most)
	if err != nil {
		return 0, err
	}
	type thread struct{ conversation, ts int64 }
	ids, threads := []int64{}, map[thread]bool{}
	for rows.Next() {
		var id, conversation int64
		var ts sql.NullInt64
		if err := rows.Scan(&id, &conversation, &ts); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
		if ts.Valid {
			threads[thread{conversation, ts.Int64}] = true
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := w.exec(`UPDATE messages SET user = ? WHERE id = ?`, person, id); err != nil {
			return 0, err
		}
	}
	for one := range threads {
		var id int64
		var kept string
		err := w.row(`SELECT id, reply_users FROM messages WHERE conversation = ? AND ts = ? AND reply_users IS NOT NULL`, one.conversation, one.ts).Scan(&id, &kept)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		} else if err != nil {
			return 0, err
		}
		if users, changed := repliedAs(kept, imported, person); changed {
			if _, err := w.exec(`UPDATE messages SET reply_users = ? WHERE id = ?`, users, id); err != nil {
				return 0, err
			}
		}
	}
	return len(ids), nil
}

// repliedAs is who replied in a thread, as kept, with a person in the place
// of someone brought over, and whether that changed it.
func repliedAs(kept string, imported, person int64) (string, bool) {
	users, next, seen := []int64{}, []int64{}, map[int64]bool{}
	if json.Unmarshal([]byte(kept), &users) != nil {
		return kept, false
	}
	for _, user := range users {
		if user == imported {
			user = person
		}
		if !seen[user] {
			seen[user] = true
			next = append(next, user)
		}
	}
	encoded, err := json.Marshal(next)
	if err != nil || string(encoded) == kept {
		return kept, false
	}
	return string(encoded), true
}
