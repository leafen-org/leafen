package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
)

// Import is the bringing over of a workspace from Slack: where it stands,
// and what there is of it (Progress, its maker's own JSON).
type Import struct {
	ID, Org, Kind, SourceTeam string
	Status                    string
	Progress                  string
	StoredKey                 string
	CreatedBy                 int64
	CreatedAt, FinishedAt     int64
}

const importColumns = `id, org, kind, source_team, status, progress, ifnull(stored_key, ''), ifnull(created_by, 0), created_at, ifnull(finished_at, 0)`

func scanImport(scan func(...any) error) (Import, error) {
	one := Import{}
	err := scan(&one.ID, &one.Org, &one.Kind, &one.SourceTeam, &one.Status, &one.Progress, &one.StoredKey, &one.CreatedBy, &one.CreatedAt, &one.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// Imports are an organization's, the latest first.
func (store *Store) Imports(ctx context.Context, org string) ([]Import, error) {
	return store.imports(ctx, `WHERE org = ? ORDER BY created_at DESC, id`, org)
}

// ImportsRunning are those to go on with as the server starts.
func (store *Store) ImportsRunning(ctx context.Context) ([]Import, error) {
	return store.imports(ctx, `WHERE status = 'running' ORDER BY created_at`)
}

func (store *Store) imports(ctx context.Context, where string, args ...any) ([]Import, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+importColumns+` FROM import_jobs `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Import{}
	for rows.Next() {
		one, err := scanImport(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// ImportByID is an import by its ID.
func (store *Store) ImportByID(ctx context.Context, id string) (Import, error) {
	return scanImport(store.db.QueryRowContext(ctx, `SELECT `+importColumns+` FROM import_jobs WHERE id = ?`, id).Scan)
}

// SaveImport keeps an import as it stands.
func (w *Writer) SaveImport(one Import) error {
	nothing := func(word string) any {
		if word == "" {
			return nil
		}
		return word
	}
	var finished any
	if one.FinishedAt != 0 {
		finished = one.FinishedAt
	}
	_, err := w.exec(`INSERT INTO import_jobs (id, org, kind, source_team, status, progress, stored_key, created_by, created_at, finished_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET status = excluded.status, progress = excluded.progress, stored_key = excluded.stored_key, source_team = excluded.source_team, finished_at = excluded.finished_at`,
		one.ID, one.Org, one.Kind, one.SourceTeam, one.Status, one.Progress, nothing(one.StoredKey), one.CreatedBy, one.CreatedAt, finished)
	return err
}

// TakeUpload takes an upload of a person's that isn't a file of theirs: its
// bytes' key and their size.
func (w *Writer) TakeUpload(id string, user int64) (string, int64, error) {
	var key string
	var size int64
	err := w.row(`SELECT ifnull(stored_key, ''), length FROM file_uploads WHERE id = ? AND user = ?`, id, user).Scan(&key, &size)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	if err == nil && key == "" {
		err = ErrNotUploaded
	}
	if err != nil {
		return "", 0, err
	}
	_, err = w.exec(`DELETE FROM file_uploads WHERE id = ?`, id)
	return key, size, err
}

// Brought is what something of Slack's became here: its kind and ID, "" for
// what hasn't come.
func (w *Writer) Brought(team, source string) (string, error) {
	var id string
	err := w.row(`SELECT target_id FROM import_id_map WHERE source_team = ? AND source_id = ?`, team, source).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// BroughtAs is every thing of a Slack team's that came as a kind, by its ID
// there.
func (store *Store) BroughtAs(ctx context.Context, team, kind string) (map[string]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT source_id, target_id FROM import_id_map WHERE source_team = ? AND target_kind = ?`, team, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	brought := map[string]string{}
	for rows.Next() {
		var source, target string
		if err := rows.Scan(&source, &target); err != nil {
			return nil, err
		}
		brought[source] = target
	}
	return brought, rows.Err()
}

// Bring notes what something of Slack's became here.
func (w *Writer) Bring(team, source, kind, target, job string) error {
	_, err := w.exec(`INSERT INTO import_id_map (source_team, source_id, target_kind, target_id, first_job) VALUES (?, ?, ?, ?, nullif(?, ''))
		ON CONFLICT (source_team, source_id) DO UPDATE SET target_kind = excluded.target_kind, target_id = excluded.target_id`, team, source, kind, target, job)
	return err
}

// free is an ID something may have here: the one it had on Slack when
// nothing here has it, so what names it by that ID still does; else one
// made.
func (w *Writer) free(table, wanted string, make func() (string, error)) (string, error) {
	var found int
	err := w.row(`SELECT 1 FROM `+table+` WHERE id = ?`, wanted).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) && wanted != "" {
		return wanted, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return make()
}

// ImportedUser is someone of Slack's who has no account here (or a bot): a
// name on what they wrote, who signs in nowhere.
func (w *Writer) ImportedUser(org, wanted, name, email, title string, bot bool, at time.Time) (User, error) {
	id, err := w.free("users", wanted, func() (string, error) { return ids.New(ids.User) })
	if err != nil {
		return User{}, err
	}
	kind := "imported"
	if bot {
		kind = "bot"
	}
	result, err := w.exec(`INSERT INTO users (id, kind, tomb_name, created_at) VALUES (?, ?, ?, ?)`, id, kind, name, at.Unix())
	if err != nil {
		return User{}, err
	}
	user := User{ID: id}
	if user.PK, err = result.LastInsertId(); err != nil {
		return user, err
	}
	if err := w.RealName(user.PK, org, name, email, at); err != nil {
		return user, err
	}
	_, err = w.exec(`UPDATE profiles SET title = ? WHERE user = ? AND org = ?`, title, user.PK, org)
	return user, err
}

// ImportedConversation makes a conversation as it was on Slack, by its ID
// there where nothing here has it.
func (w *Writer) ImportedConversation(wanted string, conversation Conversation) (Made, error) {
	made, err := w.Conversation(conversation)
	if err != nil {
		return made, err
	}
	id, err := w.free("conversations", wanted, func() (string, error) { return made.ID, nil })
	if err != nil || id == made.ID {
		return made, err
	}
	made.ID = id
	_, err = w.exec(`UPDATE conversations SET id = ? WHERE pk = ?`, id, made.PK)
	return made, err
}

// Old is a message brought over as it was: its time, and everything on it.
type Old struct {
	Conversation, TS, ThreadTS int64
	User                       int64
	Bot                        string
	Subtype                    string
	Text, Blocks               string
	Attachments, Metadata      string
	Broadcast                  bool
	EditedTS, EditedBy         int64
	Reactions                  []Reaction
}

// oldest is what a message's time is less as its number: numbers before
// every message's written here, in the order of their times, whichever
// import brings them — the search finds the newest first by the number.
const oldest = 10_000_000_000_000_000

// Old adds a message from before, and says whether it did: one of its time
// in its conversation stays as it is. Nobody is told of it, and it waits
// for no one as unread (SettleOld).
func (w *Writer) Old(message Old) (bool, error) {
	var here int
	err := w.row(`SELECT 1 FROM messages WHERE conversation = ? AND ts = ?`, message.Conversation, message.TS).Scan(&here)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	nothing := func(word string) any {
		if word == "" {
			return nil
		}
		return word
	}
	number := func(one int64) any {
		if one == 0 {
			return nil
		}
		return one
	}
	marks := textMarks(message.Text)
	if len(message.Reactions) > 0 {
		marks |= MarkReaction
	}
	var editor any
	if message.EditedTS != 0 {
		editor = number(message.EditedBy)
	}
	for id := message.TS - oldest; ; id++ {
		result, err := w.exec(`INSERT INTO messages
			(id, conversation, ts, thread_ts, user, bot, subtype, text, search_terms, blocks, reply_broadcast, marks, metadata, attachments, edited_ts, edited_by, origin_ts)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`,
			id, message.Conversation, message.TS, number(message.ThreadTS), number(message.User), nothing(message.Bot), message.Subtype, message.Text, searchTerms(message.Text), nothing(message.Blocks),
			message.Broadcast, marks, nothing(message.Metadata), nothing(message.Attachments), number(message.EditedTS), editor, message.TS)
		if err != nil {
			return false, err
		}
		if added, err := result.RowsAffected(); err != nil {
			return false, err
		} else if added > 0 {
			break
		}
	}
	for _, reaction := range message.Reactions {
		for at, user := range reaction.Users {
			// In the order they reacted, as Slack's list is.
			if _, err := w.exec(`INSERT INTO reactions (conversation, ts, name, user, created_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
				message.Conversation, message.TS, reaction.Name, user, message.TS/1_000_000+int64(at)); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

// SettleOldThreads counts the replies of threads messages came into: a
// thread whose first message didn't come stands on a place for it, deleted.
func (w *Writer) SettleOldThreads(conversation int64, threads []int64) error {
	for _, thread := range threads {
		if _, err := w.exec(`INSERT INTO messages (id, conversation, ts, subtype, text, deleted_at) SELECT ?1 - ?3, ?2, ?1, 'tombstone', '', ?1 / 1000000
			WHERE NOT EXISTS (SELECT 1 FROM messages WHERE conversation = ?2 AND ts = ?1) ON CONFLICT DO NOTHING`, thread, conversation, oldest); err != nil {
			return err
		}
		rows, err := w.tx.QueryContext(w.ctx, `SELECT ifnull(user, 0), ts FROM messages WHERE conversation = ? AND thread_ts = ? AND ts != thread_ts AND deleted_at IS NULL ORDER BY ts`, conversation, thread)
		if err != nil {
			return err
		}
		count, latest, users, seen := 0, int64(0), []int64{}, map[int64]bool{}
		for rows.Next() {
			var user, ts int64
			if err := rows.Scan(&user, &ts); err != nil {
				rows.Close()
				return err
			}
			count, latest = count+1, ts
			if user != 0 && !seen[user] {
				seen[user] = true
				users = append(users, user)
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		if count == 0 {
			continue
		}
		repliers, err := json.Marshal(users)
		if err != nil {
			return err
		}
		if _, err := w.exec(`UPDATE messages SET thread_ts = ts, reply_count = ?, reply_users = ?, latest_reply = ? WHERE conversation = ? AND ts = ?`,
			count, string(repliers), latest, conversation, thread); err != nil {
			return err
		}
	}
	return nil
}

// SettleOld has a conversation stand at its newest message, brought over or
// not, read up to what was brought by everyone in it.
func (w *Writer) SettleOld(conversation, brought int64) error {
	if _, err := w.exec(`UPDATE conversations SET ts_high = max(ts_high, ?2), latest_ts = (SELECT max(ts) FROM messages WHERE conversation = ?1 AND lane = 0) WHERE pk = ?1`,
		conversation, brought); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE conversation_members SET last_read = max(last_read, ?) WHERE conversation = ?`, brought, conversation)
	return err
}

// OldFile is a file brought over with the messages it was on: its bytes may
// come later (StoreOld), or stay where Slack keeps them.
type OldFile struct {
	ID, Org, Name, Title, Mimetype, Filetype string
	User, Size, CreatedAt                    int64
	URL                                      string
}

// ShareOld adds a file, or finds the one brought before, and shares it where
// it was; it says whether the file came now.
func (w *Writer) ShareOld(file OldFile, conversation, ts int64) (pk int64, fresh bool, err error) {
	err = w.row(`SELECT pk FROM files WHERE id = ?`, file.ID).Scan(&pk)
	if errors.Is(err, sql.ErrNoRows) {
		var user any
		if file.User != 0 {
			user = file.User
		}
		title := file.Title
		if title == "" {
			title = file.Name
		}
		result, err := w.exec(`INSERT INTO files (id, user, org, name, title, mimetype, filetype, size, external_url, search_terms, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?)`,
			file.ID, user, file.Org, file.Name, title, file.Mimetype, file.Filetype, file.Size, file.URL, searchTerms(file.Name+" "+title), file.CreatedAt, file.CreatedAt)
		if err != nil {
			return 0, false, err
		}
		if pk, err = result.LastInsertId(); err != nil {
			return 0, false, err
		}
		fresh = true
	} else if err != nil {
		return 0, false, err
	}
	if _, err := w.exec(`INSERT INTO file_shares (file, conversation, ts, shared_by, shared_at) VALUES (?, ?, ?, nullif(?, 0), ?) ON CONFLICT DO NOTHING`,
		pk, conversation, ts, file.User, ts/1_000_000); err != nil {
		return pk, fresh, err
	}
	_, err = w.exec(`UPDATE messages SET marks = marks | ? WHERE conversation = ? AND ts = ?`, MarkFile, conversation, ts)
	return pk, fresh, err
}

// Elsewhere are the files whose bytes are still where Slack keeps them, some
// at a time, after one.
func (store *Store) Elsewhere(ctx context.Context, org string, after int64, limit int) ([]OldFile, []int64, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT pk, id, name, size, external_url FROM files
		WHERE org = ? AND external_url LIKE 'https://files.slack.com/%' AND stored_key IS NULL AND remote_app IS NULL AND deleted_at IS NULL AND pk > ? ORDER BY pk LIMIT ?`, org, after, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	files, pks := []OldFile{}, []int64{}
	for rows.Next() {
		one, pk := OldFile{Org: org}, int64(0)
		if err := rows.Scan(&pk, &one.ID, &one.Name, &one.Size, &one.URL); err != nil {
			return nil, nil, err
		}
		files, pks = append(files, one), append(pks, pk)
	}
	return files, pks, rows.Err()
}

// StoreOld gives a file brought over its bytes.
func (w *Writer) StoreOld(file int64, key string, size int64) error {
	_, err := w.exec(`UPDATE files SET stored_key = ?, size = ?, external_url = NULL WHERE pk = ? AND stored_key IS NULL`, key, size, file)
	return err
}

// BroughtOver are the people and bots who wrote what was brought over and
// have no account here: their names go with what they wrote.
func (store *Store) BroughtOver(ctx context.Context, workspace Workspace) ([]Person, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`
		FROM users AS u JOIN profiles AS p ON p.user = u.pk AND p.org = ?1
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?2
		WHERE u.account_id IS NULL AND (u.kind IN ('imported', 'remote') OR u.kind = 'bot' AND u.id IN (SELECT target_id FROM import_id_map WHERE target_kind = 'user'))
			AND `+notInvitee+`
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

// Unclaimed are the people brought over who have no account here (Slackbot,
// brought before it came as the messenger's own, is nobody), with how much each wrote.
func (store *Store) Unclaimed(ctx context.Context, workspace Workspace) ([]Person, []int, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`, (SELECT count(*) FROM messages WHERE user = u.pk)
		FROM users AS u JOIN profiles AS p ON p.user = u.pk AND p.org = ?
		LEFT JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?
		WHERE u.kind = 'imported' AND u.id != 'USLACKBOT' AND u.account_id IS NULL AND `+notInvitee+` ORDER BY lower(p.real_name)`, workspace.Org, workspace.ID)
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
// was them.
func (w *Writer) Claim(imported, person int64) error {
	for _, move := range []string{
		`UPDATE messages SET user = ?2 WHERE user = ?1`,
		`UPDATE messages SET edited_by = ?2 WHERE edited_by = ?1`,
		`UPDATE OR IGNORE reactions SET user = ?2 WHERE user = ?1`,
		`DELETE FROM reactions WHERE user = ?1 AND ?2 = ?2`,
		`UPDATE files SET user = ?2 WHERE user = ?1`,
		`UPDATE file_shares SET shared_by = ?2 WHERE shared_by = ?1`,
		`UPDATE OR IGNORE conversation_members SET user = ?2 WHERE user = ?1`,
		`DELETE FROM conversation_members WHERE user = ?1 AND ?2 = ?2`,
		`UPDATE conversations SET created_by = ?2 WHERE created_by = ?1`,
		// Their direct messages are the person's, except one with someone the
		// person has a direct message with already, which stays beside it.
		`UPDATE OR IGNORE dm_pairs SET low = min(?2, CASE WHEN low = ?1 THEN high ELSE low END), high = max(?2, CASE WHEN low = ?1 THEN high ELSE low END) WHERE low = ?1 OR high = ?1`,
	} {
		if _, err := w.exec(move, imported, person); err != nil {
			return err
		}
	}
	return w.claimThreads(imported, person)
}

// claimThreads puts a person in the place of someone brought over among who
// replied in threads.
func (w *Writer) claimThreads(imported, person int64) error {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT DISTINCT p.id, p.reply_users FROM messages AS r JOIN messages AS p ON p.conversation = r.conversation AND p.ts = r.thread_ts
		WHERE r.user = ? AND r.thread_ts IS NOT NULL AND p.reply_users IS NOT NULL`, person)
	if err != nil {
		return err
	}
	changed := map[int64]string{}
	for rows.Next() {
		var id int64
		var kept string
		if err := rows.Scan(&id, &kept); err != nil {
			rows.Close()
			return err
		}
		users, next, seen := []int64{}, []int64{}, map[int64]bool{}
		if json.Unmarshal([]byte(kept), &users) != nil {
			continue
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
		if encoded, err := json.Marshal(next); err == nil && string(encoded) != kept {
			changed[id] = string(encoded)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for id, users := range changed {
		if _, err := w.exec(`UPDATE messages SET reply_users = ? WHERE id = ?`, users, id); err != nil {
			return err
		}
	}
	return nil
}

// ChannelName is a name a channel may have in an organization: the one it
// had, or with a number after it where another has it.
func (w *Writer) ChannelName(org, wanted string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(wanted))
	for try := 1; ; try++ {
		tried := name
		if try > 1 {
			tried = fmt.Sprintf("%s-%d", name, try)
		}
		var found int
		err := w.row(`SELECT 1 FROM conversations WHERE org = ? AND name = ? AND kind IN ('public', 'private')`, org, tried).Scan(&found)
		if errors.Is(err, sql.ErrNoRows) {
			return tried, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// Between is the direct message (im) or group message (mpim) of some
// people, "" for none yet.
func (w *Writer) Between(org, kind string, members []int64) (string, error) {
	set := slices.Clone(members)
	slices.Sort(set)
	set = slices.Compact(set)
	if len(set) == 0 {
		return "", nil
	}
	var id string
	var err error
	if kind == "im" {
		err = w.row(`SELECT c.id FROM dm_pairs AS d JOIN conversations AS c ON c.pk = d.conversation WHERE d.org = ? AND d.low = ? AND d.high = ?`, org, set[0], set[len(set)-1]).Scan(&id)
	} else {
		fingerprint, _ := json.Marshal(set)
		err = w.row(`SELECT c.id FROM mpim_sets AS s JOIN conversations AS c ON c.pk = s.conversation WHERE s.org = ? AND s.fingerprint = ?`, org, string(fingerprint)).Scan(&id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// ConversationNumber is a conversation's number by its ID, ErrNotFound for
// none.
func (w *Writer) ConversationNumber(id string) (int64, error) {
	var pk int64
	err := w.row(`SELECT pk FROM conversations WHERE id = ?`, id).Scan(&pk)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return pk, err
}

// HasMessage says whether a conversation has a message of a time.
func (w *Writer) HasMessage(conversation, ts int64) bool {
	var found int
	return w.row(`SELECT 1 FROM messages WHERE conversation = ? AND ts = ?`, conversation, ts).Scan(&found) == nil
}
