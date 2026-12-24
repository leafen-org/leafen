package v3

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/drive/wopi"
)

// A copy an editor saves beside the file it has open (WOPI's
// PutRelativeFile): its own work kept apart, a Save As, a form the editor
// exports to. Under a name the editor suggests, the copy is a new file under
// a name of its folder's no other file has; under a name the editor gives
// exactly, the file of that name is saved over — as its new version — only
// when the editor asks to and the person may change it, and never while
// someone holds it. One who may make no file in the folder makes none there,
// a copy or over a file (mayWriteBeside). A new copy keeps what the drive
// keeps beside the file, as files.copy does: a workbook read in its locale
// reads so in the copy too.

// besideCopy is where a copy goes: a new file under name, or over, the file
// of that name in the folder it is saved over (role the person's on it).
type besideCopy struct {
	person   member
	item     *file
	name     string
	mimeType string
	over     *file
	role     string
}

// cannotAddBeside is a copy the person may not put in the folder, or a file
// of that name they may not save over: WOPI answers both 501, as an editor
// that offers no Save As there, worded so that Leafen's editors say why.
var cannotAddBeside = &apiError{status: http.StatusNotImplemented, reason: "insufficientFilePermissions",
	message: "The user may not save a file of that name in this folder."}

// notBesideDistributed is savedForDistribution as WOPI has a copy refused.
var notBesideDistributed = &apiError{status: http.StatusNotImplemented, reason: savedForDistribution.reason, message: savedForDistribution.message}

// mayWriteBeside refuses a person who may make no new file beside the file
// as WOPI does, 501: one who may not add to its folder — who doesn't see the
// folder, or only reads it — or whom the organization has make no files.
// CheckFileInfo tells an editor the same of them (UserCanNotWriteRelative),
// and PutRelativeFile answers them so whatever it is asked, as WOPI has the
// one follow the other; a folder they don't see is not said to be missing,
// which an editor would read as the file gone.
func (api *API) mayWriteBeside(ctx context.Context, q querier, person member, item *file) error {
	if !item.Parent.Valid {
		return cannotAddBeside
	}
	_, _, err := api.find(ctx, q, person, item.Parent.String, "writer")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
		return cannotAddBeside
	}
	if err != nil {
		return err
	}
	var refusal *apiError
	if err := api.mayMakeFiles(ctx, person.UserID); errors.As(err, &refusal) {
		return &apiError{status: http.StatusNotImplemented, reason: refusal.reason, message: refusal.message}
	} else if err != nil {
		return err
	}
	return nil
}

// AnswerWOPI answers a refusal of the drive's API to an editor as the API
// answers it, its status and its reason (wopi.Worded) — a storage that is
// full as 507 Insufficient Storage, which editors speaking WOPI tell apart.
func (err *apiError) AnswerWOPI(response http.ResponseWriter) {
	if err.reason == "storageQuotaExceeded" {
		writeError(response, http.StatusInsufficientStorage, err.reason, err.message)
		return
	}
	writeFailure(response, err)
}

// PutRelativeFile saves content as a copy beside the file. As PutFile, the
// content is stored between a check and the change, outside a transaction.
func (api *API) PutRelativeFile(ctx context.Context, token, fileID, name string, suggested, overwrite bool, body io.Reader, size int64,
	request *http.Request) (wopi.RelativeFile, error) {
	// A Hangul copy is of the form its bytes are, whatever its name says.
	buffered := bufio.NewReader(body)
	head, _ := buffered.Peek(formBytes)
	aim := func(tx *sql.Tx) (besideCopy, error) {
		return api.aimCopy(ctx, tx, token, fileID, name, suggested, overwrite, head)
	}
	check, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return wopi.RelativeFile{}, err
	}
	first, err := aim(check)
	_ = check.Rollback()
	if err == nil {
		err = api.mayBeChanged(ctx, first.item)
	}
	if errors.Is(err, savedForDistribution) {
		err = notBesideDistributed
	}
	if err != nil {
		return wopi.RelativeFile{}, err
	}
	stored, err := api.putContent(request, buffered, size, first.mimeType, first.name)
	if err != nil {
		return wopi.RelativeFile{}, err
	}
	stored.locale = localeSaid(request.Header, first.mimeType)
	var of tokenOf
	var made besideCopy
	newID, newToken, same, err := func() (string, string, bool, error) {
		tx, err := api.store.DB().BeginTx(ctx, nil)
		if err != nil {
			return "", "", false, err
		}
		defer tx.Rollback()
		if made, err = aim(tx); err != nil {
			return "", "", false, err
		}
		newID, same := "", false
		if made.over != nil {
			newID = made.over.ID
			stored.mimeType = made.mimeType
			_, same, err = api.saveFromEditor(ctx, tx, made.person, made.over, made.role, stored, made.mimeType, savedKind)
		} else {
			newID, err = api.insertFile(ctx, tx, made.person, metadata{madeOf: made.item,
				fileChangeWire: fileChangeWire{Name: &made.name, Parents: []string{made.item.Parent.String}}}, stored)
			if err == nil {
				err = api.roomFor(ctx, tx, newID, stored.size)
			}
		}
		if err != nil {
			return "", "", false, err
		}
		if of, err = api.tokenGivenTo(ctx, tx, token); err != nil {
			return "", "", false, err
		}
		newToken, _, err := api.mintEditorToken(ctx, tx, newID, made.person.UserID, of)
		if err != nil {
			return "", "", false, err
		}
		return newID, newToken, same, tx.Commit()
	}()
	// Pieces stored for nothing go, outside the transaction (PutFile).
	if err != nil || same {
		api.letGo(request, stored)
	}
	if err != nil {
		return wopi.RelativeFile{}, err
	}
	// The editor's server goes on with the copy by Url, as it reached this
	// file; its person by HostEditUrl.
	link, page := wopi.Root+"files/"+newID+"?access_token="+newToken, "/office/"+officeKind(made.mimeType)+"/d/"+newID+"/edit"
	if of.outside != "" {
		from, err := api.outsideSource(ctx, of)
		if err != nil {
			return wopi.RelativeFile{}, err
		}
		link, page = from+link, of.origin+outsideEditorPage(of.outside, newID)
	}
	return wopi.RelativeFile{HostEditURL: page, Name: made.name, URL: link}, nil
}

// aimCopy is where a copy of the token's file goes, in a transaction: the
// name (an ending alone takes the file's own name before it), its type by
// that name's ending — a Save As to another form is of that form — and for
// a Hangul file by its first bytes, and the file of that name it is saved
// over, where it is.
func (api *API) aimCopy(ctx context.Context, tx *sql.Tx, token, fileID, name string, suggested, overwrite bool, head []byte) (besideCopy, error) {
	person, item, _, err := api.editorPerson(ctx, tx, token, fileID)
	if err != nil {
		return besideCopy{}, err
	}
	if err := api.mayWriteBeside(ctx, tx, person, item); err != nil {
		return besideCopy{}, err
	}
	aimed := besideCopy{person: person, item: item, name: name}
	if strings.HasPrefix(aimed.name, ".") {
		aimed.name = strings.TrimSuffix(item.Name, path.Ext(item.Name)) + aimed.name
	}
	// A name with no ending is of the file's own type.
	aimed.mimeType = item.MimeType
	if path.Ext(aimed.name) != "" {
		aimed.mimeType = typeFor(aimed.name, head)
	}
	aimed.mimeType = hangulForm(aimed.mimeType, head)
	aimed.name = withEnding(aimed.name, aimed.mimeType)
	taken, err := namedIn(ctx, tx, item.Parent, aimed.name)
	if err != nil || taken == "" {
		return aimed, err
	}
	if suggested {
		aimed.name, err = freeNameIn(ctx, tx, item.Parent, aimed.name)
		return aimed, err
	}
	lock, err := api.currentLock(ctx, tx, taken, "")
	if err != nil {
		return besideCopy{}, err
	}
	if !overwrite {
		valid, err := freeNameIn(ctx, tx, item.Parent, aimed.name)
		if err != nil {
			return besideCopy{}, err
		}
		return besideCopy{}, &wopi.NameTaken{Lock: lock, Valid: valid}
	}
	over, role, err := api.find(ctx, tx, person, taken, "writer")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
		return besideCopy{}, cannotAddBeside
	}
	if err != nil {
		return besideCopy{}, err
	}
	// Only a file's content is saved over: not a folder's or a shortcut's of
	// that name, nor one locked against changes.
	if restricted, _ := over.locked(); restricted || over.MimeType == FolderType || over.MimeType == ShortcutType {
		return besideCopy{}, cannotAddBeside
	}
	if lock != "" {
		return besideCopy{}, &wopi.LockMismatch{Current: lock, Reason: "Another editor holds the file of that name."}
	}
	aimed.over, aimed.role, aimed.mimeType = over, role, over.MimeType
	if hangul := hangulForm(over.MimeType, head); hangul != over.MimeType {
		aimed.mimeType = hangul
	}
	return aimed, nil
}

// namedIn is the file in a folder under a name, the one changed last where
// several are, "" for none.
func namedIn(ctx context.Context, tx *sql.Tx, folder sql.NullString, name string) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM files WHERE parent_id = ? AND name = ? AND trashed = 0 ORDER BY modified_time DESC LIMIT 1`,
		folder, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// freeNameIn is a name near name no file in the folder has: the time
// after it, and a number after that where two copies come in one second.
func freeNameIn(ctx context.Context, tx *sql.Tx, folder sql.NullString, name string) (string, error) {
	stem, ending := strings.TrimSuffix(name, path.Ext(name)), path.Ext(name)
	stamped := stem + " (" + time.Now().Format("2006-01-02 15.04.05") + ")"
	for n := 1; ; n++ {
		candidate := stamped + ending
		if n > 1 {
			candidate = stamped + " (" + strconv.Itoa(n) + ")" + ending
		}
		taken, err := namedIn(ctx, tx, folder, candidate)
		if err != nil || taken == "" {
			return candidate, err
		}
	}
}
