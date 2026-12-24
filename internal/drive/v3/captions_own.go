package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/language"

	"leafen.org/leafen/internal/drive/guarded"
	"leafen.org/leafen/internal/drive/mediafacts"
)

// What a film was saved with itself: its caption tracks, which join those
// people give it, to be turned off, renamed or deleted as any other, and its
// chapters. They are read beside the requests, one film at a time, once for
// each version put in: nobody opening a film waits for it. A new version's
// tracks take the place of the last's; one a person changed is theirs, and
// stays, and one they deleted doesn't come back with the same version. Nothing
// of the film itself changes by it: not when it was changed, nor its versions.

// ownTries is how many times a film that can't be read is tried.
const ownTries = 3

// owning is the reading of films as it goes.
type owning struct {
	sync.Mutex
	busy, again bool
}

// wantParts has what a film's new version was saved with read.
func wantParts(ctx context.Context, q querier, fileID, mimeType string) error {
	if !mediafacts.ReadsFilm(mimeType) {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO film_parts (file_id) VALUES (?) ON CONFLICT (file_id) DO UPDATE SET waits = 1, tries = 0`, fileID)
	return err
}

// filmParts gives the chapters a film was saved with, and whether they and its
// tracks are still being read; those of a film asked for are read first.
func (api *API) filmParts(ctx context.Context, item *file) ([]chapterWire, bool, error) {
	chapters := []chapterWire{}
	if !item.HeadRevision.Valid || !mediafacts.ReadsFilm(item.MimeType) || api.files == nil {
		return chapters, false, nil
	}
	var revision, kept string
	var waits bool
	var tries int
	err := api.store.DB().QueryRowContext(ctx, `SELECT revision_id, chapters, waits, tries FROM film_parts WHERE file_id = ?`, item.ID).
		Scan(&revision, &kept, &waits, &tries)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return nil, false, err
	case err == nil && revision == item.HeadRevision.String:
		return chapters, false, json.Unmarshal([]byte(kept), &chapters)
	case err == nil && waits && tries >= ownTries:
		// One that couldn't be read is tried once more for whoever opens it, who isn't told to wait.
		_, err = api.store.DB().ExecContext(ctx, `UPDATE film_parts SET tries = ? WHERE file_id = ? AND waits = 1`, ownTries-1, item.ID)
		api.readFilmsSoon()
		return chapters, false, err
	}
	if _, err := api.store.DB().ExecContext(ctx, `INSERT INTO film_parts (file_id, tries) VALUES (?, -1)
		ON CONFLICT (file_id) DO UPDATE SET waits = 1, tries = MIN(tries, -1)`, item.ID); err != nil {
		return nil, false, err
	}
	api.readFilmsSoon()
	return chapters, true, nil
}

// readFilmsSoon reads the films that wait beside whatever asked, one at a
// time, a failure or a panic in it reaching no one.
func (api *API) readFilmsSoon() {
	if api.files == nil {
		return
	}
	api.owning.Lock()
	defer api.owning.Unlock()
	if api.owning.busy {
		api.owning.again = true
		return
	}
	api.owning.busy = true
	go func() {
		defer func() {
			if guarded.Note("reading what films were saved with", recover()) {
				api.owning.Lock()
				api.owning.busy = false
				api.owning.Unlock()
			}
		}()
		for {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			more, err := api.readFilm(ctx)
			cancel()
			api.owning.Lock()
			if err != nil || !more && !api.owning.again {
				api.owning.busy = false
				api.owning.Unlock()
				return
			}
			api.owning.again = false
			api.owning.Unlock()
		}
	}()
}

// readFilm reads the next film that waits, saying whether there was one.
func (api *API) readFilm(ctx context.Context) (bool, error) {
	var id, revision, blob, author, made string
	var size int64
	db := api.store.DB()
	err := db.QueryRowContext(ctx, `SELECT p.file_id, r.id, r.blob, r.size, COALESCE(r.last_modifying_user_id, ''), r.modified_time
		FROM film_parts p JOIN files f ON f.id = p.file_id JOIN revisions r ON r.id = f.head_revision_id
		WHERE p.waits = 1 AND p.tries < ? ORDER BY p.tries, p.file_id LIMIT 1`, ownTries).Scan(&id, &revision, &blob, &size, &author, &made)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Counted before it is read: one that brings the server down isn't read forever.
	if _, err := db.ExecContext(ctx, `UPDATE film_parts SET tries = MAX(tries, 0) + 1 WHERE file_id = ?`, id); err != nil {
		return false, err
	}
	content, err := api.openContent(ctx, blob)
	if err != nil {
		slog.WarnContext(ctx, "drive: a film's own captions weren't read", "file", id, "error", err)
		return true, nil
	}
	found, err := mediafacts.ReadWithin(&archiveReader{from: content}, size)
	content.Close()
	if err != nil {
		slog.WarnContext(ctx, "drive: a film's own captions weren't read", "file", id, "error", err)
		return true, nil
	}
	return true, api.takeParts(ctx, id, revision, author, made, found)
}

// takeParts keeps what a film's version was saved with, unless another was
// put in meanwhile, which waits in its turn.
func (api *API) takeParts(ctx context.Context, fileID, revision, author, made string, found mediafacts.Within) error {
	chapters := []chapterWire{}
	for _, chapter := range found.Chapters {
		chapters = append(chapters, chapterWire{StartMillis: chapter.At, Title: chapter.Title})
	}
	kept, err := json.Marshal(chapters)
	if err != nil {
		return err
	}
	return inTransaction(ctx, api.store.DB(), func(tx querier) error {
		// The version it was read of already: nothing of it changes, what people did with its tracks least.
		same, err := tx.ExecContext(ctx, `UPDATE film_parts SET waits = 0, tries = 0 WHERE file_id = ? AND revision_id = ?`, fileID, revision)
		if err != nil {
			return err
		}
		if done, err := same.RowsAffected(); err != nil || done > 0 {
			return err
		}
		taken, err := tx.ExecContext(ctx, `UPDATE film_parts SET revision_id = ?1, chapters = ?2, waits = 0, tries = 0
			WHERE file_id = ?3 AND EXISTS (SELECT 1 FROM files f WHERE f.id = ?3 AND f.head_revision_id = ?1)`, revision, string(kept), fileID)
		if err != nil {
			return err
		}
		if now, err := taken.RowsAffected(); err != nil || now == 0 {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM caption_tracks WHERE file_id = ? AND own = 1`, fileID); err != nil {
			return err
		}
		for index, track := range found.Tracks {
			content := track.WebVTT()
			for len(content) > captionLimit && len(track.Cues) > 1 {
				track.Cues = track.Cues[:len(track.Cues)*3/4]
				content = track.WebVTT()
			}
			// One with no title of its own is told from the others by its place in the film.
			name := track.Name
			if name == "" || utf8.RuneCountInString(name) > captionTitleLimit {
				name = strconv.Itoa(index + 1)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO caption_tracks (id, file_id, language, name, file_name, format,
				content, enabled, author_id, created_time, modified_time, own) VALUES (?, ?, ?, ?, '', 'vtt', ?, 1, ?, ?, ?, 1)`,
				NewID(), fileID, languageTag(track.Language), name, content, author, made, made); err != nil {
				return err
			}
		}
		return nil
	})
}

// languageTag is a film's name for a language as BCP 47 writes it, "ko" for
// its "kor"; "und" for one it leaves unsaid or that is none.
func languageTag(said string) string {
	if tag, err := language.Parse(said); err == nil && captionLanguage.MatchString(tag.String()) {
		return tag.String()
	}
	return "und"
}
