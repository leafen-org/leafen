package v3

import (
	"context"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/filetext"
)

// Which files hold suggested edits — a Word file's tracked changes, an HWPX's,
// an OpenDocument text's —, as the original's followup:suggestions finds them:
// read with a version's words, and gone with the version that took or turned
// down the last of them. A version whose reading didn't look at all of it —
// larger than is read, stopped at a bound or failed part way —, or that
// couldn't be read, isn't taken for one that holds none: it waits in
// suggestions_unread as one not known, and a search for them that could find
// it says it is incomplete.

// suggestionTurn is how many files one turn reads again for them, and
// suggestionTries how often one whose content can't be reached is tried: one
// tried as often stays in suggestions_unread, as one not known, until a newer
// version is read.
const (
	suggestionTurn  = 20
	suggestionTries = 5
)

// suggestedSeen is what a version's reading told of its suggested edits:
// none, some, or not known.
type suggestedSeen int

const (
	seenNone suggestedSeen = iota
	seenSome
	seenUnknown
)

// seenIn is what was read of a version, failed when it couldn't be read: not
// known for a kind of file that may hold suggested edits.
func seenIn(read filetext.Reading, failed bool, mimeType, name string) suggestedSeen {
	switch {
	case read.Suggested && !failed:
		return seenSome
	case read.SuggestedUnseen || failed && filetext.NotesSuggested(filetext.KindOf(mimeType, name)):
		return seenUnknown
	}
	return seenNone
}

// keepSuggested keeps whether a version holds suggested edits, while it is
// still the file's.
func keepSuggested(ctx context.Context, q querier, fileID, revision string, seen suggestedSeen) error {
	if seen != seenSome {
		if _, err := q.ExecContext(ctx, `DELETE FROM file_suggestions WHERE file_id = ?`, fileID); err != nil {
			return err
		}
	}
	if seen == seenUnknown {
		_, err := q.ExecContext(ctx, `INSERT INTO suggestions_unread (file_id, failures) SELECT id, ? FROM files WHERE id = ? AND head_revision_id = ?
			ON CONFLICT (file_id) DO UPDATE SET failures = excluded.failures`, suggestionTries, fileID, revision)
		return err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM suggestions_unread WHERE file_id = ?`, fileID); err != nil {
		return err
	}
	if seen == seenNone {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO file_suggestions (file_id, revision_id) SELECT id, head_revision_id FROM files WHERE id = ? AND head_revision_id = ?
		ON CONFLICT (file_id) DO UPDATE SET revision_id = excluded.revision_id`, fileID, revision)
	return err
}

// readSuggestions reads again, a few at a time, the files whose words were read
// before suggested edits were looked for, saying whether more are left. It
// stands aside for people's requests between files.
func (api *API) readSuggestions(ctx context.Context) (bool, error) {
	if ExtractText == nil || api.files == nil {
		return false, nil
	}
	db := api.store.DB()
	rows, err := db.QueryContext(ctx, `SELECT u.file_id, f.name, f.mime_type, COALESCE(r.id, ''), COALESCE(r.blob, ''), COALESCE(r.size, 0)
		FROM suggestions_unread u JOIN files f ON f.id = u.file_id LEFT JOIN revisions r ON r.id = f.head_revision_id
		WHERE u.failures < ? ORDER BY u.failures LIMIT ?`, suggestionTries, suggestionTurn)
	if err != nil {
		return false, err
	}
	var all []pendingRead
	for rows.Next() {
		var p pendingRead
		if err := rows.Scan(&p.id, &p.name, &p.mimeType, &p.revision, &p.key, &p.size); err != nil {
			rows.Close()
			return false, err
		}
		all = append(all, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(all) == 0 {
		return false, err
	}
	until, turns := time.Now().Add(textSpan), newPace(ctx, db, &api.requests, 1, 1)
	for at, p := range all {
		if at > 0 {
			if time.Now().After(until) {
				return true, nil
			}
			if err := turns.next(ctx); err != nil {
				return true, err
			}
		}
		seen := seenNone
		switch {
		case p.key != "" && p.size > textMost:
			// Larger than is read: whether it holds any isn't known.
			seen = seenIn(filetext.Reading{}, true, p.mimeType, p.name)
		case p.key != "":
			within, cancel := context.WithTimeout(ctx, textWait)
			read, err := api.readText(within, p.key, p.mimeType, p.name)
			cancel()
			if ctx.Err() != nil {
				return true, ctx.Err()
			}
			var bad *unreadable
			if err != nil && !errors.As(err, &bad) {
				// Tried again in a later turn; tried as often as suggestionTries, it stays as one not known.
				if _, err := db.ExecContext(ctx, `UPDATE suggestions_unread SET failures = failures + 1 WHERE file_id = ?`, p.id); err != nil {
					return false, err
				}
				continue
			}
			seen = seenIn(read, err != nil, p.mimeType, p.name)
		}
		if err := keepSuggested(ctx, db, p.id, p.revision, seen); err != nil {
			return false, err
		}
	}
	return len(all) == suggestionTurn, nil
}

// suggestionsBehind says whether a search for suggested edits could find files
// not known yet to hold them or not — their words read before they were
// looked for, or whose reading couldn't tell —: the search, asked again with
// its suggested-edits terms taking those files, finds one.
func (api *API) suggestionsBehind(ctx context.Context, q querier, person member, list listing) (bool, error) {
	check := list
	check.q.args = slices.Clone(list.q.args)
	for _, at := range list.q.unknownAt {
		check.q.args[at] = 1
	}
	check.q.sql = "(" + list.q.sql + ") AND f.id IN (SELECT u.file_id FROM suggestions_unread u)"
	check.size, check.after, check.order = 1, nil, []orderTerm{{"modifiedTime", true}}
	ids, err := api.listIDs(ctx, q, person, check)
	return len(ids) > 0, err
}

// suggestions selects what holds suggested edits and the person may edit, as
// the original's followup:suggestions does.
func (parser *queryParser) suggestions() (string, error) {
	parser.suggested = true
	// Its argument, 0, takes the files not known as well when suggestionsBehind makes it 1.
	parser.unknownAt = append(parser.unknownAt, len(parser.args))
	parser.args = append(parser.args, 0)
	return parser.whereSharingShows(`(f.id IN (SELECT e.file_id FROM file_suggestions e WHERE e.revision_id = f.head_revision_id)
		OR ? AND f.id IN (SELECT u.file_id FROM suggestions_unread u))`)
}
