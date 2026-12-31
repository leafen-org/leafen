package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A whole server's move begins once the work that was going on in it when it
// was asked for is done, as a workspace's does (workspace_move_wait.go):
// imports, copies, moves of pages, files being uploaded. Moved in the middle
// of an import of 200 files, the new server had 24 of them.
//
// Until then nothing is fenced: the server takes changes as before, and what
// it waits for is told, read anew each time. Work begun after the move was
// asked for isn't waited for — a server of many people is never without some
// — and goes on there, its files with it (import_files_carried.go). The new
// server keeps its code open meanwhile. This server started again waits on;
// after a day the move stops, saying what it waited for; an administrator
// may cancel it before.

// serverMoveLeaving is a move asked for that waits: what it begins with.
type serverMoveLeaving struct {
	Code    serverMoveCode `json:"code"`
	From    string         `json:"from"`
	Release string         `json:"release"`
	Asked   int64          `json:"asked"`
}

// serverMoveLeavingName is that move as kept through a start of this server,
// sealed as a waiting code is (move_code_kept.go) and in the same folder,
// which no backup or replica carries.
const serverMoveLeavingName = "leaving.json"

func serverMoveLeavingPath(app core.App) string {
	return filepath.Join(keptMoveCodesFolder(app), serverMoveLeavingName)
}

func keepServerMoveLeaving(app core.App, leaving serverMoveLeaving) error {
	content, err := json.Marshal(leaving)
	if err != nil {
		return err
	}
	sealed, err := encryptAdministratorSetting(app, cipherMoveCode, string(content))
	if err != nil {
		return err
	}
	return writeFileDurably(keptMoveCodesFolder(app), serverMoveLeavingName, []byte(sealed))
}

func forgetServerMoveLeaving(app core.App) { _ = os.Remove(serverMoveLeavingPath(app)) }

// readServerMoveLeaving is the move kept; false for none, or one that no
// longer opens, which is let go of.
func readServerMoveLeaving(app core.App) (serverMoveLeaving, bool) {
	leaving := serverMoveLeaving{}
	sealed, err := os.ReadFile(serverMoveLeavingPath(app))
	if err != nil {
		return leaving, false
	}
	content, err := decryptAdministratorSetting(app, string(sealed))
	if err != nil || json.Unmarshal([]byte(content), &leaving) != nil || !serverMoveIDPattern.MatchString(leaving.Code.ID) {
		app.Logger().Warn("server move: one that waited couldn't be read, and doesn't begin", "error", err)
		forgetServerMoveLeaving(app)
		return leaving, false
	}
	return leaving, true
}

// moveStatus is the move as it is told, what it waits for read anew.
func (out *serverMoveOut) moveStatus() administratorServerMoveOut {
	out.mu.Lock()
	status, leaving := out.status, out.leaving
	out.mu.Unlock()
	if status.State == serverMoveOutWaiting {
		// dropped read: shown only; unread, it is told at the next look
		waits, _ := serverMoveWaitsOf(out.app, leaving.Asked)
		status.Waits = serverMoveWaitsSaid(waits)
	}
	return status
}

func serverMoveWaitsSaid(waits []workspaceMoveWait) []administratorServerMoveWait {
	said := make([]administratorServerMoveWait, 0, len(waits))
	for _, wait := range waits {
		said = append(said, administratorServerMoveWait(wait))
	}
	return said
}

// wait has a move begin once what goes on is done, or at once where nothing
// does.
func (out *serverMoveOut) wait(leaving serverMoveLeaving) {
	ctx, letGo := context.WithCancel(context.Background())
	out.mu.Lock()
	out.leaving, out.letGo = leaving, letGo
	out.status = administratorServerMoveOut{State: serverMoveOutWaiting, To: leaving.Code.To, Release: leaving.Release,
		StartedAt: time.UnixMilli(leaving.Asked).UTC().Format(time.RFC3339)}
	out.mu.Unlock()
	if !serverBackgroundOf(out.app).run("server move", func(stop context.Context) {
		defer letGo()
		defer context.AfterFunc(stop, letGo)()
		out.waitToMove(ctx, leaving)
	}) {
		letGo()
	}
}

// waitOn goes on with a move that waited when this server stopped.
func (out *serverMoveOut) waitOn() {
	leaving, kept := readServerMoveLeaving(out.app)
	if !kept {
		return
	}
	if dataMovedAway(out.app) {
		forgetServerMoveLeaving(out.app)
		return
	}
	out.wait(leaving)
}

// begin takes a move that still waits to its copying; false for one canceled
// meanwhile.
func (out *serverMoveOut) begin(leaving serverMoveLeaving) bool {
	counts := serverContentsShown(out.app)
	out.mu.Lock()
	defer out.mu.Unlock()
	if out.status.State != serverMoveOutWaiting || out.leaving != leaving {
		return false
	}
	out.status.State, out.status.Counts = serverMoveOutCopying, counts
	out.leaving, out.letGo = serverMoveLeaving{}, nil
	forgetServerMoveLeaving(out.app)
	return true
}

func (out *serverMoveOut) waitToMove(ctx context.Context, leaving serverMoveLeaving) {
	app, asked := out.app, time.UnixMilli(leaving.Asked)
	stop := func(code string, err error) {
		// dropped read: told beside why it stopped; unread, it is why alone
		waits, _ := serverMoveWaitsOf(app, leaving.Asked)
		out.mu.Lock()
		waited := ctx.Err() == nil && out.status.State == serverMoveOutWaiting && out.leaving == leaving
		if waited {
			out.status.State, out.status.ErrorCode, out.status.Waits = serverMoveOutFailed, code, serverMoveWaitsSaid(waits)
			out.leaving, out.letGo = serverMoveLeaving{}, nil
			forgetServerMoveLeaving(app)
		}
		out.mu.Unlock()
		if waited {
			app.Logger().Warn("server move: it stopped while it waited", "code", code, "error", err)
		}
	}
	said, unanswered := time.Time{}, time.Time{}
	for {
		waits, err := serverMoveWaitsOf(app, leaving.Asked)
		// A backup being written, or a restore asked for, is waited for too.
		if err == nil && len(waits) == 0 && !app.Store().Has(core.StoreKeyActiveBackup) && !restoreAsked(app) {
			code, err := out.askedAgain(ctx, leaving)
			switch {
			case code == "":
				if out.begin(leaving) {
					go out.run(leaving.Code, leaving.From)
				}
				return
			case code == errorCodeServerMoveUnreachable:
				// A new server that doesn't answer just now is asked again for a while.
				if unanswered.IsZero() {
					unanswered = time.Now()
				}
				if time.Since(unanswered) >= workspaceMoveWaitAnswer {
					stop(code, err)
					return
				}
			default:
				stop(code, err)
				return
			}
		}
		if time.Since(asked) > workspaceMoveWaitsAtMost {
			stop(errorCodeServerMoveWaited, errors.New("it waited its day"))
			return
		}
		if len(waits) > 0 && time.Since(said) >= workspaceMoveWaitSaid {
			said = time.Now()
			// Not reached, it is told again; it is asked for real once the move begins.
			if response, err := serverMoveAsk(ctx, leaving.Code, leaving.Code.To, http.MethodGet, "?"+workspaceMoveWaitMark+"=1", nil, 30*time.Second); err == nil {
				_ = response.Body.Close()
				if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusNotFound {
					stop(errorCodeServerMoveCodeInvalid, errors.New("the new server let go of the code"))
					return
				}
			}
		}
		if !waitUnlessStopped(ctx, workspaceMoveWaitLook) {
			return
		}
	}
}

// restoreAsked says whether this server starts again to restore, or whether
// it does can't be read.
func restoreAsked(app core.App) bool {
	pending, _, err := readRestoreStatus(app.DataDir())
	return err != nil || pending != nil
}

// askedAgain asks the new server once more, as when the move was asked for:
// "" where it takes this server, or the code of why it doesn't.
func (out *serverMoveOut) askedAgain(ctx context.Context, leaving serverMoveLeaving) (string, error) {
	leaving.Code.Also = ""
	_, _, code, err := askServerMoveTo(ctx, out.app, leaving.Code)
	return code, err
}

// cancel ends a move that still waits: nothing went yet, and its code stays
// good on the new server for as long as it says.
func (out *serverMoveOut) cancel(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	out.mu.Lock()
	waits, letGo := out.status.State == serverMoveOutWaiting, out.letGo
	if waits {
		out.status = administratorServerMoveOut{State: serverMoveOutNone}
		out.leaving, out.letGo = serverMoveLeaving{}, nil
		forgetServerMoveLeaving(event.App)
	}
	out.mu.Unlock()
	if !waits {
		return apiError(event, http.StatusConflict, errorCodeServerMoveBusy, "No move of this server waits to begin.")
	}
	if letGo != nil {
		letGo()
	}
	return event.JSON(http.StatusOK, out.moveStatus())
}
