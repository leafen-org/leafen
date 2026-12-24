package v3

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"leafen.org/leafen/internal/drive/wopi"
)

// What an editor puts in the drive through the WOPI host: its saves, a
// version it restores, a copy beside the file, the file's name and its place
// in the trash — each under the lock the editor holds (editor.go).

// PutFile saves new content as the file's new version: under the editor's
// lock, or with no lock on an empty file, as WOPI allows. The content is
// stored first, outside the change's transaction — storing it reads and
// writes the database, which one transaction at a time holds — between a
// check of the lock and the change, which checks it again.
func (api *API) PutFile(ctx context.Context, token, fileID, lock string, body io.Reader, size int64, request *http.Request) (string, error) {
	// The version the editor's content grew from: another newest meanwhile,
	// put there outside the editor, isn't saved over unseen.
	// Collabora Online says the same by the time it knew the file by.
	grewFrom, knew := request.Header.Get("X-Leafen-Over"), request.Header.Get("X-COOL-WOPI-Timestamp")
	holds := func(tx *sql.Tx, item *file) error {
		if err := api.holdsFile(ctx, tx, item, lock); err != nil {
			return err
		}
		if grewFrom != "" && item.HeadRevision.Valid && item.HeadRevision.String != grewFrom || knew != "" && !sameTime(knew, item.Modified) {
			return &wopi.NewerVersion{Current: item.HeadRevision.String}
		}
		return nil
	}
	var over *file
	if err := api.writing(ctx, token, fileID, func(tx *sql.Tx, _ member, item *file, _ string) error {
		over = item
		return holds(tx, item)
	}); err != nil {
		return "", err
	}
	if err := api.mayBeChanged(ctx, over); err != nil {
		return "", err
	}
	mimeType, name := over.MimeType, over.Name
	kind := savedKind
	if savesByItself(request.Header) {
		kind = autosavedKind
	}
	if from := request.Header.Get("X-Leafen-Difference-From"); from != "" {
		joined, whole, err := api.addedTo(ctx, fileID, from, body)
		if err != nil {
			return "", err
		}
		defer joined.Close()
		body, size = joined, whole
	}
	// A Hangul file says which of its two forms it is by its first bytes:
	// one saved in the other form takes that form's type and ending with the
	// save, never holding one form under the other's name.
	buffered := bufio.NewReader(body)
	head, _ := buffered.Peek(formBytes)
	mimeType = hangulForm(mimeType, head)
	stored, err := api.putContent(request, buffered, size, mimeType, withEnding(name, mimeType))
	if err != nil {
		return "", err
	}
	stored.locale = localeSaid(request.Header, mimeType)
	var version string
	same := false
	err = api.writing(ctx, token, fileID, func(tx *sql.Tx, person member, item *file, role string) error {
		if err := holds(tx, item); err != nil {
			return err
		}
		version, same, err = api.saveFromEditor(ctx, tx, person, item, role, stored, mimeType, kind)
		return err
	})
	if err == nil && kind == autosavedKind {
		api.indexIn(textAfterAutosave)
	}
	// Pieces stored for nothing go, outside the transaction: letting them go
	// reads and writes the database too.
	if err != nil || same {
		api.letGo(request, stored)
	}
	return version, err
}

// savesByItself says whether an editor saves what its person hasn't asked it
// to: Leafen's own say so, and Collabora Online in its way.
func savesByItself(header http.Header) bool {
	return header.Get("X-Leafen-Autosave") == "1" || header.Get("X-COOL-WOPI-IsAutosave") == "true" || header.Get("X-LOOL-WOPI-IsAutosave") == "true"
}

// sameTime says whether two times, as an answer and a request write them, are one.
func sameTime(one, other string) bool {
	a, errA := time.Parse(time.RFC3339Nano, one)
	b, errB := time.Parse(time.RFC3339Nano, other)
	return errA == nil && errB == nil && a.Equal(b)
}

// holdsFile refuses a change of content by an editor that doesn't hold the
// file: one whose lock isn't the file's, or with no lock on a file that has
// content.
func (api *API) holdsFile(ctx context.Context, tx *sql.Tx, item *file, lock string) error {
	current, err := api.currentLock(ctx, tx, item.ID, lock)
	if err != nil {
		return err
	}
	empty := !item.Size.Valid || item.Size.Int64 == 0
	if current != lock || current == "" && !empty {
		return &wopi.LockMismatch{Current: current}
	}
	return nil
}

// saveFromEditor writes content an editor saved, or a version it restores,
// as the file's newest version, in the type given. Content the file already
// holds, in the locale it has, leaves it as it is (same): Save pressed with
// nothing changed makes no new version. An editor that saves by itself (autosaved) every few
// seconds makes one version of a stretch of work: each such save takes the
// place of the one before, the person's own, for half an hour from the
// version's start. A version the person saved, restored, named or keeps
// forever, or one an approval is of, is never taken the place of, nor one of
// a workbook in another locale.
func (api *API) saveFromEditor(ctx context.Context, tx *sql.Tx, person member, item *file, role string, stored *content,
	mimeType, kind string) (version string, same bool, err error) {
	locale := stored.localeWith(item.AppProperties)
	if item.SHA256.Valid && item.SHA256.String == stored.sha256 && item.Size.Valid && item.Size.Int64 == stored.size && locale == localeKept(item.AppProperties) {
		if kind == savedKind {
			// Saved by itself already, what the person saves now stays.
			_, err = tx.ExecContext(ctx, `UPDATE revisions SET save_kind = ? WHERE id = ? AND save_kind = ?`, savedKind, item.HeadRevision, autosavedKind)
		}
		return item.HeadRevision.String, true, err
	}
	// The file as it was before an editor first saved it is kept forever,
	// so it can always be gone back to; later versions go as any do.
	if _, err := tx.ExecContext(ctx, `UPDATE revisions SET keep_forever = 1 WHERE id = ?
		AND NOT EXISTS (SELECT 1 FROM revisions WHERE file_id = ? AND editor_saved = 1)`, item.HeadRevision, item.ID); err != nil {
		return "", false, err
	}
	begun, over := Now(), ""
	if kind != restoredKind {
		since := time.Now().Add(-autosavedFor).UTC().Format(timeLayout)
		var started string
		err := tx.QueryRowContext(ctx, `SELECT begun_time FROM revisions r WHERE id = ? AND save_kind = ? AND keep_forever = 0 AND name = ''
			AND last_modifying_user_id = ? AND begun_time > ? AND NOT EXISTS (SELECT 1 FROM approvals a WHERE a.file_id = r.file_id
				AND (a.approved_revision_id = r.id OR a.create_time >= r.received_time))
			AND NOT EXISTS (SELECT 1 FROM published_files p WHERE p.revision_id = r.id AND p.live = 1) AND locale = ?`,
			item.HeadRevision, autosavedKind, person.UserID, since, locale).Scan(&started)
		if err == nil {
			begun, over = started, item.HeadRevision.String
		} else if !errors.Is(err, sql.ErrNoRows) {
			return "", false, err
		}
	}
	added := stored.size
	if item.Size.Valid {
		added -= item.Size.Int64
	}
	wanted := metadata{}
	if mimeType != item.MimeType {
		name := withEnding(item.Name, mimeType)
		wanted.MimeType, wanted.Name = &mimeType, &name
	}
	if err := api.applyUpdate(ctx, tx, person, item, role, wanted, "", "", stored); err != nil {
		return "", false, err
	}
	if err := api.roomFor(ctx, tx, item.ID, added); err != nil {
		return "", false, err
	}
	if err := askPagesOnSave(ctx, tx, item, mimeType, stored.size); err != nil {
		return "", false, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT head_revision_id FROM files WHERE id = ?`, item.ID).Scan(&version); err != nil {
		return "", false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE revisions SET editor_saved = 1, save_kind = ?, begun_time = ? WHERE id = ?`, kind, begun, version); err != nil {
		return "", false, err
	}
	if kind == autosavedKind {
		_, err = tx.ExecContext(ctx, `UPDATE text_pending SET retry_after = ? WHERE file_id = ? AND retry_after = ''`,
			time.Now().Add(textAfterAutosave).UTC().Format(timeLayout), item.ID)
	} else {
		_, err = tx.ExecContext(ctx, readTextNow, item.ID)
	}
	if err != nil || over == "" {
		return version, false, err
	}
	// The save before goes — through the vault's keeping, as every version
	// that goes (dropRevisions) —, and with it what told of it: one version is
	// one edit among the file's activities and one entry of the change log.
	// An entry that also tells someone the file left their sight (a folder it
	// left, a permission taken off it) stays, for them to hear it removed.
	if err := api.dropRevisions(ctx, tx, []string{over}, time.Now()); err != nil {
		return "", false, err
	}
	for _, step := range []struct {
		statement string
		args      []any
	}{
		{`DELETE FROM activities WHERE file_id = ? AND actor_id = ? AND action = 'edit' AND time >= ?
			AND id < (SELECT MAX(id) FROM activities WHERE file_id = ? AND action = 'edit')`, []any{item.ID, person.UserID, begun, item.ID}},
		{`DELETE FROM changes WHERE file_id = ? AND change_type = 'file' AND removed = 0 AND time >= ? AND left_parent IS NULL
			AND taken_from IS NULL AND change_id < (SELECT MAX(change_id) FROM changes WHERE file_id = ?)`, []any{item.ID, begun, item.ID}},
	} {
		if _, err := tx.ExecContext(ctx, step.statement, step.args...); err != nil {
			return "", false, err
		}
	}
	return version, false, nil
}

// readTextNow lets the words of a file's current version be read at once,
// where an automatic save put it off.
const readTextNow = `UPDATE text_pending SET retry_after = '' WHERE file_id = ? AND failures = 0`

// RestoreVersion makes one of the file's versions its newest again, under
// the editor's lock: the version's own bytes, which the drive holds, so a
// large file goes back as fast as a small one. The versions before stay.
func (api *API) RestoreVersion(ctx context.Context, token, fileID, lock, revisionID string) (string, error) {
	// find is the version under the lock, in a change's transaction.
	find := func(tx *sql.Tx, item *file) (*revisionRow, error) {
		if err := api.holdsFile(ctx, tx, item, lock); err != nil {
			return nil, err
		}
		found, err := scanRevision(tx.QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, fileID, revisionID))
		if errors.Is(err, sql.ErrNoRows) {
			return nil, wopi.ErrNotFound
		}
		return found, err
	}
	var found *revisionRow
	if err := api.writing(ctx, token, fileID, func(tx *sql.Tx, _ member, item *file, _ string) (err error) {
		found, err = find(tx, item)
		return err
	}); err != nil {
		return "", err
	}
	// Its form is read outside a transaction: opening content reads the
	// database, which one transaction at a time holds.
	mimeType := api.formOf(ctx, found)
	var version string
	err := api.writing(ctx, token, fileID, func(tx *sql.Tx, person member, item *file, role string) error {
		found, err := find(tx, item)
		if err != nil {
			return err
		}
		version, _, err = api.saveFromEditor(ctx, tx, person, item, role, found.content(mimeType), mimeType, restoredKind)
		return err
	})
	return version, err
}

// RenameFile renames the file, keeping its extension, under the lock.
func (api *API) RenameFile(ctx context.Context, token, fileID, lock, name string) (string, error) {
	var final string
	err := api.writing(ctx, token, fileID, func(tx *sql.Tx, person member, item *file, role string) error {
		current, err := api.currentLock(ctx, tx, fileID, lock)
		if err != nil {
			return err
		}
		if current != "" && current != lock {
			return &wopi.LockMismatch{Current: current}
		}
		if strings.TrimSpace(name) == "" {
			return &wopi.InvalidName{Reason: "The name is empty."}
		}
		final = strings.TrimSpace(name) + path.Ext(item.Name)
		return api.applyUpdate(ctx, tx, person, item, role, metadata{fileChangeWire: fileChangeWire{Name: &final}}, "", "", nil)
	})
	return strings.TrimSuffix(final, path.Ext(final)), err
}

// DeleteFile puts the file in the trash, as the drive deletes.
func (api *API) DeleteFile(ctx context.Context, token, fileID string) error {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	person, item, role, err := api.editorPerson(ctx, tx, token, fileID)
	if err != nil {
		return err
	}
	if current, err := api.currentLock(ctx, tx, fileID, ""); err != nil || current != "" {
		if err != nil {
			return err
		}
		return &wopi.LockMismatch{Current: current}
	}
	if err := api.trash(ctx, tx, person, item, role); err != nil {
		return wopi.ErrNotAllowed
	}
	return tx.Commit()
}

// formBytes is how much of a Hangul file tells its form.
const formBytes = 4

// hangulForm is the type of a Hangul file by its first bytes — a ZIP is an
// HWPX file, an OLE compound file an HWP — and any other type as it is.
func hangulForm(mimeType string, head []byte) string {
	if mimeType != officeTypes[".hwp"] && mimeType != officeTypes[".hwpx"] {
		return mimeType
	}
	switch {
	case bytes.HasPrefix(head, []byte("PK\x03\x04")):
		return officeTypes[".hwpx"]
	case bytes.HasPrefix(head, []byte{0xd0, 0xcf, 0x11, 0xe0}):
		return officeTypes[".hwp"]
	}
	return mimeType
}

// formOf is a version's type: as it was recorded, or for a Hangul file as
// its bytes say.
func (api *API) formOf(ctx context.Context, r *revisionRow) string {
	if r.mimeType != officeTypes[".hwp"] && r.mimeType != officeTypes[".hwpx"] {
		return r.mimeType
	}
	opened, err := api.openContent(ctx, r.key)
	if err != nil {
		return r.mimeType
	}
	defer opened.Close()
	head := make([]byte, formBytes)
	n, _ := io.ReadFull(opened, head)
	return hangulForm(r.mimeType, head[:n])
}

// withEnding is a Hangul file's name with the ending of its type, where the
// name ends in the other form's.
func withEnding(name, mimeType string) string {
	ending := path.Ext(name)
	for _, form := range []string{".hwp", ".hwpx"} {
		if officeTypes[form] == mimeType && !strings.EqualFold(ending, form) &&
			(strings.EqualFold(ending, ".hwp") || strings.EqualFold(ending, ".hwpx")) {
			return strings.TrimSuffix(name, ending) + form
		}
	}
	return name
}
