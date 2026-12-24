package v3

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"leafen.org/leafen/internal/pdfpages"
)

// The pages of an office file for someone who may see it and not take it
// (seen.go). The server has no program that lays an office file out; the
// editors do, in the browser of someone who may edit it. Where a file's
// readers may not take it, its resource says to such a person that its pages
// are wanted (leafenPagesWanted): at once where that was set on the file
// itself, and where a shared drive keeps all its files so, once someone has
// asked to see it or an editor saved it (askPagesOnSave). Their browser makes a PDF of the version and gives it
// here, and the server draws its pages as it does a PDF's. They are the
// version's alone: a new one has none until they are made again.

// PagesRoute is where an editor gives a file's pages, and PagesMost the most
// a PDF of them may hold there. The server lets in a body as large as an
// upload on the route (PagesBody, internal/servicemount), so that the drive itself reads
// PagesMost of it and keeps a larger one as none to be had of that version,
// instead of the server refusing it before the drive hears of it.
const (
	PagesRoute = previewGivePagesHTTPMethod + " " + previewGivePagesPath
	PagesMost  = pdfpages.BytesMost
	PagesBody  = UploadMost
)

// officeKinds are the kinds the editors open and make pages of.
var officeKinds = map[string]bool{
	officeTypes[".docx"]: true, officeTypes[".xlsx"]: true, officeTypes[".pptx"]: true,
	officeTypes[".hwp"]: true, officeTypes[".hwpx"]: true,
	"application/haansofthwp": true, "application/vnd.hancom.hwp": true, "application/vnd.hancom.hwpx": true,
}

// seenPagesSelect is how far the pages of files f are: none, asked for (or
// made of an earlier version), or made, or tried, for the version they have.
const seenPagesSelect = `COALESCE((SELECT CASE WHEN g.revision_id = f.head_revision_id THEN 2 ELSE 1 END FROM seen_pages g WHERE g.file_id = f.id), 0)`

const (
	pagesAsked = 1
	pagesMade  = 2
)

// wantsPages says whether a person is asked to have the file's pages made:
// its readers may see it and not take it, and the person may do both and
// change it. A file larger than the editors draw pages of (PagesMost) is
// never asked for: it has none (pagesDrawable).
func (item *file) wantsPages(role string) bool {
	asked := item.CopyNeedsWriter || item.WritersRestricted || item.Pages == pagesAsked
	return officeKinds[item.MimeType] && asked && item.Pages != pagesMade && !item.Trashed && item.HeadRevision.Valid && item.pagesDrawable() &&
		atLeast(role, "writer") && mayTakeContent(item, role) && !mayTakeContent(item, "reader")
}

// askPagesOnSave notes that the pages of an office file an editor saved are
// wanted, where its readers may see it and not take it: by its shared
// drive's or a protection rule's, which keeps all of a drive's files so, a
// version is asked for as it is saved, as one barred on the file itself is
// at once. The browser that saved it makes them once it rests (office
// pages.ts keepPages), and its readers don't wait for someone who may edit it
// to open it again; a file they may take, or one barred no longer, has none
// made (wantsPages).
func askPagesOnSave(ctx context.Context, q querier, item *file, mimeType string, size int64) error {
	if !officeKinds[mimeType] || mayTakeContent(item, "reader") || size <= 0 || size > PagesMost {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO seen_pages (file_id, revision_id, created_time) VALUES (?, '', ?) ON CONFLICT DO NOTHING`, item.ID, Now())
	return err
}

// pagesDrawable says whether pages can be made of the file's content at all:
// the editors draw them of a file of at most PagesMost.
func (item *file) pagesDrawable() bool {
	return item.Size.Int64 > 0 && item.Size.Int64 <= PagesMost
}

// givePages takes the PDF of an office file's version: PUT
// files/{fileId}/preview/pages?revisionId=… with the PDF and what its
// pages are of (seen_given.go), or with nothing where none could be made, so
// that it isn't asked for again.
func (api *API) givePages(response http.ResponseWriter, request *http.Request, person member) {
	ctx, id, revision := request.Context(), request.PathValue("fileId"), request.URL.Query().Get("revisionId")
	item, role, err := api.find(ctx, api.store.DB(), person, id, "writer")
	if !api.answerFind(response, id, err) {
		return
	}
	if !officeKinds[item.MimeType] || !mayTakeContent(item, role) {
		writeFailure(response, forbidden("insufficientFilePermissions", "The user can't give this file's pages."))
		return
	}
	// A workbook's pages come with its sheets (seen_sheets.go), and where they
	// stop short of it with how many sheets it has; a document's with how many
	// pages it has (cut).
	words, pages, err := readGivenWords(request)
	var sheets []pageSheetWire
	if err == nil {
		sheets, err = readSheets(words.sheets)
	}
	if err == nil && sheets != nil && item.MimeType != officeTypes[".xlsx"] {
		err = invalid("Only a workbook's pages come with sheets.")
	}
	all := 0
	if err == nil {
		all, err = readPagesCut(words.cut, sheets)
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	// Pages refused for what they are — past the size or the count of pages
	// the drive reads — are none to be had of that version, as an empty body
	// says, so that no one is asked for them again and its readers are told
	// there is no preview.
	none := func(why string) {
		if err := api.keepPages(ctx, person, item.ID, revision, sql.NullString{}, "", 0); err == nil {
			writeFailure(response, invalid(why))
		} else {
			writeBackendError(response, err)
		}
	}
	shut, err := api.versionShut(ctx, item.ID, revision)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if shut {
		none("The file is protected by a password, so no pages are kept of it.")
		return
	}
	given, err := readGivenPages(pages)
	if err != nil && !errors.Is(err, errPagesLarge) {
		// A connection that broke off says nothing of the pages: they are asked for again.
		writeBackendError(response, err)
		return
	}
	if err != nil {
		none("The pages are a PDF of at most " + itoa(pdfpages.BytesMost>>20) + " MB.")
		return
	}
	if len(given) == 0 && (sheets != nil || all > 0) {
		writeFailure(response, invalid("Sheets and a cut come with the pages they tell of."))
		return
	}
	var key sql.NullString
	if len(given) > 0 {
		if api.files == nil {
			writeBackendError(response, errNoStoredFiles)
			return
		}
		put, err := api.files.Put(ctx, bytes.NewReader(given), int64(len(given)))
		if err != nil {
			writeBackendError(response, err)
			return
		}
		key = sql.NullString{String: put.Key, Valid: true}
		waiting, stop := context.WithTimeout(ctx, seenWait)
		defer stop()
		sizes, err := pdfpages.Pages(waiting, pdfpages.Source{Key: put.Key, Read: func(context.Context) ([]byte, error) { return given, nil }})
		if errors.Is(err, pdfpages.ErrUnreadable) || errors.Is(err, pdfpages.ErrProtected) {
			none("The pages aren't a PDF the drive can read.")
			return
		}
		if err != nil {
			writePagesError(response, err)
			return
		}
		if sheets != nil && sheetsPages(sheets) != len(sizes) {
			writeFailure(response, invalid("The sheets hold "+itoa(sheetsPages(sheets))+" pages and the PDF "+itoa(len(sizes))+"."))
			return
		}
		if all > 0 && sheets == nil && all <= len(sizes) {
			writeFailure(response, invalid("A cut says the document has more pages than the PDF's "+itoa(len(sizes))+"."))
			return
		}
	}
	sheetsText := ""
	if sheets != nil {
		made, _ := json.Marshal(sheets)
		sheetsText = string(made)
	}
	switch err := api.keepPages(ctx, person, item.ID, revision, key, sheetsText, all); {
	case errors.Is(err, errOtherVersion):
		writeError(response, http.StatusConflict, "conflict", "The file has another version now.")
	case err != nil:
		writeBackendError(response, err)
	default:
		response.WriteHeader(http.StatusNoContent)
	}
}

var errOtherVersion = errors.New("drive: the file has another version now")

// pagesAllMost is the most pages a document's cut may say it has, and the
// most sheets a workbook's.
const pagesAllMost = 100000

// readPagesCut reads what a file has that the pages given stop short of — a
// document's pages, {"pages":…}, a workbook's sheets (given with the ones
// drawn), {"sheets":…} — 0 for none said.
func readPagesCut(text string, sheets []pageSheetWire) (int, error) {
	if text == "" {
		return 0, nil
	}
	var cut seenCutWire
	if json.Unmarshal([]byte(text), &cut) != nil {
		return 0, invalid("cut is how many pages a document has, {\"pages\": …}, or how many sheets a workbook has, {\"sheets\": …}.")
	}
	if sheets != nil {
		if cut.Pages != 0 || cut.Sheets <= len(sheets) || cut.Sheets > pagesAllMost {
			return 0, invalid("A workbook's cut is how many sheets it has, more than its pages show, {\"sheets\": …}.")
		}
		return cut.Sheets, nil
	}
	if cut.Sheets != 0 || cut.Pages < 1 || cut.Pages > pagesAllMost {
		return 0, invalid("A document's cut is how many pages it has, {\"pages\": …}.")
	}
	return cut.Pages, nil
}

// keepPages keeps the pages given of a file's version, or that there are none
// (key not valid): only for the version they were made of, while the file
// still has it; with a workbook's sheets, and how many pages a document has
// that they stop short of (0 for all of it).
func (api *API) keepPages(ctx context.Context, person member, id, revision string, key sql.NullString, sheets string, all int) error {
	kept, err := api.store.DB().ExecContext(ctx, `INSERT INTO seen_pages (file_id, revision_id, key, given_by, created_time, sheets, pages_all)
		SELECT id, head_revision_id, ?, ?, ?, ?, ? FROM files WHERE id = ? AND head_revision_id = ?
		ON CONFLICT (file_id) DO UPDATE SET revision_id = excluded.revision_id, key = excluded.key, given_by = excluded.given_by,
			created_time = excluded.created_time, sheets = excluded.sheets, pages_all = excluded.pages_all`, key, person.UserID, Now(), sheets, all, id, revision)
	if err != nil {
		return err
	}
	if count, err := kept.RowsAffected(); err != nil || count == 0 {
		if err == nil {
			err = errOtherVersion
		}
		return err
	}
	return nil
}

var errPagesPending = errors.New("drive: the file's pages aren't made yet")

// awaitedAgain is how long after the open screens were told of a file whose
// readers wait for its pages they are told of it again, while one still does.
const awaitedAgain = time.Minute

// pagesAwaited tells the open screens of those who may make a file's pages
// that a reader waits for them: a change of the file is noted, whose resource
// says to each of them that its pages are wanted (leafenPagesWanted), and a
// drive of theirs that is open makes them, wherever the file is in it. They
// are told again a minute on while a reader still waits, for someone who
// opened the drive since, and not more often: a reader asks every few
// seconds. The file's version stays: nothing of it changed.
func (api *API) pagesAwaited(ctx context.Context, id string) {
	teller, now := &api.screenTeller, time.Now()
	teller.mutex.Lock()
	if last, told := teller.awaited[id]; told && now.Sub(last) < awaitedAgain {
		teller.mutex.Unlock()
		return
	}
	if teller.awaited == nil {
		teller.awaited = map[string]time.Time{}
	}
	for other, last := range teller.awaited {
		if now.Sub(last) >= awaitedAgain {
			delete(teller.awaited, other)
		}
	}
	teller.awaited[id] = now
	teller.mutex.Unlock()
	if _, err := api.store.DB().ExecContext(ctx, `INSERT INTO changes (change_type, file_id, removed, time) VALUES ('file', ?, 0, ?)`, id, Now()); err == nil {
		api.tellScreensSoon()
	}
}

// seenDocument is the PDF whose pages show a file: the file itself, or the
// one made of an office file's version.
func (api *API) seenDocument(ctx context.Context, item *file, blob string) (pdfpages.Source, error) {
	if !isPDF(item.MimeType) {
		if !officeKinds[item.MimeType] {
			return pdfpages.Source{}, pdfpages.ErrUnreadable
		}
		var key sql.NullString
		err := api.store.DB().QueryRowContext(ctx, `SELECT key FROM seen_pages WHERE file_id = ? AND revision_id = ?`, item.ID, item.HeadRevision.String).Scan(&key)
		if errors.Is(err, sql.ErrNoRows) && !item.pagesDrawable() {
			// Too large for the editors to draw: no one will make them.
			return pdfpages.Source{}, pdfpages.ErrUnreadable
		}
		if errors.Is(err, sql.ErrNoRows) {
			// Noted, so that someone who may make them does; a server that takes no writes now notes it another time.
			_, _ = api.store.DB().ExecContext(ctx, `INSERT INTO seen_pages (file_id, revision_id, created_time) VALUES (?, '', ?) ON CONFLICT DO NOTHING`, item.ID, Now())
			api.pagesAwaited(ctx, item.ID)
			return pdfpages.Source{}, errPagesPending
		}
		if err != nil {
			return pdfpages.Source{}, err
		}
		if !key.Valid {
			// None could be made: of one a password keeps shut, that is said.
			if shut, err := api.keptShut(ctx, &content{key: blob}); err == nil && shut {
				return pdfpages.Source{}, pdfpages.ErrProtected
			}
		}
		blob = key.String
	}
	if blob == "" || isPDF(item.MimeType) && item.Size.Int64 > pdfpages.BytesMost {
		return pdfpages.Source{}, pdfpages.ErrUnreadable
	}
	return api.pdfAt(blob), nil
}

// pdfAt is the PDF in the drive's content.
func (api *API) pdfAt(blob string) pdfpages.Source { return api.pdfIn(&content{key: blob}) }

func (api *API) pdfIn(body *content) pdfpages.Source {
	return pdfpages.Source{Key: body.key, Read: func(ctx context.Context) ([]byte, error) {
		content, err := api.openPut(ctx, body)
		if err != nil {
			return nil, err
		}
		defer content.Close()
		return io.ReadAll(io.LimitReader(content, pdfpages.BytesMost+1))
	}}
}
