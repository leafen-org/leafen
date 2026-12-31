package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A button's run is a step of the history ⌘Z takes from: it is taken back and
// done again as often as the keys go over it, each time a turn of the run,
// kept with it. An undo notes what it takes back, and a redo does that again
// and no more: a value, a page or an archive changed since is left as it is
// now, either way. Neither sends anything again — an email, a notification, a
// webhook, a Slack message went when the button was pressed. Whoever pressed
// it takes a turn with what they may change now. The values it set and the
// pages it made turn together or not at all; a page whose archive or icon
// isn't theirs to change stays as it is and is counted, as in the run itself
// (interactive_automation_row_page_rights.go).

// interactiveAutomationTakenBack is what an undo of a run took back.
type interactiveAutomationTakenBack struct {
	// Values are the properties returned to what they held, by row.
	Values map[string][]string `json:"values,omitempty"`
	// Rows are those the run made, sent to the trash.
	Rows []string `json:"rows,omitempty"`
	// Archives and Icons are the rows brought back from the archive, and
	// those given back their icon.
	Archives []string `json:"archives,omitempty"`
	Icons    []string `json:"icons,omitempty"`
	// Blocks is set where it removed blocks the run added, which no redo
	// brings back: a screen that would leaves them to itself (keepBlocks).
	Blocks bool `json:"blocks,omitzero"`
}

func (taken *interactiveAutomationTakenBack) noteValues(rowID string, values map[string]graphRowValue) {
	if len(values) == 0 {
		return
	}
	if taken.Values == nil {
		taken.Values = map[string][]string{}
	}
	for propertyID := range values {
		taken.Values[rowID] = append(taken.Values[rowID], propertyID)
	}
	slices.Sort(taken.Values[rowID])
}

// turns reports whether the request takes a run back or does it again.
func (input interactiveAutomationExecuteInput) turns() bool { return input.Undo || input.Redo }

// phaseToken tells a request's phase from the run's others: the question or
// the stop it goes on from, or, taking back what was done again, which turn
// it is.
func (input interactiveAutomationExecuteInput) phaseToken(turn int) string {
	if input.turns() && turn > 0 {
		return fmt.Sprintf("turn:%d", turn)
	}
	return input.ConfirmationToken + input.ContinuationToken
}

// interactiveAutomationTurnsTaken is how many turns a run has taken, for a
// request to take another.
func interactiveAutomationTurnsTaken(app core.App, actorID string, input interactiveAutomationExecuteInput) (int, error) {
	if !input.turns() {
		return 0, nil
	}
	stored, found, err := loadInteractiveAutomationExecution(app, actorID, input.ExecutionID)
	if err != nil || !found {
		return 0, err
	}
	kept := storedInteractiveAutomationResult{}
	if json.Unmarshal([]byte(stored.ResultJSON), &kept) != nil || kept.Progress == nil {
		return 0, nil // the turn itself refuses a run it can't read
	}
	return kept.Progress.Turns, nil
}

// prepareTurn plans the turn a request asks for; one it has taken already is
// answered as it was.
func (run *interactiveAutomationButtonRun) prepareTurn(app core.App, auth pageAuthorization, doc *crdt.Doc) (graphMutationInput, error) {
	progress, forward := run.progress, run.input.Redo
	switch {
	case progress != nil && progress.Undone != forward && (run.input.Undo || progress.Turns > 0):
		return run.replay(run.stored)
	case forward && (progress == nil || !progress.Undone || progress.TakenBack == nil):
		return graphMutationInput{}, errAutomationNotUndone
	case forward && progress.TakenBack.Blocks:
		return graphMutationInput{}, errAutomationRedoBlocks
	}
	input, taken := graphMutationInput{}, &interactiveAutomationTakenBack{}
	if forward {
		taken = progress.TakenBack
	} else {
		var err error
		if input, err = interactiveAutomationUndoInput(app, auth.Page.Id, doc, progress, run.input.KeepBlocks); err != nil {
			return input, err
		}
		taken.Blocks = len(input.Operations) > 0
	}
	rows, err := interactiveAutomationTurnRowOperations(app, auth.Workspace.OwnerID, progress, taken, forward)
	if err != nil {
		return input, err
	}
	if err := refuseInteractiveAutomationTurn(app, run.user.Id, auth.Page.Id, rows, taken); err != nil {
		return input, err
	}
	progress.TakenBack = taken
	input.Operations = append(input.Operations, rows[auth.Page.Id]...)
	delete(rows, auth.Page.Id)
	progress.OtherPages = interactiveAutomationTurnOtherPages(
		interactiveAutomationPhaseID(run.user.Id, run.input.ExecutionID, run.input.phaseToken(progress.Turns), run.input.Undo), rows)
	run.response = interactiveAutomationExecuteResponse{Receipt: &interactiveAutomationReceipt{ExecutionID: run.input.ExecutionID},
		Undone: !forward, CanUndo: forward}
	run.graphInput = input
	return input, nil
}

// refuseInteractiveAutomationTurn asks, before a turn changes anything, whether
// the person may change now all it would beyond the button's own page, whose
// change is judged as it is made: the values in the databases of other pages,
// and the rows it sends to the trash or brings back.
func refuseInteractiveAutomationTurn(app core.App, principalID, pageID string, rows map[string][]graphOperation, taken *interactiveAutomationTakenBack) error {
	for page, operations := range rows {
		if page == pageID {
			continue
		}
		_, err := authorizeGraphWriter(app, principalID, page, graphMutationInput{Operations: operations})
		if err == nil {
			err = refuseRowValueWrites(app, principalID, false, operations)
		}
		if err != nil {
			return interactiveAutomationTurnRefusal(err)
		}
	}
	for _, id := range taken.Rows {
		authority, err := loadDatabaseRowPageAuthority(app, id)
		if errors.Is(err, errDatabaseRowPageNotFound) {
			continue // gone for good since: there is nothing of it to turn
		}
		if err == nil {
			_, err = authorizeDatabaseRowPageAuthority(app, principalID, authority, permissionWorkspaceWrite)
		}
		if err != nil {
			return interactiveAutomationTurnRefusal(err)
		}
	}
	return nil
}

// interactiveAutomationTurnRefusal says a page is one the person can't change
// now; one that is only held a moment says so itself.
func interactiveAutomationTurnRefusal(err error) error {
	if pageAccessHeld(err) == "" && (isPermissionDenied(err) || isRowValueWriteRefusal(err) || errors.Is(err, errInteractiveAutomationNotAllowed) ||
		errors.Is(err, errDatabaseRowPageNotFound) || errors.Is(err, errDatabaseRowPageReadOnly)) {
		return errAutomationTurnPages
	}
	return err
}

// finishTurn turns the run's archives and icons, in the turn's own
// transaction, and keeps how the run stands now.
func (run *interactiveAutomationButtonRun) finishTurn(app core.App, auth pageAuthorization) error {
	progress := run.progress
	taken := progress.TakenBack
	var err error
	if run.input.Undo {
		if taken.Archives, err = turnInteractiveAutomationArchives(app, auth, progress, slices.Sorted(maps.Keys(progress.UndoArchives)), false); err != nil {
			return err
		}
		if taken.Icons, err = turnInteractiveAutomationPageIcons(app, auth, progress, slices.Sorted(maps.Keys(progress.UndoIcons)), false); err != nil {
			return err
		}
	} else {
		if _, err = turnInteractiveAutomationPageIcons(app, auth, progress, taken.Icons, true); err != nil {
			return err
		}
		if _, err = turnInteractiveAutomationArchives(app, auth, progress, taken.Archives, true); err != nil {
			return err
		}
	}
	progress.Undone, progress.Done = run.input.Undo, true
	progress.Turns++
	run.response.Effects.Left = progress.left.effects()
	return saveInteractiveAutomationResult(app, run.stored, run.found, run.response, progress)
}

// turnInteractiveAutomationArchives brings a run's archived rows back to their
// views, or archives them again; the rows it turned, each that wasn't so
// already.
func turnInteractiveAutomationArchives(app core.App, auth pageAuthorization, progress *interactiveAutomationProgress, ids []string, archived bool) ([]string, error) {
	turned, at := []string{}, time.Now().UTC().Format(time.RFC3339Nano)
	left, read := interactiveAutomationLeftPages{}, withAccessMemo(app)
	for _, id := range ids {
		_, refusal := authorizeDatabaseRowPageArchive(read, auth.Workspace.PrincipalID, id, archived)
		if takes, err := left.takes(id, refusal); err != nil {
			return nil, err
		} else if !takes {
			continue
		}
		changed, err := applyDatabaseRowPageArchiveState(
			app, id, auth.Workspace.WorkspaceID, progress.UndoArchives[id], auth.Workspace.PrincipalID, archived, at,
		)
		if err != nil {
			return nil, err
		}
		if !changed {
			continue
		}
		if err := announceDatabaseRowPageChange(app, id); err != nil {
			return nil, err
		}
		turned = append(turned, id)
	}
	return turned, progress.leaves(left, len(ids))
}

// turnInteractiveAutomationPageIcons gives a run's row pages the icon each had
// before it, or, forward, the one it set, where they still show the other; the
// rows it turned.
func turnInteractiveAutomationPageIcons(app core.App, auth pageAuthorization, progress *interactiveAutomationProgress, ids []string, forward bool) ([]string, error) {
	turned := []string{}
	left, read := interactiveAutomationLeftPages{}, withAccessMemo(app)
	for _, id := range ids {
		refusal := interactiveAutomationRowPageIcon(read, auth.Workspace.PrincipalID, id)
		if takes, err := left.takes(id, refusal); err != nil {
			return nil, err
		} else if !takes {
			continue
		}
		icon := progress.UndoIcons[id]
		from, fromType, to, toType := icon.SetIcon, icon.SetIconType, icon.Icon, icon.IconType
		if forward {
			from, fromType, to, toType = to, toType, from, fromType
		}
		authority, err := readDatabaseRowPageAuthority(app, id)
		if errors.Is(err, errDatabaseRowPageNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if authority.Icon != from || authority.IconType != fromType {
			continue
		}
		if err := updateDatabaseRowPagePresentation(
			app, id, auth.Workspace.WorkspaceID, icon.PageID, auth.Workspace.PrincipalID, to, toType,
		); err != nil {
			return nil, err
		}
		if err := announceDatabaseRowPageChange(app, id); err != nil {
			return nil, err
		}
		turned = append(turned, id)
	}
	return turned, progress.leaves(left, len(ids))
}

// interactiveAutomationTurnOtherPages are a turn's writes to other pages'
// rows, each page's once.
func interactiveAutomationTurnOtherPages(phase string, rows map[string][]graphOperation) []interactiveAutomationOtherPageWrite {
	writes := make([]interactiveAutomationOtherPageWrite, 0, len(rows))
	for _, page := range slices.Sorted(maps.Keys(rows)) {
		writes = append(writes, interactiveAutomationOtherPageWrite{Phase: phase, PageID: page, Operations: rows[page]})
	}
	return writes
}

// moveInteractiveAutomationTurnRows sends the rows a run made to the trash as
// a page deleted here goes, or, the run done again, brings those back that its
// undo sent there. A repeat of the turn goes on where the first stopped.
func moveInteractiveAutomationTurnRows(ctx context.Context, ygo *pocketBaseYgoPersistence, principalID, executionID string, progress *interactiveAutomationProgress) error {
	if progress.TakenBack == nil {
		return nil
	}
	for _, id := range progress.TakenBack.Rows {
		authority, err := authorizeDatabaseRowPageInTrash(ygo.app, principalID, id, permissionWorkspaceWrite)
		if errors.Is(err, errDatabaseRowPageNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if (authority.TrashedAt != 0) == progress.Undone {
			continue
		}
		if _, err := ygo.changeDatabaseRowTrash(ctx, principalID, id, databaseRowPageActionInput{
			RequestID: automationStableID("hbt", executionID, id, fmt.Sprint(progress.Turns)), ExpectedAuthorityRevision: authority.AuthorityRevision,
		}, progress.Undone); err != nil {
			return err
		}
	}
	return nil
}
