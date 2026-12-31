//go:build !leafen_noapps

package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app's undo of a run is offered for a run that ended done, and run for
// no other (docs/apps.md, "undo"): a run that never started — the app was
// busy, stopped, refused — changed nothing, and one that broke midway did
// no one knows what, while the undo action finds what to take back by the
// run's input, as another run's (2026-11-16: "취소 동작 실행" on a run that
// found the app busy took away the row a later run made with the same
// input). Nor for one taken back already (app_run_undos.go). What a run
// changed in Leafen is still reverted page by page.
//
// A call that names a run is given what Leafen knows of it: the input it ran
// with, what it answered, and the rows and pages it changed — so the undo
// takes back those and need not look for them. They come from here, never
// from the caller.

// errAppRunNotUndoable refuses an undo of a run that didn't end done, or
// isn't the person's run of an action with that undo.
var errAppRunNotUndoable = errors.New("the run didn't finish, so the app can't undo it")

// appRunUndoing is the run an undo's call names, as its record has it.
type appRunUndoing struct {
	storedAppRunHistory
	// Output is NULL for a run from before answers were kept.
	Output *string `db:"undo_output"`
}

// runAppWorkerFunction runs one function of one of the app's workers and
// records the run — an undo of one of the person's runs only for a run that
// ended done and wasn't taken back.
func runAppWorkerFunction(ctx context.Context, app core.App, install storedAppInstall, manifest appManifest, run appRun) ([]byte, string, error) {
	undoing, err := appRunUndoingOf(app, install, manifest, run)
	if err != nil {
		return nil, "", err
	}
	if undoing != nil {
		if run.Input, err = undoing.input(app, run.Input); err != nil {
			return nil, "", err
		}
		run.Undoes = undoing.ID
	}
	return runAppWorker(ctx, app, install, manifest, run, nil)
}

// refuseAppRunUndo refuses a call that undoes a run it can't, before anyone
// is asked to approve it.
func refuseAppRunUndo(app core.App, install storedAppInstall, manifest appManifest, action appManifestAction, personID string, input any) error {
	call, err := json.Marshal(map[string]any{"input": input})
	if err != nil {
		return err
	}
	_, err = appRunUndoingOf(app, install, manifest, appRun{Trigger: "action", Ref: action.Key, Subject: personID, Input: call})
	return err
}

// appRunUndoRefused is whether an undo's call was refused for the run it names.
func appRunUndoRefused(err error) bool {
	return errors.Is(err, errAppRunNotUndoable) || errors.Is(err, errAppRunTakenBack) || errors.Is(err, errAppRunBeingReverted)
}

// refusedAppRunUndo answers an undo's call that was refused for its run.
func refusedAppRunUndo(event *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, errAppRunNotUndoable):
		return apiError(event, http.StatusConflict, errorCodeAppActionInvalid, "That run didn't finish, so the app can't undo it.")
	case errors.Is(err, errAppRunTakenBack):
		return apiError(event, http.StatusConflict, errorCodeAppRunTakenBack, "What that run did was undone already.")
	case errors.Is(err, errAppRunBeingReverted):
		return apiError(event, http.StatusConflict, errorCodeAppRunTakenBack, "What that run did is being undone now.")
	}
	return appPlatformFailure(event, err)
}

// appRunUndoingOf is the run a call of an action that undoes another names
// ({run, input}, as what the app did sends it), nil for any other call, and
// refuses one that isn't the person's run of this app, of an action whose
// undo it is, that ended done and wasn't taken back.
func appRunUndoingOf(app core.App, install storedAppInstall, manifest appManifest, run appRun) (*appRunUndoing, error) {
	if run.Trigger != "action" && run.Trigger != "tool" && run.Trigger != appQueueAutomation {
		return nil, nil
	}
	undoes := false
	for _, action := range manifest.Actions {
		undoes = undoes || action.Undo == run.Ref
	}
	call := struct {
		Input struct {
			Run   *string         `json:"run"`
			Input json.RawMessage `json:"input"`
		} `json:"input"`
	}{}
	if !undoes || json.Unmarshal(run.Input, &call) != nil || call.Input.Run == nil {
		return nil, nil
	}
	undoing := &appRunUndoing{}
	found, err := queryOne(app.DB().NewQuery(`SELECT `+appRunHistoryColumns+`, [[undo_output]] FROM {{leafen_app_runs}}
		WHERE [[id]] = {:run} AND [[install_id]] = {:install} AND [[subject]] = {:person} AND [[trigger]] IN ('action', 'tool', 'automation')`).
		Bind(dbx.Params{"run": *call.Input.Run, "install": install.ID, "person": run.Subject}), undoing)
	if err != nil {
		return nil, err
	}
	if !found {
		// An action may take a "run" of its own; one with its input too is
		// an undo of a run that isn't there.
		if call.Input.Input == nil {
			return nil, nil
		}
		return nil, errAppRunNotUndoable
	}
	action, known := appManifestActionByKey(manifest, undoing.Ref)
	if !known || action.Undo != run.Ref || undoing.Status != "ok" {
		return nil, errAppRunNotUndoable
	}
	undone, err := appRunUndoneByApp(app, undoing.ID)
	if err != nil {
		return nil, err
	}
	reverted, err := appRunRevertedAtAll(app, undoing.ID)
	if err != nil {
		return nil, err
	}
	if undone != appRunUndoneNot || reverted {
		return nil, errAppRunTakenBack
	}
	return undoing, nil
}
