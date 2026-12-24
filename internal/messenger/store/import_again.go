package store

import "context"

// A later export of a workspace brought over before: who its people were
// found to be, and what its messages say now.

// stepImportsAgain keeps with each person brought over whether an
// administrator said who they are, and the exports made of a workspace, with
// their files while they last.
var stepImportsAgain = `
ALTER TABLE import_id_map ADD COLUMN decided INTEGER NOT NULL DEFAULT 0;
` + tableWorkspaceExports + releaseTriggersSQL(workspaceExportPlace) + "\n"

// BroughtPerson is who someone of Slack's became here.
type BroughtPerson struct {
	ID string
	// Decided says an administrator said who they are, or that they are
	// nobody here but a name; else it is by their address, or for want of
	// anyone. Account says they have an account here, or had.
	Decided, Account bool
}

// BroughtPeople are a Slack team's people as they came, by their IDs there.
func (store *Store) BroughtPeople(ctx context.Context, team string) (map[string]BroughtPerson, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT m.source_id, m.target_id, m.decided, u.account_id IS NOT NULL FROM import_id_map AS m JOIN users AS u ON u.id = m.target_id
		WHERE m.source_team = ? AND m.target_kind = 'user'`, team)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	brought := map[string]BroughtPerson{}
	for rows.Next() {
		source, one := "", BroughtPerson{}
		if err := rows.Scan(&source, &one.ID, &one.Decided, &one.Account); err != nil {
			return nil, err
		}
		brought[source] = one
	}
	return brought, rows.Err()
}

// Decide notes that an administrator said who someone of Slack's is here.
func (w *Writer) Decide(team, source string) error {
	_, err := w.exec(`UPDATE import_id_map SET decided = 1 WHERE source_team = ? AND source_id = ? AND target_kind = 'user'`, team, source)
	return err
}

// RenewOld has a message brought over before say what a later export says of
// it: changed on Slack since, or read better now. One changed or hidden here
// stays as it is, and so does one of an earlier export than it came with.
func (w *Writer) RenewOld(message Old) error {
	blocks, bot := any(nil), any(nil)
	if message.Blocks != "" {
		blocks = message.Blocks
	}
	if message.Bot != "" {
		bot = message.Bot
	}
	var edited, editor any
	if message.EditedTS != 0 {
		edited = message.EditedTS
		if message.EditedBy != 0 {
			editor = message.EditedBy
		}
	}
	_, err := w.exec(`UPDATE messages SET text = ?3, search_terms = ?4, blocks = ?5, metadata = iif(subtype = ?6, metadata, nullif(?7, '')), subtype = ?6, bot = ?8,
			edited_ts = ?9, edited_by = ?10, marks = (marks & ~?11) | ?12
		WHERE conversation = ?1 AND ts = ?2 AND origin_ts = ts AND deleted_at IS NULL AND ifnull(edited_ts, 0) <= ifnull(?9, 0)
			AND (text != ?3 OR blocks IS NOT ?5 OR subtype != ?6 OR bot IS NOT ?8)
			AND instr(ifnull(metadata, ''), '"hidden_by"') = 0
			AND NOT EXISTS (SELECT 1 FROM message_edits AS e WHERE e.conversation = ?1 AND e.ts = ?2)`,
		message.Conversation, message.TS, message.Text, searchTerms(message.Text), blocks, message.Subtype, message.Metadata, bot, edited, editor, writtenMarks, textMarks(message.Text))
	return err
}

// NameBrought names someone brought over who came under their ID there for
// want of a name.
func (w *Writer) NameBrought(team, source, was, name string) error {
	for _, named := range []string{
		`UPDATE profiles SET real_name = ?3 WHERE real_name = ?2 AND user = (SELECT u.pk FROM users AS u JOIN import_id_map AS m ON m.target_id = u.id
			WHERE m.source_team = ?1 AND m.source_id = ?4 AND m.target_kind = 'user' AND u.account_id IS NULL)`,
		`UPDATE users SET tomb_name = ?3 WHERE tomb_name = ?2 AND account_id IS NULL AND id = (SELECT target_id FROM import_id_map
			WHERE source_team = ?1 AND source_id = ?4 AND target_kind = 'user')`,
	} {
		if _, err := w.exec(named, team, was, name, source); err != nil {
			return err
		}
	}
	return nil
}
