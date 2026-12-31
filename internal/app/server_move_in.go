package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"golang.org/x/net/webdav"
)

// The new server's side of a move (server_move.go): one receiving place at a
// time, open for an hour to the code's secret alone, as WebDAV the old
// server's backup store already speaks; then the snapshot put together and
// restored at the next start. A place waiting when the server stops waits
// again as it starts, in its hour (move_code_kept.go).

const (
	serverMoveInStoreKey = "leafenServerMoveIn"
	// serverMoveCodeKept names the waiting code as kept.
	serverMoveCodeKept = "server"
)

type serverMoveIn struct {
	app   core.App
	mu    sync.Mutex
	slot  *serverMoveInSlot
	locks webdav.LockSystem
	// refused is the error code of the last move this server refused to
	// take (restoreRefused): the screen says why until a new code is made
	// or the note is put away.
	refused string
	// taken is the code kept through a start taken up (takeKeptCode).
	taken sync.Once
}

type serverMoveInSlot struct {
	code    serverMoveCode
	encoded string
	state   string
	restart string
	// failed is the error code of the last finish that failed here for a
	// reason other than a refusal: the place stays open to the same code
	// for the old server to send again, and the screen says why and offers
	// to cancel.
	failed string
	// comesAt is when the old server last said it comes once what goes on
	// there is done.
	comesAt time.Time
}

func serverMoveInOf(app core.App) *serverMoveIn {
	in := app.Store().GetOrSet(serverMoveInStoreKey, func() any {
		return &serverMoveIn{app: app, locks: webdav.NewMemLS()}
	}).(*serverMoveIn)
	in.taken.Do(in.takeKeptCode)
	return in
}

// takeKeptCode opens again the place whose code waited when the server
// stopped, what it had received kept for the old server to send over, and
// lets go of the places of any other code: a start before this one dropped
// their codes, and their files stayed.
func (in *serverMoveIn) takeKeptCode() {
	kept, found := keptMoveCodes(in.app, serverMoveCodeKept, serverMoveCodePrefix, time.Now(), nil)[serverMoveCodeKept]
	in.mu.Lock()
	defer in.mu.Unlock()
	if found && readServerMovedIn(in.app.DataDir()) == nil && os.MkdirAll(in.folder(kept.code.ID), 0o700) == nil {
		in.slot = &serverMoveInSlot{code: kept.code, encoded: kept.encoded, state: serverMoveInWaiting}
	} else if found {
		forgetMoveCode(in.app, serverMoveCodeKept)
	}
	parent := keptMoveCodesFolder(in.app)
	entries, _ := os.ReadDir(parent) // none read: none to let go of
	left := []string{}
	for _, entry := range entries {
		if entry.IsDir() && serverMoveIDPattern.MatchString(entry.Name()) && (in.slot == nil || entry.Name() != in.slot.code.ID) {
			left = append(left, filepath.Join(parent, entry.Name()))
		}
	}
	if len(left) > 0 {
		serverBackgroundOf(in.app).run("server move places left behind", func(context.Context) {
			for _, folder := range left {
				_ = os.RemoveAll(folder)
			}
		})
	}
}

func (in *serverMoveIn) folder(id string) string {
	return filepath.Join(in.app.DataDir(), core.LocalBackupsDirName, serverMoveInDir, id)
}

// current is the open place, closing one that ran out unused.
func (in *serverMoveIn) current() *serverMoveInSlot {
	if in.slot != nil && in.slot.state == serverMoveInWaiting && time.Now().UnixMilli() > in.slot.code.Expires {
		_ = os.RemoveAll(in.folder(in.slot.code.ID))
		forgetMoveCode(in.app, serverMoveCodeKept)
		in.slot = nil
	}
	return in.slot
}

func (in *serverMoveIn) project() administratorServerMoveIn {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.projectHeld()
}

// projectHeld is project with the lock held.
func (in *serverMoveIn) projectHeld() administratorServerMoveIn {
	if note := readServerMovedIn(in.app.DataDir()); note != nil {
		return administratorServerMoveIn{State: serverMoveInMoved, From: note.From, MovedAt: time.UnixMilli(note.At).UTC().Format(time.RFC3339),
			Expected: note.Expected, Actual: serverContentsShown(in.app)}
	}
	// dropped read: shown only; unread, no one is said to use it, and opening it asks again.
	people, _ := serverPeople(in.app)
	projected := administratorServerMoveIn{State: serverMoveInNone, People: people, ErrorCode: in.refused,
		LegalHold: errors.As(assertNoLegalHoldInFolder(context.Background(), in.app.DataDir()), new(serverHeldError))}
	if slot := in.current(); slot != nil {
		projected.State, projected.Restart, projected.ErrorCode = slot.state, slot.restart, slot.failed
		projected.ExpiresAt = time.UnixMilli(slot.code.Expires).UTC().Format(time.RFC3339)
		if slot.state == serverMoveInWaiting {
			projected.Code, projected.Comes = slot.encoded, time.Since(slot.comesAt) < 3*workspaceMoveWaitSaid
		}
	}
	return projected
}

func (in *serverMoveIn) read(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	return event.JSON(http.StatusOK, in.project())
}

// open makes the receiving place and its code. Only a server no one else
// uses takes a whole server: it is replaced, its own data kept aside for 7
// days as after any restore. A server with people moves a workspace instead.
func (in *serverMoveIn) open(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	// Who uses it decides: not read, nothing is opened.
	if people, err := serverPeople(event.App); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeServerMoveFailed, "Couldn't read who uses this server.", err)
	} else if people > 1 {
		return apiError(event, http.StatusConflict, errorCodeServerMoveNotEmpty,
			"Other people use this server; a whole server moves only to one no one else uses yet.")
	}
	if refused, err := refuseWhileServerHeld(event, "Moving another server here would replace", false); refused {
		return err
	}
	if pending, _, err := readRestoreStatus(event.App.DataDir()); err != nil || pending != nil || dataMovedAway(event.App) ||
		serverMoveOutOf(event.App).busy() {
		return apiError(event, http.StatusConflict, errorCodeServerMoveBusy, "This server is moving or restoring now.")
	}
	if backups, err := loadScheduledBackup(event.App); err != nil {
		return err
	} else if backups.StandbyEnabled {
		return apiError(event, http.StatusConflict, errorCodeServerMoveBusy, "This server is a standby; stop following first.")
	}
	// A key's call asks its person once this server can take one (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if slot := in.current(); slot != nil && slot.state != serverMoveInWaiting {
		return apiError(event, http.StatusConflict, errorCodeServerMoveBusy, "A server is moving here now.")
	} else if slot != nil {
		_ = os.RemoveAll(in.folder(slot.code.ID))
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeServerMoveFailed, "Couldn't make the code.", err)
	}
	code := serverMoveCode{To: serverMoveRequestOrigin(event.Request), ID: security.RandomStringWithAlphabet(20, "abcdefghijklmnopqrstuvwxyz0123456789"),
		Secret: hex.EncodeToString(secret), Release: ReleaseVersion(), Expires: time.Now().Add(serverMoveCodeFor).UnixMilli()}
	if public := requestOrigin(event.Request); public != "" && public != code.To {
		code.Also = public
	}
	if code.To == "" {
		code.To, code.Also = code.Also, ""
	}
	if err := os.MkdirAll(in.folder(code.ID), 0o700); err != nil || code.To == "" {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeServerMoveFailed, "Couldn't make the receiving place.", err)
	}
	in.slot = &serverMoveInSlot{code: code, encoded: encodeServerMoveCode(code), state: serverMoveInWaiting}
	in.refused = ""
	// Its hour holds through a start of this server (move_code_kept.go).
	if err := keepMoveCode(event.App, serverMoveCodeKept, in.slot.encoded, ""); err != nil {
		event.App.Logger().Warn("server move: the code couldn't be kept through a start", "error", err)
	}
	return event.JSON(http.StatusOK, in.projectHeld())
}

// close takes the receiving place back — one waiting, or one receiving that
// a finish failed in or an old server stopped sending to; the old server's
// move then stops and it takes changes again — or puts away the note of a
// move taken in. A place being restored is past taking back.
func (in *serverMoveIn) close(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	in.mu.Lock()
	if slot := in.current(); slot != nil && slot.state != serverMoveInRestoring {
		_ = os.RemoveAll(in.folder(slot.code.ID))
		forgetMoveCode(in.app, serverMoveCodeKept)
		in.slot = nil
	}
	_ = os.Remove(filepath.Join(event.App.DataDir(), serverMovedInName))
	in.refused = ""
	defer in.mu.Unlock()
	return event.JSON(http.StatusOK, in.projectHeld())
}

// held is the place a request names when it carries the place's secret.
func (in *serverMoveIn) held(event *core.RequestEvent) *serverMoveInSlot {
	id, secret, ok := event.Request.BasicAuth()
	if !ok || id != event.Request.PathValue("id") {
		return nil
	}
	slot := in.current()
	if slot == nil || slot.code.ID != id || subtle.ConstantTimeCompare([]byte(secret), []byte(slot.code.Secret)) != 1 {
		return nil
	}
	return slot
}

func serverMoveRefused(event *core.RequestEvent) error {
	event.Response.Header().Set("WWW-Authenticate", `Basic realm="leafen-move"`)
	return apiError(event, http.StatusUnauthorized, errorCodeServerMoveCodeInvalid, "That move code isn't open here.")
}

// info tells the old server this server's version before it stops.
func (in *serverMoveIn) info(event *core.RequestEvent) error {
	in.mu.Lock()
	slot := in.held(event)
	if slot != nil && event.Request.URL.Query().Has(workspaceMoveWaitMark) {
		in.keepOpen(slot)
	}
	in.mu.Unlock()
	if slot == nil {
		return serverMoveRefused(event)
	}
	schema, err := dataSchemaVersion(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeServerMoveFailed, "Couldn't read this server's version.", err)
	}
	return event.JSON(http.StatusOK, map[string]any{"release": ReleaseVersion(), "schemaVersion": schema, "state": slot.state})
}

// keepOpen keeps a code open while the old server finishes what goes on in it
// (server_move_wait.go), an hour at a time and no longer than a move waits
// after the code was made.
func (in *serverMoveIn) keepOpen(slot *serverMoveInSlot) {
	if slot.state != serverMoveInWaiting {
		return
	}
	now := time.Now()
	slot.comesAt = now
	if slot.code.Made == 0 {
		slot.code.Made = slot.code.Expires - serverMoveCodeFor.Milliseconds()
	}
	until := min(now.Add(serverMoveCodeFor).UnixMilli(), slot.code.Made+(workspaceMoveWaitsAtMost+serverMoveCodeFor).Milliseconds())
	// Kept again only every half of its hour.
	if until-slot.code.Expires < (serverMoveCodeFor / 2).Milliseconds() {
		return
	}
	slot.code.Expires = until
	if err := keepMoveCode(in.app, serverMoveCodeKept, encodeServerMoveCode(slot.code), ""); err != nil {
		in.app.Logger().Warn("server move: the code couldn't be kept while the server is coming", "error", err)
	}
}

// dav is the receiving place itself.
func (in *serverMoveIn) dav(event *core.RequestEvent) error {
	in.mu.Lock()
	slot := in.held(event)
	if slot != nil && (slot.state == serverMoveInWaiting || slot.state == serverMoveInReceiving) {
		// An old server sending again after a failed finish starts afresh.
		slot.state, slot.failed = serverMoveInReceiving, ""
	}
	in.mu.Unlock()
	if slot == nil || slot.state != serverMoveInReceiving {
		return serverMoveRefused(event)
	}
	readBodyOnce(event)
	handler := &webdav.Handler{Prefix: apiRoot + "/server-move/in/" + slot.code.ID + "/dav",
		FileSystem: serverMoveInFolder{webdav.Dir(in.folder(slot.code.ID))}, LockSystem: in.locks}
	handler.ServeHTTP(event.Response, event.Request)
	return nil
}

type serverMoveFinishInput struct {
	Snapshot string                        `json:"snapshot"`
	SHA256   string                        `json:"sha256"`
	From     string                        `json:"from"`
	Counts   administratorServerMoveCounts `json:"counts"`
	// Holder is the old server's replica mark, sealed: the new server goes
	// on with its replica, as the same server in another place.
	Holder string `json:"holder,omitempty"`
}

// finish puts the snapshot together, every file checked against its list,
// and has the next start move it in; a server that can starts again now.
func (in *serverMoveIn) finish(event *core.RequestEvent) error {
	in.mu.Lock()
	slot := in.held(event)
	if slot == nil || slot.state != serverMoveInReceiving {
		in.mu.Unlock()
		return serverMoveRefused(event)
	}
	slot.state = serverMoveInRestoring
	in.mu.Unlock()
	// A finish that fails leaves the place receiving, for the old server to
	// send again with the same code, and keeps why for this server's screen.
	fail := func(status int, code, message string, cause error) error {
		in.mu.Lock()
		slot.state, slot.failed = serverMoveInReceiving, code
		in.mu.Unlock()
		return apiErrorFrom(event, status, code, message, cause)
	}
	input := serverMoveFinishInput{}
	if err := event.BindBody(&input); err != nil || !restoreSnapshotNameValid(strings.TrimSpace(input.Snapshot)) {
		return fail(http.StatusBadRequest, errorCodeServerMoveFailed, "Name the snapshot that was sent.", nil)
	}
	// A legal hold put in force here since the code was made.
	if err := assertNoLegalHoldInFolder(event.Request.Context(), event.App.DataDir()); errors.Is(err, errLegalHoldUnavailable) {
		return fail(http.StatusServiceUnavailable, errorCodeLegalHoldUnavailable,
			"Couldn't read whether a legal hold is in force on the new server, so nothing was moved there.", err)
	} else if err != nil {
		return fail(http.StatusPreconditionFailed, errorCodeLegalHoldPreventsPermanentDelete,
			"A legal hold in force on the new server keeps what it holds, so nothing was moved there.", err)
	}
	if event.App.Store().Has(core.StoreKeyActiveBackup) {
		return fail(http.StatusConflict, errorCodeServerMoveBusy, "A backup or restore is running.", nil)
	}
	event.App.Store().Set(core.StoreKeyActiveBackup, "leafen-server-move")
	defer event.App.Store().Remove(core.StoreKeyActiveBackup)
	folder := in.folder(slot.code.ID)
	source, err := openScheduledBackupSnapshotWith(newFolderBackupStore(folder), scheduledBackupRootName,
		scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupSnapshotsName, strings.TrimSpace(input.Snapshot)),
		strings.TrimSpace(input.SHA256), passwordBackupSecret(slot.code.Secret))
	if err != nil {
		return fail(http.StatusUnprocessableEntity, errorCodeServerMoveIncomplete, "The snapshot that was sent can't be opened.", nil)
	}
	if err := requireRestoreSwitch(event.App.DataDir()); err != nil {
		return fail(http.StatusInternalServerError, errorCodeServerMoveFailed, "Couldn't put the snapshot together.", err)
	}
	work := restoreWorkDir(event.App.DataDir())
	staged := filepath.Join(work, restoreStagedName)
	if err := newRestoreFolder(staged); err != nil {
		return fail(http.StatusInternalServerError, errorCodeServerMoveFailed, "Couldn't put the snapshot together.", err)
	}
	if _, err := source.assemble(staged); err != nil {
		_ = dropRestoreFolder(staged)
		logDurableJobDiagnostic(event.App, errorCodeServerMoveFailed, newDiagnosticReference(), "", "server-move", "assemble", err)
		return fail(http.StatusUnprocessableEntity, errorCodeServerMoveIncomplete, "The snapshot doesn't hold what its list says.", nil)
	}
	// Data this server can't take isn't taken by trying again: the place
	// closes, and this server's screen says why (the old server's says only
	// that the move stopped).
	var refused restoreRefused
	if err := stagedRestoreRefusal(staged); errors.As(err, &refused) {
		_ = dropRestoreFolder(staged)
		code := refused.codeOr(errorCodeServerMoveFailed)
		in.mu.Lock()
		_ = os.RemoveAll(in.folder(slot.code.ID))
		forgetMoveCode(in.app, serverMoveCodeKept)
		in.slot, in.refused = nil, code
		in.mu.Unlock()
		return apiError(event, http.StatusUnprocessableEntity, code, "This server can't take that data: "+refused.message+".")
	}
	holder := []byte(nil)
	if input.Holder != "" {
		opened, err := openForMove(slot.code.Secret, input.Holder)
		if err != nil || json.Unmarshal(opened, &replicaHolder{}) != nil {
			return fail(http.StatusBadRequest, errorCodeServerMoveFailed, "The replica mark that was sent can't be opened.", nil)
		}
		holder = opened
	}
	now := time.Now()
	note := serverMovedIn{From: serverMoveOrigin(input.From), At: now.UnixMilli(), Expected: input.Counts}
	if err := leaveRestoreNote(staged, work, pendingRestore{
		Kind: restoreKindRestore, Phase: restorePhaseReady, Snapshot: strings.TrimSpace(input.Snapshot), SHA256: source.manifestSHA256,
		Source: restoreStagedName, Keep: restoreBeforePrefix + restoreStamp(now), RequestedAt: now.UnixMilli(), filesSettled: true,
	}, func() error { return writeRestoreFile(event.App.DataDir(), serverMovedInName, note) }); err != nil {
		_ = dropRestoreFolder(staged)
		return fail(http.StatusInternalServerError, errorCodeServerMoveFailed, "Couldn't put the snapshot together.", err)
	}
	// The mark stays through the restore as this machine's own, so it is
	// put in place of this server's before.
	if holder != nil {
		if err := replaceReplicaHolder(event.App.DataDir(), holder); err != nil {
			return fail(http.StatusInternalServerError, errorCodeServerMoveFailed, "Couldn't keep the replica mark.", err)
		}
	}
	_ = os.RemoveAll(folder)
	// The code is handed over: the restore follows, not its place.
	forgetMoveCode(event.App, serverMoveCodeKept)
	restart := restoreRestartMode(event.App)
	in.mu.Lock()
	slot.restart = restart
	in.mu.Unlock()
	if err := event.JSON(http.StatusAccepted, map[string]string{"restart": restart}); err != nil {
		return err
	}
	if restart == restoreRestartAutomatic {
		app := event.App
		time.AfterFunc(restoreRestartDelay, func() {
			if err := restartForRestore(app); err != nil {
				logDurableJobDiagnostic(app, errorCodeServerMoveFailed, newDiagnosticReference(), "", "server-move", "restart", err)
			}
		})
	}
	return nil
}
