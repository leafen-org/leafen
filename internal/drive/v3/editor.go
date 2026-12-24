package v3

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"path"
	"strings"
	"time"

	"leafen.org/leafen/internal/drive/wopi"
)

// The drive as a WOPI host's files (wopi.Files): an editor opening a file
// is given an access token for that file and that person, and every
// operation it makes is checked as that person's would be — saving is
// writing new content, a new version, under the lock the editor holds.

const (
	editorTokenLife = 10 * time.Hour
	// editorLockLife is how long a lock lasts unless its editor renews it:
	// WOPI's thirty minutes, kept for the outside editors that go by the
	// protocol. Leafen's own editors renew theirs every minute while they
	// are open, so theirs lasts ownLockLife: a file left open in a browser
	// that died, on a computer gone or a network lost, is soon free.
	editorLockLife = 30 * time.Minute
	ownLockLife    = 3 * time.Minute
)

// How an editor made a version (revisions.save_kind).
const (
	savedKind     = "saved"
	autosavedKind = "autosaved"
	restoredKind  = "restored"
)

// autosavedFor is how long an editor's automatic saves stay one version,
// from its first, and textAfterAutosave how long the words of one wait to be
// read for search, as another mostly follows within seconds.
const (
	autosavedFor      = 30 * time.Minute
	textAfterAutosave = time.Minute
)

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// tokenOf is whom an editor's token was given to: an outside editor, by its
// ID, and the origin its person has Leafen open at, which its links and its
// page's messages go by, both "" for Leafen's own; signIn, the person's
// sign-in it was made in, as it is kept, which the token ends with; and page,
// the name the page that opened the file goes by ("" where it gave none).
// apps says the page shows installed apps' files (place.go).
type tokenOf struct {
	outside, origin, signIn, page string
	apps                          bool
}

// mintEditorToken gives an access token for one file and one person.
func (api *API) mintEditorToken(ctx context.Context, q querier, fileID, userID string, of tokenOf) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expires := time.Now().Add(editorTokenLife)
	_, _ = q.ExecContext(ctx, `DELETE FROM editor_tokens WHERE expires_time < ?`, Now())
	_, err := q.ExecContext(ctx, `INSERT INTO editor_tokens (token_hash, file_id, user_id, expires_time, outside, origin, sign_in, page, app_files)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, hashToken(token), fileID, userID, expires.UTC().Format(timeLayout), of.outside, of.origin, of.signIn, of.page, boolInt(of.apps))
	return token, expires, err
}

// openEditor answers Leafen's POST files/{fileId}/editor: what an editor
// needs to open the file for the person — its WOPI address and the access
// token, with when the token lapses (WOPI's access_token_ttl); and, for one
// of the outside editors (outside, its ID), the editor's page (actionUrl),
// which the token is posted to. The page asking names itself (page), so that
// its openings are known from another's as it goes (editor_untouched.go).
func (api *API) openEditor(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	db := api.store.DB()
	item, role, err := api.find(ctx, db, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	if item.isFolder() || item.isShortcut() {
		writeForbidden(response, "fileNotEditable", "Only files open in an editor.")
		return
	}
	page := request.URL.Query().Get("page")
	if len(page) > longestPageName {
		writeInvalid(response, "Give page: a name the page opening the file goes by, 100 bytes at most.")
		return
	}
	// Opened again, a file left as it was made stays, or comes back (editor_untouched.go).
	if item, role, err = api.openedAgain(ctx, person, item, role, page); err != nil {
		writeBackendError(response, err)
		return
	}
	locked, _ := item.locked()
	held, err := api.heldBack(ctx, item, item.HeadRevision.String, item.MimeType)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	write := atLeast(role, "writer") && !locked && !held.Changing
	var address string
	of := tokenOf{signIn: signInOf(person), page: page, apps: person.apps != nil}
	app, _, err := api.managedPlace(ctx, db, person, item)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if outside := request.URL.Query().Get("outside"); outside != "" {
		// An app's file is shown on Leafen's own pages alone.
		if app != "" {
			writeAppManages(response)
			return
		}
		of.outside, of.origin = outside, person.origin
		if address, err = api.outsidePage(ctx, outside, item, write, person.origin, request.URL.Query().Get("language")); err != nil {
			writeFailure(response, err)
			return
		}
	}
	token, expires, err := api.mintEditorToken(ctx, db, item.ID, person.UserID, of)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	// A file opened in its editor is one the person viewed: its kind's home
	// lists it by when they last opened it.
	// An app's file is in none of a person's lists.
	if app == "" {
		if err := keepState(ctx, db, item.ID, person.UserID, "viewed_by_me_time", Now()); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	api.saw(person, item, eventView, nil)
	// One they had taken out of their views is back in them by it, as by its preview.
	back, err := api.comeBack(ctx, db, person, item)
	if err == nil && back {
		err = noteChange(ctx, db, item.ID)
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	who, err := api.editing(ctx, db, person, item.ID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	answer := editorOpeningWire{WopiSrc: wopi.Root + "files/" + item.ID, AccessToken: token, AccessTokenTTL: expires.UnixMilli(), CanWrite: write,
		Editing: who, ActionURL: address}
	writeJSON(response, http.StatusOK, written(answer))
}

// editorPerson is whom a token acts for, on the file it was given for, while
// the sign-in it was made in signs them in: a file left open on a device its
// person has logged out from elsewhere is neither read nor written there.
func (api *API) editorPerson(ctx context.Context, q querier, token, fileID string) (member, *file, string, error) {
	var userID, expires, tokenFile, signIn string
	var apps bool
	err := q.QueryRowContext(ctx, `SELECT file_id, user_id, expires_time, sign_in, app_files FROM editor_tokens WHERE token_hash = ?`, hashToken(token)).Scan(
		&tokenFile, &userID, &expires, &signIn, &apps)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (expires < Now() || tokenFile != fileID) {
		return member{}, nil, "", wopi.ErrToken
	}
	if err != nil {
		return member{}, nil, "", err
	}
	if signIn != "" {
		if alive, err := api.signInAlive(ctx, userID, signIn); err != nil || !alive {
			return member{}, nil, "", cmp.Or(err, wopi.ErrToken)
		}
	}
	person, err := api.editorMember(ctx, q, userID)
	if err != nil {
		return member{}, nil, "", err
	}
	if apps {
		person.apps = &appDoor{}
	}
	item, role, err := api.find(ctx, q, person, fileID, "reader")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
		return member{}, nil, "", wopi.ErrNotFound
	}
	return person, item, role, err
}

// editorMember is a person as an editor acts for them, while their account may act.
func (api *API) editorMember(ctx context.Context, q querier, userID string) (member, error) {
	person := member{}
	person.UserID = userID
	if err := q.QueryRowContext(ctx, `SELECT organization_id, root_folder_id, display_name, email_address FROM members WHERE user_id = ?`,
		userID).Scan(&person.organizationID, &person.rootFolderID, &person.Name, &person.Email); err != nil {
		return member{}, wopi.ErrToken
	}
	if api.checks.MayAct != nil {
		if may, err := api.checks.MayAct(ctx, userID); err != nil || !may {
			return member{}, cmp.Or(err, wopi.ErrToken)
		}
	}
	return person, nil
}

// CheckFileInfo answers what the file is and what the token's person may do.
func (api *API) CheckFileInfo(ctx context.Context, token, fileID string) (wopi.FileInfo, error) {
	person, item, role, err := api.editorPerson(ctx, api.store.DB(), token, fileID)
	if err != nil {
		return wopi.FileInfo{}, err
	}
	locked, _ := item.locked()
	writer, takes := atLeast(role, "writer") && !locked, mayTakeContent(item, role)
	// What whoever made the file holds back of it holds for everyone.
	held, err := api.heldBack(ctx, item, item.HeadRevision.String, item.MimeType)
	if err != nil {
		return wopi.FileInfo{}, err
	}
	changes := writer && !held.Changing
	var size int64
	if item.Size.Valid {
		size = item.Size.Int64
	}
	// Whether a copy may be made beside the file, as PutRelativeFile refuses it; not known, it isn't offered.
	beside := api.mayWriteBeside(ctx, api.store.DB(), person, item)
	owner := item.Owner.String
	if item.Drive.Valid {
		owner = item.Drive.String
	}
	info := wopi.FileInfo{
		BaseFileName: item.Name, OwnerID: owner, Size: size, UserID: person.UserID,
		UserFriendlyName: person.Name, Version: item.HeadRevision.String, LastModifiedTime: item.Modified,
		FileExtension: path.Ext(item.Name), UserCanWrite: changes, ReadOnly: !changes,
		UserCanRename: writer, SupportsRename: true, UserCanNotWriteRelative: beside != nil || held.Changing,
		SupportsLocks: true, SupportsGetLock: true, SupportsExtendedLockLength: true, SupportsUpdate: true,
		SupportsDeleteFile: true, IsAnonymousUser: false,
		// Every other form of the file could be copied from, and its PDF printed.
		DisablePrint: !takes || held.Printing, DisableExport: !takes || held.Copying || held.Printing, DisableCopy: !takes || held.Copying,
		HostEditURL: "/office/" + officeKind(item.MimeType) + "/d/" + item.ID + "/edit",
	}
	of, err := api.tokenGivenTo(ctx, api.store.DB(), token)
	if err != nil {
		return wopi.FileInfo{}, err
	}
	if of.outside != "" {
		// An outside editor's page is of another origin: its links are whole,
		// and its messages come to the page its person has it open in.
		info.HostEditURL = of.origin + outsideEditorPage(of.outside, item.ID)
		closing, origin := of.origin+"/drive/my-drive", of.origin
		info.CloseURL, info.PostMessageOrigin = &closing, &origin
	}
	return info, nil
}

// officeKind is the entrance a file's editor lives under.
func officeKind(mimeType string) string {
	switch {
	case strings.Contains(mimeType, "spreadsheet") || strings.Contains(mimeType, "ms-excel") || mimeType == "text/csv":
		return "spreadsheets"
	case strings.Contains(mimeType, "presentation") || strings.Contains(mimeType, "ms-powerpoint"):
		return "presentation"
	case strings.Contains(mimeType, "hwp"):
		return "hwp"
	}
	return "document"
}

// GetFile answers the file's current content.
func (api *API) GetFile(response http.ResponseWriter, request *http.Request, token, fileID string) {
	_, item, role, err := api.editorPerson(request.Context(), api.store.DB(), token, fileID)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, wopi.ErrToken):
			status = http.StatusUnauthorized
		case errors.Is(err, wopi.ErrNotFound):
			status = http.StatusNotFound
		default:
			noteFailure(err)
		}
		response.WriteHeader(status)
		return
	}
	if item.HeadRevision.Valid {
		response.Header().Set("X-WOPI-ItemVersion", item.HeadRevision.String)
	}
	if item.MimeType == officeTypes[".xlsx"] {
		response.Header().Set(localeHeader, cmp.Or(localeKept(item.AppProperties), localeNone))
	}
	api.serveContent(response, request, item, role)
}

// editorState answers GET files/{fileId}/editor: who is editing the file
// now, for a screen that opened it to read to see when they are done.
func (api *API) editorState(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	db := api.store.DB()
	if _, _, err := api.find(ctx, db, person, id, "reader"); !api.answerFind(response, id, err) {
		return
	}
	who, err := api.editing(ctx, db, person, id)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(editorStateWire{Editing: who}))
}

// writing runs a change for a token's person who may write the file, in one
// transaction.
func (api *API) writing(ctx context.Context, token, fileID string, work func(tx *sql.Tx, person member, item *file, role string) error) error {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	person, item, role, err := api.editorPerson(ctx, tx, token, fileID)
	if err != nil {
		return err
	}
	if locked, _ := item.locked(); !atLeast(role, "writer") || locked {
		return wopi.ErrNotAllowed
	}
	if err := work(tx, person, item, role); err != nil {
		return err
	}
	return tx.Commit()
}
