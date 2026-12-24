package v3

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"slices"
	"time"

	"leafen.org/leafen/internal/drive/store"
	"leafen.org/leafen/internal/filetext"
)

// The words of files, read for search out of their current versions after
// they come, beside the requests that bring them.

// ExtractText reads the text out of a file's bytes for search, as the
// server's documents do; nil until the server hands its reader over, and
// then an item is found by its name and description only.
var ExtractText func(ctx context.Context, mimeType, name string, source io.ReaderAt, size int64) (filetext.Reading, error)

// textTries is how often a file's text is tried before it is kept as one
// that couldn't be read; each try waits longer (textRetry).
const textTries = 5

func textRetry(failures int) time.Duration {
	return time.Duration(1<<min(failures, 10)) * time.Minute
}

// textMost is the largest file whose text is read, textTurn how many files'
// text one pass reads, textSpan how long it goes on before the notices and
// the changes that came meanwhile have their turn, and textWait the longest
// one file is waited for, past the reader's own limits (filetext): a file
// that takes longer counts as one that couldn't be read this time.
const (
	textMost = 64 << 20
	textTurn = 20
	textSpan = time.Minute
	textWait = 3 * time.Minute
)

// textReaders are how many files are read for their words at once, however
// many ask — the search's own reading, and each export: each reading runs a
// reader of its own, which holds the whole file.
var textReaders = make(chan struct{}, 2)

// pendingRead is a file whose current version's words aren't read yet.
type pendingRead struct {
	id, name, mimeType, revision, key string
	size                              int64
	failures                          int
	// after is what an app's file waits behind, 0 for a person's (afterPeople).
	after int
}

// afterPeople is added to the failures of an app's file (place.go) while its
// words wait to be read: it is found by its name alone, and only a data
// protection rule that asks what a file says has them read, once no file of a
// person's waits.
const afterPeople = 100

// nextTexts are the next files to read, those tried least first, and of
// those tried before only ones due again. They are picked from the pending
// alone, in their index's order, so picking a few reads a few however many
// wait; the files gone since, or with no version any more, are let go.
func (api *API) nextTexts(ctx context.Context, db *store.DB) ([]pendingRead, error) {
	failed, now := map[string]int{}, Now()
	var ids []string
	after := 0
	for ; after <= afterPeople && len(ids) == 0; after += afterPeople {
		for tried := after; tried < after+textTries && len(ids) < textTurn; tried++ {
			due, err := idsOf(ctx, db, `SELECT file_id FROM text_pending INDEXED BY text_pending_next WHERE failures = ? AND retry_after <= ?
				ORDER BY retry_after LIMIT ?`, tried, now, textTurn-len(ids))
			if err != nil {
				return nil, err
			}
			for _, id := range due {
				failed[id] = tried
			}
			ids = append(ids, due...)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT f.id, f.name, f.mime_type, r.id, r.blob, r.size, EXISTS (SELECT 1 FROM drives d WHERE d.id = f.drive_id AND d.app_id IS NOT NULL)
		FROM json_each(?) j JOIN files f ON f.id = j.value JOIN revisions r ON r.id = f.head_revision_id ORDER BY j.key`, listed(ids))
	if err != nil {
		return nil, err
	}
	var all []pendingRead
	var apps []string
	for rows.Next() {
		var p pendingRead
		var app bool
		if err := rows.Scan(&p.id, &p.name, &p.mimeType, &p.revision, &p.key, &p.size, &app); err != nil {
			rows.Close()
			return nil, err
		}
		p.failures = failed[p.id]
		delete(failed, p.id)
		if p.failures >= afterPeople {
			p.failures, p.after = p.failures-afterPeople, afterPeople
		} else if app {
			apps = append(apps, p.id)
			continue
		}
		all = append(all, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for id := range failed {
		if _, err := db.ExecContext(ctx, `DELETE FROM text_pending WHERE file_id = ?`, id); err != nil {
			return nil, err
		}
	}
	if err := api.putOffApps(ctx, db, apps); err != nil {
		return nil, err
	}
	if len(all) == 0 {
		// All of these were gone, or are apps': the ones after them are next.
		return api.nextTexts(ctx, db)
	}
	return all, nil
}

// putOffApps has apps' files read after people's, where a data protection rule
// asks what files say, or not at all.
func (api *API) putOffApps(ctx context.Context, db *store.DB, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	reads, err := api.rulesReadFiles(ctx)
	if err != nil {
		return err
	}
	if reads {
		_, err = db.ExecContext(ctx, `UPDATE text_pending SET failures = failures + ? WHERE failures < ? AND file_id IN (SELECT value FROM json_each(?))`,
			afterPeople, afterPeople, listed(ids))
		return err
	}
	_, err = db.ExecContext(ctx, `DELETE FROM text_pending WHERE file_id IN (SELECT value FROM json_each(?))`, listed(ids))
	return err
}

// rulesReadFiles says whether a data protection rule that holds asks what
// files say.
func (api *API) rulesReadFiles(ctx context.Context) (bool, error) {
	rules, _, err := api.protections(ctx)
	return err == nil && slices.ContainsFunc(rules, func(rule *protectionRule) bool {
		return rule.State == ruleActive && rule.condition.Reads("body", "all_content", "suggestion")
	}), err
}

// readTexts reads the text of files whose current version has none read
// yet, a few at a time, and writes them to the index again, saying whether
// more are left: for as long as a turn goes on, looked at between files, so
// one that takes long ends its turn and not the work.
func (api *API) readTexts(ctx context.Context) (bool, error) {
	if ExtractText == nil || api.files == nil {
		return false, nil
	}
	if api.searchIndex() == nil {
		return false, nil
	}
	db, until := api.store.DB(), time.Now().Add(textSpan)
	all, err := api.nextTexts(ctx, db)
	if err != nil {
		return false, err
	}
	for at, p := range all {
		if at > 0 && time.Now().After(until) {
			return true, nil
		}
		// A file larger than the text read from one isn't read: its name is what search finds, and whether it holds
		// suggested edits isn't known.
		if p.size > textMost {
			if err := keepSuggested(ctx, db, p.id, p.revision, seenIn(filetext.Reading{}, true, p.mimeType, p.name)); err != nil {
				return false, err
			}
			if err := settleText(ctx, db, p); err != nil {
				return false, err
			}
			continue
		}
		within, cancel := context.WithTimeout(ctx, textWait)
		read, readErr := api.readText(within, p.key, p.mimeType, p.name)
		cancel()
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		var bad *unreadable
		if readErr != nil && (p.failures+1 < textTries || !errors.As(readErr, &bad)) {
			// Not read: tried again later, unless a newer version came
			// meanwhile. One whose content can't be reached is never given up.
			if _, err := db.ExecContext(ctx, `UPDATE text_pending SET failures = ?, retry_after = ? WHERE file_id = ?
				AND (SELECT head_revision_id FROM files WHERE id = ?) = ?`, p.after+min(p.failures+1, textTries-1),
				time.Now().Add(textRetry(p.failures)).UTC().Format(timeLayout), p.id, p.id, p.revision); err != nil {
				return false, err
			}
			continue
		}
		if err := api.keepText(ctx, p, read, readErr != nil); err != nil {
			return false, err
		}
	}
	return len(all) == textTurn, nil
}

// keepText keeps what was read of a version: its words, whether they stop
// short of the rest, or that it couldn't be read. The search finds the file
// by them from here on, and an export gives them (exportFile); whether it holds
// suggested edits is kept beside them (suggestions.go).
func (api *API) keepText(ctx context.Context, p pendingRead, read filetext.Reading, failed bool) error {
	db := api.store.DB()
	// Only while the version is still the file's.
	kept, err := db.ExecContext(ctx, `INSERT INTO file_texts (file_id, revision_id, text, cut, failed)
		SELECT id, head_revision_id, ?, ?, ? FROM files WHERE id = ? AND head_revision_id = ?
		ON CONFLICT (file_id) DO UPDATE SET revision_id = excluded.revision_id, text = excluded.text, cut = excluded.cut,
		failed = excluded.failed`, read.Text, boolInt(read.Cut), boolInt(failed), p.id, p.revision)
	if err != nil {
		return err
	}
	if count, _ := kept.RowsAffected(); count == 0 {
		return nil
	}
	if err := keepSuggested(ctx, db, p.id, p.revision, seenIn(read, failed, p.mimeType, p.name)); err != nil {
		return err
	}
	if index := api.searchIndex(); index != nil {
		if err := api.reindex(ctx, index, p.id); err != nil {
			return err
		}
	}
	return settleText(ctx, db, p)
}

// settleText lets go of a file that was read, unless a newer version came meanwhile.
func settleText(ctx context.Context, db *store.DB, p pendingRead) error {
	_, err := db.ExecContext(ctx, `DELETE FROM text_pending WHERE file_id = ? AND (SELECT head_revision_id FROM files WHERE id = ?) = ?`,
		p.id, p.id, p.revision)
	return err
}

// keptText is what was read of a version before, when it was.
func keptText(ctx context.Context, db *store.DB, fileID, revisionID string) (text string, cut, failed, found bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT text, cut, failed FROM file_texts WHERE file_id = ? AND revision_id = ?`, fileID, revisionID).
		Scan(&text, &cut, &failed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, false, false, nil
	}
	return text, cut, failed, err == nil, err
}

// textOf is an item's words for an export: what was read of its current
// version before, or else read now and kept for the next who asks and for
// the search.
func (api *API) textOf(ctx context.Context, item *file) (string, bool, error) {
	db, revision := api.store.DB(), item.HeadRevision.String
	look := func() (string, bool, bool, error) {
		text, cut, failed, found, err := keptText(ctx, db, item.ID, revision)
		if found && failed {
			err = &unreadable{errors.New("couldn't be read before")}
		}
		return text, cut, found, err
	}
	if text, cut, found, err := look(); found || err != nil {
		return text, cut, err
	}
	p := pendingRead{id: item.ID, name: item.Name, mimeType: item.MimeType, revision: revision}
	if err := db.QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, revision).Scan(&p.key); err != nil {
		return "", false, err
	}
	release, err := takeReader(ctx)
	if err != nil {
		return "", false, err
	}
	defer release()
	// Another who waited for a reader may have read it meanwhile.
	if text, cut, found, err := look(); found || err != nil {
		return text, cut, err
	}
	read, err := api.readNow(ctx, p.key, p.mimeType, p.name)
	var bad *unreadable
	if err != nil && !errors.As(err, &bad) {
		return "", false, err
	}
	if bad == nil {
		if err := api.keepText(ctx, p, read, false); err != nil {
			return "", false, err
		}
	}
	return read.Text, read.Cut, err
}

func takeReader(ctx context.Context) (func(), error) {
	select {
	case textReaders <- struct{}{}:
		return func() { <-textReaders }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// readText reads a file's text, once a reader is free (textReaders).
func (api *API) readText(ctx context.Context, key, mimeType, name string) (filetext.Reading, error) {
	release, err := takeReader(ctx)
	if err != nil {
		return filetext.Reading{}, err
	}
	defer release()
	return api.readNow(ctx, key, mimeType, name)
}

// readNow reads a file's text, an error for one that couldn't be read — its
// content, or the reader on it — not an empty text.
func (api *API) readNow(ctx context.Context, key, mimeType, name string) (filetext.Reading, error) {
	// A text file's words are its content.
	if plainText(mimeType) {
		text, cut, err := api.readPlain(ctx, key)
		return filetext.Reading{Text: text, Cut: cut}, err
	}
	reader, err := api.openContent(ctx, key)
	if err != nil {
		return filetext.Reading{}, err
	}
	defer reader.Close()
	size, err := reader.Seek(0, io.SeekEnd)
	if err != nil {
		return filetext.Reading{}, err
	}
	// Handed on as it is read, none of it held here: a ZIP of pictures is
	// large and says little.
	source := &archiveReader{from: reader}
	read, err := ExtractText(ctx, mimeType, name, source, size)
	if failed := source.storeFailed(); failed != nil {
		return filetext.Reading{}, failed
	}
	if err != nil && ctx.Err() == nil {
		err = &unreadable{err}
	}
	return read, err
}

// unreadable is why the reader couldn't read a file whose bytes it had: the
// file is damaged, protected with a password or not what its name says,
// which trying again doesn't change.
type unreadable struct{ why error }

func (err *unreadable) Error() string { return err.why.Error() }
func (err *unreadable) Unwrap() error { return err.why }
