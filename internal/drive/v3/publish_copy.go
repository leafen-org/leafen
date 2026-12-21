package v3

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"leafen.org/leafen/internal/drive/webcopy"
)

// The copies published files are read from. A file's page on the web is
// drawn in its reader's browser, with no sign-in, from bytes the server gives
// it: they are a copy's that holds what the page shows (package webcopy),
// made the first time someone reads that version and kept for the next. A
// file no copy can be made of isn't shown.

const (
	// copyWait is how long a reader waits for a copy, and copyAgain how long
	// one that couldn't be made in its time is left before it is tried again.
	copyWait  = 25 * time.Second
	copyAgain = time.Hour
	// sheetsNamedMost is the most sheets named as published, and sheetNamedLongest
	// the longest name of one.
	sheetsNamedMost   = 1000
	sheetNamedLongest = 255
)

// Why a content has no copy, as it is kept.
const (
	copyUnsupported = "unsupported"
	copyNothing     = "nothing"
	copyTooLarge    = "large"
)

// copiesAtOnce is how many copies are made at once: whoever has an address
// can have one made.
const copiesAtOnce = 2

var (
	// copying makes a copy once however many ask for it; copyTurns let
	// copiesAtOnce be made at a time, and copyTurnsOf one at a time of what
	// one person published, so that what one person publishes, however long
	// each copy of it takes to fail, holds one turn of the server's.
	copying     singleflight.Group
	copyTurns   = make(chan struct{}, copiesAtOnce)
	copyTurnsOf sync.Map
)

// copyTurn waits for a turn to make a copy of what a person published, and
// answers its end.
func copyTurn(by string) (done func()) {
	own, _ := copyTurnsOf.LoadOrStore(by, make(chan struct{}, 1))
	theirs := own.(chan struct{})
	theirs <- struct{}{}
	copyTurns <- struct{}{}
	return func() {
		<-copyTurns
		<-theirs
	}
}

// keptCopy is a copy made, or why there is none (key "").
type keptCopy struct {
	key, why string
	size     int64
	// blanks are its cells left blank for want of a value, and uncropped
	// the pictures it holds whole that its file crops (webcopy.Made).
	blanks, uncropped int
	made              time.Time
}

// copyVersion names what a copy holds: a content, the sheets asked of it and
// the rules it is made by.
func copyVersion(blob, sheets string) string {
	sum := sha256.Sum256([]byte(blob + "\n" + sheets + "\n" + strconv.Itoa(webcopy.Rules)))
	return hex.EncodeToString(sum[:12])
}

// copyKept is the copy kept of a content, nil where none was made by the
// rules of now.
func (api *API) copyKept(ctx context.Context, blob, sheets string) (*keptCopy, error) {
	var key sql.NullString
	var found keptCopy
	var made string
	err := api.store.DB().QueryRowContext(ctx, `SELECT key, size, blanks, uncropped, why, created_time FROM published_copies WHERE blob = ? AND sheets = ? AND rules = ?`,
		blob, sheets, webcopy.Rules).Scan(&key, &found.size, &found.blanks, &found.uncropped, &found.why, &made)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	found.key = key.String
	found.made, _ = time.Parse(timeLayout, made)
	return &found, err
}

// copySaid is what there is to say of a published file's copy once it is
// made, nothing until then: how many cells of a workbook's page are blank for
// want of a value the file doesn't keep, and how many pictures the file crops
// are published whole (webcopy.Made).
func (api *API) copySaid(ctx context.Context, item *file, p *publication) (blanks, uncropped int, err error) {
	var blob string
	err = api.store.DB().QueryRowContext(ctx, `SELECT blob FROM revisions WHERE file_id = ? AND id = ?`, item.ID, p.of(item)).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	made, err := api.copyKept(ctx, blob, p.sheets)
	if made == nil || err != nil {
		return 0, 0, err
	}
	return made.blanks, made.uncropped, nil
}

// copyOf is the copy a published version is read from, made now where there
// is none yet.
func (api *API) copyOf(ctx context.Context, r *revisionRow, p *publication) (*keptCopy, error) {
	sheets := p.sheets
	found, err := api.copyKept(ctx, r.key, sheets)
	if err != nil {
		return nil, err
	}
	if found == nil || found.why == copyTooLarge && time.Since(found.made) > copyAgain {
		// Made for whoever asked first, and kept even if they leave meanwhile.
		making := copying.DoChan(r.key+"\n"+sheets, func() (any, error) {
			return api.makeCopy(context.WithoutCancel(ctx), r.key, r.size, sheets, p.by)
		})
		waited := time.NewTimer(copyWait)
		defer waited.Stop()
		select {
		case done := <-making:
			if done.Err != nil {
				return nil, done.Err
			}
			found = done.Val.(*keptCopy)
		case <-waited.C:
			return nil, &apiError{status: http.StatusServiceUnavailable, reason: "publishedPending", message: "The page is being made; ask again in a moment."}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	switch {
	case found.key != "":
		return found, nil
	case found.why == copyNothing:
		return nil, &apiError{status: http.StatusUnprocessableEntity, reason: "publishedNothing", message: "The file has nothing to show here."}
	}
	return nil, &apiError{status: http.StatusUnprocessableEntity, reason: "publishedUnshown", message: "This file can't be shown here."}
}

// makeCopy makes the copy of a content and keeps it, or why none can be made,
// in a turn of the person's who published it. The copy is made apart from
// the server (webcopy.Copy), and what it says comes to be kept as it is made.
func (api *API) makeCopy(ctx context.Context, blob string, size int64, sheets, by string) (*keptCopy, error) {
	defer copyTurn(by)()
	if api.files == nil {
		return nil, errors.New("drive: no stored files")
	}
	made, failed := &keptCopy{made: time.Now()}, webcopy.ErrTooLarge
	if size <= webcopy.SourceMost {
		opened, err := api.openContent(ctx, blob)
		if err != nil {
			return nil, err
		}
		// The store's own failures are no file's: they are answered, not kept.
		source, putFailed := &storeReader{from: opened}, error(nil)
		var said webcopy.Made
		said, failed = webcopy.Copy(ctx, source, size, webcopy.Asked{Sheets: sheetsIn(sheets)}, func(copied io.Reader, size int64) error {
			put, err := api.files.Put(ctx, copied, size)
			if err != nil {
				putFailed = err
				return err
			}
			made.key, made.size = put.Key, size
			return nil
		})
		opened.Close()
		if (failed != nil || source.err != nil) && made.key != "" {
			_ = api.files.Delete(ctx, made.key)
			made.key, made.size = "", 0
		}
		if source.err != nil {
			return nil, source.err
		}
		if putFailed != nil {
			return nil, putFailed
		}
		made.blanks, made.uncropped = said.Blanks, said.Uncropped
	}
	var key any
	switch {
	case failed == nil:
		key = made.key
	case errors.Is(failed, webcopy.ErrTooLarge):
		made.why = copyTooLarge
	case errors.Is(failed, webcopy.ErrNothing):
		made.why = copyNothing
	default:
		made.why = copyUnsupported
	}
	_, err := api.store.DB().ExecContext(ctx, `INSERT INTO published_copies (blob, sheets, rules, key, size, blanks, uncropped, why, created_time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (blob, sheets) DO UPDATE SET rules = excluded.rules, key = excluded.key, size = excluded.size, blanks = excluded.blanks,
			uncropped = excluded.uncropped, why = excluded.why, created_time = excluded.created_time`,
		blob, sheets, webcopy.Rules, key, made.size, made.blanks, made.uncropped, made.why, Now())
	if err != nil {
		if key != nil {
			_ = api.files.Delete(ctx, made.key)
		}
		return nil, err
	}
	return made, nil
}

// storeReader reads a content from the store, keeping the store's failure.
type storeReader struct {
	from io.Reader
	err  error
}

func (read *storeReader) Read(into []byte) (int, error) {
	count, err := read.from.Read(into)
	if err != nil && !errors.Is(err, io.EOF) {
		read.err = err
	}
	return count, err
}

// forgetCopies lets go of the copies of contents no file publishes any more,
// or publishes other sheets of, a day after they were made.
func (api *API) forgetCopies(ctx context.Context, now time.Time) error {
	return api.walk(ctx, "published_copies", "blob", now.Add(-24*time.Hour).UTC().Format(timeLayout),
		`NOT EXISTS (SELECT 1 FROM published_files p JOIN files f ON f.id = p.file_id
			JOIN revisions r ON r.id = CASE p.revision_id WHEN '' THEN f.head_revision_id ELSE p.revision_id END
			WHERE p.live = 1 AND r.blob = published_copies.blob AND p.sheets = published_copies.sheets)`)
}

// keptSheets is how the sheets named as published are kept: "" for every one.
func keptSheets(item *file, names []string) (string, error) {
	if len(names) == 0 {
		return "", nil
	}
	if item.MimeType != officeTypes[".xlsx"] {
		return "", invalid("Only a spreadsheet is published by its sheets.")
	}
	if len(names) > sheetsNamedMost || slices.ContainsFunc(names, func(name string) bool { return name == "" || len([]rune(name)) > sheetNamedLongest }) {
		return "", invalid("leafenPublishedSheets is the names of the spreadsheet's sheets to publish.")
	}
	names = slices.Clone(names)
	slices.Sort(names)
	written := strings.Builder{}
	encoder := json.NewEncoder(&written)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(slices.Compact(names)); err != nil {
		return "", err
	}
	return strings.TrimSpace(written.String()), nil
}

// sheetsIn are the sheets kept as published, none for every one; kept in a
// way that can't be read they are one no workbook has, so that nothing is
// shown rather than everything.
func sheetsIn(kept string) []string {
	names := []string{}
	if kept != "" && (json.Unmarshal([]byte(kept), &names) != nil || len(names) == 0) {
		return []string{""}
	}
	return names
}

func (p *publication) sheetNames() []string { return sheetsIn(p.sheets) }

// holdsSheets says whether another publication opens no sheet this one doesn't.
func (p *publication) holdsSheets(other *publication) bool {
	if p.sheets == "" {
		return true
	}
	mine := p.sheetNames()
	return other.sheets != "" && !slices.ContainsFunc(other.sheetNames(), func(name string) bool { return !slices.Contains(mine, name) })
}
