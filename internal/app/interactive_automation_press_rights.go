package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who may run a button, and with what.
//
// A press is no change of the page the button is on: whoever reads the page
// presses it, and what each of its steps changes is the presser's own to
// change or not — a page's blocks by that page, a database's rows by that
// database, whose own share may give more than its page does or let its readers
// make pages in it. The maker lends nothing. A database's button acts on its
// row, so it takes the row's edit, whatever its steps reach.
//
// A lock keeps no button from its steps: it stops a slip of the hand, and a
// button is set up beforehand by someone who edits the page — a form's page
// kept locked with its button in use is what one is for. So a run asks what
// its presser may edit, never what is locked, as an automation does.
//
// A button with one step its presser can't do runs none of them. Its screen
// asks beforehand (readPageButtonsRefused) and shows it faded with why; a run
// is refused by the same judgment (refuseInteractiveAutomationSteps), and
// each change it makes is authorized again as its presser's own
// (authorizeInteractiveAutomationWrite), its rights having gone meanwhile.

var errInteractiveAutomationNotAllowed = errors.New("the button isn't this person's to run")

// interactiveAutomationLack is what a presser lacks for a button's step: one
// of the contract's pressRefusals, with the database it is about where they
// may read its name.
type interactiveAutomationLack struct {
	Reason   string
	Database string
}

func (lack *interactiveAutomationLack) Error() string {
	return errInteractiveAutomationNotAllowed.Error() + ": " + lack.Reason
}

// Is has a database one reads and can't edit refused as before where only
// whether a step may write there is asked: an automation's, whose words are
// its own.
func (lack *interactiveAutomationLack) Is(target error) bool {
	return target == errInteractiveAutomationNotAllowed ||
		target == errInteractiveAutomationNotFound && lack.Reason == interactiveAutomationPressRefusedDatabase
}

// interactiveAutomationLackOf is what a refused run says its presser lacks.
func interactiveAutomationLackOf(err error) (*interactiveAutomationLack, bool) {
	var lack *interactiveAutomationLack
	found := errors.As(err, &lack)
	return lack, found
}

func refuseInteractiveAutomationPage() error {
	return refuse(&interactiveAutomationLack{Reason: interactiveAutomationPressRefusedPage},
		"the page it adds blocks to is one you can read but not edit: ask whoever shared it with you for edit access")
}

// authorizeInteractiveAutomationPress authorizes a press of a button: its
// page's readers — the organization's people a web link brought in among them,
// whoever else it shows the page to pressing nothing there — and a database's
// button's by its row's edit.
func authorizeInteractiveAutomationPress(app core.App, principalID string, locator interactiveAutomationSourceLocator) (pageAuthorization, error) {
	authorization, err := authorizeInteractiveAutomationPresser(app, principalID, locator)
	if err != nil {
		return authorization, err
	}
	trashed, err := pageTrashHoldsOff(app, locator.PageID, principalID)
	if err == nil && trashed {
		err = refuse(&interactiveAutomationLack{Reason: interactiveAutomationPressRefusedTrash}, "the page the button is on is in the trash: restore it first")
	}
	return authorization, err
}

func authorizeInteractiveAutomationPresser(app core.App, principalID string, locator interactiveAutomationSourceLocator) (pageAuthorization, error) {
	if locator.Kind != interactiveAutomationSourceDatabaseButton {
		return authorizePageBody(app, principalID, locator.PageID, permissionWorkspaceRead)
	}
	authority, authorization, err := databaseRowPageMutationAuthorization(app, principalID, locator.RowID, permissionWorkspaceWrite)
	switch {
	case errors.Is(err, errDatabaseRowPageReadOnly):
		return pageAuthorization{}, refuse(&interactiveAutomationLack{Reason: interactiveAutomationPressRefusedRow},
			"the page of the database the button is in is one you can read but not edit: ask whoever shared it with you for edit access")
	case errors.Is(err, errDatabaseRowPageNotFound), errors.Is(err, errDatabaseRowPageInTrash):
		return pageAuthorization{}, refusalKeepingHold(err, errInteractiveAutomationNotFound)
	case err != nil:
		return pageAuthorization{}, err
	case authority.ContainerPageID != locator.PageID || authority.DataSourceID != locator.DatabaseID:
		return pageAuthorization{}, errInteractiveAutomationNotFound
	}
	return authorization, nil
}

// refuseInteractiveAutomationSteps refuses a run of which a step isn't its
// presser's to do, naming the first; first is the first step's place in the
// run.
func refuseInteractiveAutomationSteps(app core.App, authorization pageAuthorization, actions []interactiveAutomationAction, first int) error {
	decided := map[string]error{}
	for index, action := range actions {
		var err error
		databaseID, field, adds := "", "databaseId", false
		switch action.Type {
		case interactiveAutomationActionInsertBlocks:
			err = authorizeInteractiveAutomationBlocks(app, authorization)
		case interactiveAutomationActionRunAppAction:
			err = refuseInteractiveAutomationAppAction(app, authorization, action)
		case interactiveAutomationActionAddPage:
			databaseID, adds = action.DatabaseID, true
		case interactiveAutomationActionEditPages, interactiveAutomationActionArchivePages, interactiveAutomationActionSetPageIcon:
			// The row the button is on is what the press itself took (authorizeInteractiveAutomationPress).
			if !interactiveAutomationTargetsThisPage(action) {
				databaseID, field = automationTargetDatabaseID(action), "target.databaseId"
			}
		}
		if databaseID != "" {
			key := field + databaseID
			known := false
			if err, known = decided[key]; !known {
				err = refuseInteractiveAutomationDatabase(app, authorization, databaseID, field, adds)
				decided[key] = err
			}
		}
		if err != nil {
			return automationActionAt(err, first+index)
		}
	}
	return nil
}

// refuseSteps refuses a run about to begin of which a step isn't its presser's.
func (run *interactiveAutomationButtonRun) refuseSteps(app core.App, authorization pageAuthorization, actions []interactiveAutomationAction) error {
	if run.locator.Kind == interactiveAutomationSourceLegacyTemplate {
		return authorizeInteractiveAutomationBlocks(app, authorization)
	}
	return refuseInteractiveAutomationSteps(app, authorization, actions, 0)
}

// authorizeInteractiveAutomationBlocks lets a run add blocks to its page:
// the page's editors alone.
func authorizeInteractiveAutomationBlocks(app core.App, authorization pageAuthorization) error {
	_, err := authorizePageBody(app, authorization.Workspace.PrincipalID, authorization.Page.Id, permissionWorkspaceWrite)
	if isPermissionDenied(err) && pageAccessHeld(err) == "" && !isGuestMFARequired(err) {
		return refuseInteractiveAutomationPage()
	}
	return err
}

// refuseInteractiveAutomationDatabase refuses a step whose database isn't
// there, or isn't the presser's to write to as it does.
func refuseInteractiveAutomationDatabase(app core.App, authorization pageAuthorization, databaseID, field string, adds bool) error {
	var pageID string
	found, err := queryRow(app.DB().NewQuery(`SELECT [[source]].[[page_id]] FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[owner]] = {:owner} AND [[source]].[[id]] = {:id}
			AND `+databaseSourceNotTrashedSQL("[[source]].[[id]]")).Bind(dbx.Params{
		"owner": authorization.Workspace.OwnerID, "id": databaseID,
	}), &pageID)
	if err != nil {
		return err
	}
	if !found {
		return automationNotFound("%s %s", field, automationDatabaseGoneWords)
	}
	err = authorizeInteractiveAutomationTargetDatabase(app, authorization, pageID, databaseID, adds)
	if lack, lacks := interactiveAutomationLackOf(err); lacks {
		return refuse(lack, "%s names a database you can read but not edit: ask whoever shared it with you for edit access", field)
	}
	if errors.Is(err, errInteractiveAutomationNotFound) {
		words := automationDatabaseClosedWords(app, authorization.Workspace.PrincipalID, pageID)
		return refusalKeepingHold(err, refusalOnPage(automationNotFound("%s %s", field, words), pageID))
	}
	return err
}

// authorizeInteractiveAutomationTargetDatabase lets a run write a database's
// rows — or, where it only adds, make pages there: one in the same workspace,
// not in the trash, whose page or whose own share gives whoever runs it that.
// One they read and can't write to is what they lack; anything else reads as
// not found, and one an operation holds for a while says so with it
// (refusedAsHeld).
func authorizeInteractiveAutomationTargetDatabase(app core.App, authorization pageAuthorization, pageID, databaseID string, adds bool) error {
	principalID := authorization.Workspace.PrincipalID
	target, err := authorizePageBody(app, principalID, pageID, permissionWorkspaceWrite)
	if adds {
		target, err = authorizeSourceItemMaking(app, principalID, pageID, databaseID, target, err)
	} else {
		target, err = authorizeSourceEditedAlone(app, principalID, pageID, databaseID, target, err)
	}
	if isPermissionDenied(err) {
		busy, heldErr := pageHeldForNow(app, pageID)
		if heldErr != nil {
			return heldErr
		}
		if busy != "" {
			return heldRefusal{busy: busy, cause: errInteractiveAutomationNotFound}
		}
		return interactiveAutomationDatabaseLack(app, authorization, pageID, databaseID)
	}
	if err != nil {
		return err
	}
	if target.Workspace.WorkspaceID != authorization.Workspace.WorkspaceID || target.Workspace.OwnerID != authorization.Workspace.OwnerID {
		return errInteractiveAutomationNotFound
	}
	if trashed, err := pageInTrashPath(app, pageID); err != nil {
		return err
	} else if trashed {
		return errInteractiveAutomationNotFound
	}
	return nil
}

// interactiveAutomationDatabaseLack is a database one can't write to: named
// where they read it, and as one not there where they don't.
func interactiveAutomationDatabaseLack(app core.App, authorization pageAuthorization, pageID, databaseID string) error {
	principalID := authorization.Workspace.PrincipalID
	reader, err := authorizeSourceReader(app, principalID, pageID, databaseID)
	if isPermissionDenied(err) || err == nil && reader.Workspace.WorkspaceID != authorization.Workspace.WorkspaceID {
		return errInteractiveAutomationNotFound
	}
	if err != nil {
		return err
	}
	if trashed, err := pageInTrashPath(app, pageID); err != nil {
		return err
	} else if trashed {
		return errInteractiveAutomationNotFound
	}
	// Its own name as they read it, or its page's, which is an untitled full-page database's.
	name := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": databaseID}), &name); err != nil {
		return err
	}
	if strings.TrimSpace(name) != "" {
		sourceNamesAsReadKnowing(app, personCloserKnowing(app, principalID), map[string]*string{databaseID: &name})
	} else if reader.Page.GetString("kind") == pageKindDatabase {
		name = pageTitleAsRead(app, principalID, reader.Page)
	}
	return &interactiveAutomationLack{Reason: interactiveAutomationPressRefusedDatabase, Database: name}
}

// authorizeInteractiveAutomationWrite authorizes what a turn of a run writes
// to its own page, as a change of its presser's (authorizeGraphWriter): the
// page's, a database's it shares by its own, or the values of the button's
// row, by the row's own share.
func authorizeInteractiveAutomationWrite(
	app core.App, principalID string, locator interactiveAutomationSourceLocator, pressed pageAuthorization, input graphMutationInput,
) (pageAuthorization, error) {
	if len(input.Operations) == 0 && len(input.TextUpdates) == 0 {
		return pressed, nil
	}
	authorization, err := authorizeGraphWriter(app, principalID, locator.PageID, input)
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) {
		return authorization, err
	}
	if locator.Kind != interactiveAutomationSourceDatabaseButton || !graphMutationOfOperationsAlone(input) {
		return pageAuthorization{}, refuseInteractiveAutomationPage()
	}
	for _, operation := range input.Operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil || operation.Row.ID != locator.RowID {
			return pageAuthorization{}, refuseInteractiveAutomationPage()
		}
	}
	return pressed, nil
}
