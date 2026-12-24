package v3

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"time"

	"leafen.org/leafen/internal/filetext"
	"leafen.org/leafen/internal/pdfpages"
	"leafen.org/leafen/internal/storedfiles"
)

// A file a password keeps shut shows nothing of what it holds to who hasn't
// the password, whoever may see the file. Its pages are drawn in the browser
// of someone who gave it, and what is drawn there stays there: the drive
// keeps no picture of such a content (takeThumbnail) and no pages of it
// (givePages), whichever client gives them. That is decided here alone, by
// the content itself.

// keptShut says whether a password keeps a content from who may see its file.
// One that can't be made out is taken as kept: all it costs is a picture.
func (api *API) keptShut(ctx context.Context, body *content) (bool, error) {
	opened, err := api.openPut(ctx, body)
	if err != nil {
		return false, err
	}
	defer opened.Close()
	size, err := opened.Seek(0, io.SeekEnd)
	if err != nil {
		return false, err
	}
	source := &archiveReader{from: opened}
	kept, err := filetext.Kept(source, size)
	if failed := source.storeFailed(); failed != nil {
		return false, failed
	}
	if err != nil {
		return true, nil
	}
	if kept != filetext.KeptEncrypted || size > pdfpages.BytesMost {
		return kept != filetext.KeptOpen, nil
	}
	// A PDF whose use alone is restricted opens for anyone.
	_, err = pdfpages.Pages(ctx, api.pdfIn(body))
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return err != nil, nil
}

// versionShut is keptShut of a version of a file; false where it has none of
// that name.
func (api *API) versionShut(ctx context.Context, fileID, revisionID string) (bool, error) {
	var blob string
	err := api.store.DB().QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ? AND file_id = ?`, revisionID, fileID).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return api.keptShut(ctx, &content{key: blob})
}

// heldBack says what whoever made a version of a file holds back of it
// (filetext.HeldBack): of a Hangul file saved for distribution its being
// changed, so no editor saves over it, which would let go of it all, and its
// being copied or printed from where they chose so. One that can't be made
// out isn't said to hold anything but what it says: its words can't be read
// either, which an export says, and no editor opens it.
func (api *API) heldBack(ctx context.Context, item *file, revisionID, mimeType string) (filetext.Held, error) {
	if kind := filetext.KindOf(mimeType, item.Name); kind != "hwp" && kind != "hwpx" {
		return filetext.Held{}, nil
	}
	var blob string
	err := api.store.DB().QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ? AND file_id = ?`, revisionID, item.ID).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return filetext.Held{}, nil
	}
	if err != nil {
		return filetext.Held{}, err
	}
	opened, err := api.openPut(ctx, &content{key: blob})
	if err != nil {
		return filetext.Held{}, err
	}
	defer opened.Close()
	size, err := opened.Seek(0, io.SeekEnd)
	if err != nil {
		return filetext.Held{}, err
	}
	source := &archiveReader{from: opened}
	held, _ := filetext.HeldBack(source, size)
	return held, source.storeFailed()
}

// savedForDistribution refuses an editor's save over such a file, or a copy
// it saves beside one: either would be the file with nothing held back. New
// content uploaded in its place, and an earlier version restored, are other
// files than it, and go in as over any.
var savedForDistribution = &apiError{status: http.StatusForbidden, reason: "savedForDistribution",
	message: "Whoever made this file saved it for distribution, which keeps it from being changed. It can be read, downloaded as it is and copied whole."}

// mayBeChanged refuses an editor what it would save of a file held back from
// being changed. It opens the content, which reads the database: outside a
// transaction.
func (api *API) mayBeChanged(ctx context.Context, item *file) error {
	held, err := api.heldBack(ctx, item, item.HeadRevision.String, item.MimeType)
	if err == nil && held.Changing {
		return savedForDistribution
	}
	return err
}

// shutLooks are what the drive keeps drawn of contents by those who opened
// them, gone through once for what was given before the drive asked whether a
// password keeps the content: each finds the next contents after one, by
// their names, and lets go of what was drawn of one.
var shutLooks = []struct{ name, next, letGo string }{
	{"thumbnails of contents kept shut", `SELECT DISTINCT blob FROM thumbnails WHERE file_id <> '' AND key IS NOT NULL AND blob > ? ORDER BY blob LIMIT ?`,
		`DELETE FROM thumbnails WHERE blob = ? AND file_id <> ''`},
	{"pages of contents kept shut", `SELECT DISTINCT r.blob FROM seen_pages g JOIN revisions r ON r.id = g.revision_id
		WHERE g.key IS NOT NULL AND r.blob > ? ORDER BY r.blob LIMIT ?`,
		`UPDATE seen_pages SET key = NULL, sheets = '', pages_all = 0 WHERE revision_id IN (SELECT id FROM revisions WHERE blob = ?)`},
}

// shutLooked stands for having looked at all of them: no content's name comes
// after it.
const shutLooked = "~"

// forgetShut goes through what is kept drawn of contents, once, and lets go of
// what a password keeps. It is the drive's upkeep's, which it goes on in from
// where it stopped; what is let go goes with the stored files' clean-up.
func (api *API) forgetShut(ctx context.Context, _ time.Time) error {
	if api.files == nil {
		return nil
	}
	db := api.store.DB()
	turns := newPace(ctx, db, &api.requests, 1, upkeepTurn)
	for _, look := range shutLooks {
		var from string
		if err := db.QueryRowContext(ctx, `SELECT at FROM upkeep_walks WHERE name = ?`, look.name).Scan(&from); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		for from != shutLooked {
			blobs, err := idsOf(ctx, db, look.next, from, turns.size())
			if err != nil {
				return err
			}
			if from = shutLooked; len(blobs) > 0 {
				from = blobs[len(blobs)-1]
			}
			for _, blob := range blobs {
				shut, err := api.keptShut(ctx, &content{key: blob})
				// A content that is gone says nothing of itself; one that can't
				// be read now is asked the next hour.
				if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, storedfiles.ErrKey) {
					return err
				}
				if !shut {
					continue
				}
				if _, err := db.ExecContext(ctx, look.letGo, blob); err != nil {
					return err
				}
			}
			if _, err := db.ExecContext(ctx, `INSERT INTO upkeep_walks (name, at) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET at = excluded.at`,
				look.name, from); err != nil {
				return err
			}
			if err := turns.next(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}
