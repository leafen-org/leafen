package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a button or an automation writes on a row's own page — its archive,
// its icon — is what whoever it runs as may do there: whoever pressed the
// button, or whoever last saved or turned on the automation, by the row
// page's own sharing (authorizeDatabaseRowPageArchive,
// interactiveAutomationRowPageIcon). To change the database is not to change
// every row of it, a row's sharing being its own. A lock keeps neither from
// them (interactive_automation_press_rights.go), though the page's own menu
// does.
//
// A row that isn't theirs to change so is left as it is and the run goes on
// with the rest, as it is where a step sets values in it
// (interactive_automation_row_values_rights.go). It is counted among what the
// run left by why (interactiveAutomationLeftPages), so its notice doesn't say
// it was changed; one closed to them is not counted, as nothing there is told
// of it.

const (
	interactiveAutomationLeftReadOnly = "read_only"
	interactiveAutomationLeftGuest    = "guest"
)

// interactiveAutomationRowPageLeft is whether a refusal of the menu's
// decision leaves the row as it is, and why, "" for a row the person has no
// sight of or that is gone. A page held for a moment by an operation is no
// such refusal: a button says so and an automation waits.
func interactiveAutomationRowPageLeft(err error) (string, bool) {
	switch {
	case err == nil || refusedAsHeld(err) != "":
		return "", false
	case errors.Is(err, errDatabaseRowPageGuestArchive):
		return interactiveAutomationLeftGuest, true
	case errors.Is(err, errDatabaseRowPageReadOnly):
		return interactiveAutomationLeftReadOnly, true
	case errors.Is(err, errDatabaseRowPageNotFound), isPermissionDenied(err):
		return "", true
	}
	return "", false
}

// interactiveAutomationLeftPages are the rows a run or its undo left as they
// were, by row, each with why ("" for one it tells nothing of).
type interactiveAutomationLeftPages map[string]string

// takes asks the menu's decision of a row: whether the run may write there,
// the row noted with why where it may not. One moved to the trash since is
// passed over: nobody changes it there.
func (left interactiveAutomationLeftPages) takes(rowID string, refusal error) (bool, error) {
	if refusal == nil {
		return true, nil
	}
	if errors.Is(refusal, errDatabaseRowPageInTrash) {
		return false, nil
	}
	why, leaves := interactiveAutomationRowPageLeft(refusal)
	if !leaves {
		return false, refusal
	}
	left[rowID] = why
	return false, nil
}

// effects are how many rows were left for each reason the run tells.
func (left interactiveAutomationLeftPages) effects() []interactiveAutomationEffectLeft {
	counts := map[string]int{}
	for _, why := range left {
		counts[why]++
	}
	told := []interactiveAutomationEffectLeft{}
	for _, why := range []string{interactiveAutomationLeftReadOnly, interactiveAutomationLeftGuest} {
		if counts[why] > 0 {
			told = append(told, interactiveAutomationEffectLeft{Reason: why, Count: counts[why]})
		}
	}
	return told
}

// refusal is what an undo that could take back none of its rows answers, as
// one that can't take back their values does; nil where it left none.
func (left interactiveAutomationLeftPages) refusal() error {
	if len(left) == 0 {
		return nil
	}
	return unlinkedRowDeniedError()
}

// interactiveAutomationRowPageIcon is who has a button or an automation set a
// row page's icon: whoever may write the row.
func interactiveAutomationRowPageIcon(app core.App, principalID, rowID string) error {
	_, err := authorizeDatabaseRowOrTemplatePage(app, principalID, rowID, permissionWorkspaceWrite)
	return err
}

// admitInteractiveAutomationRowPageWrites leaves out of a run's plan the rows
// it may not archive or give an icon, and says which it left and why. Every
// road to those writes — a button, an automation, a run done again — comes
// through here before them.
func admitInteractiveAutomationRowPageWrites(
	app core.App, authorization pageAuthorization, plan *interactiveAutomationPlan,
) (interactiveAutomationLeftPages, error) {
	left := interactiveAutomationLeftPages{}
	if len(plan.Archives) == 0 && len(plan.PageIcons) == 0 {
		return left, nil
	}
	person, read := authorization.Workspace.PrincipalID, withAccessMemo(app)
	icons := make([]plannedInteractiveAutomationPageIcon, 0, len(plan.PageIcons))
	for _, icon := range plan.PageIcons {
		refusal := interactiveAutomationRowPageIcon(read, person, icon.RowID)
		if takes, err := left.takes(icon.RowID, refusal); err != nil {
			return nil, err
		} else if takes {
			icons = append(icons, icon)
		}
	}
	archives := make([]plannedInteractiveAutomationArchive, 0, len(plan.Archives))
	for _, archive := range plan.Archives {
		_, refusal := authorizeDatabaseRowPageArchive(read, person, archive.RowID, true)
		if takes, err := left.takes(archive.RowID, refusal); err != nil {
			return nil, err
		} else if takes {
			archives = append(archives, archive)
		}
	}
	plan.PageIcons, plan.Archives = icons, archives
	return left, nil
}

// leaves keeps the rows an undo left as they were, of the ones it was to take
// back; one that left them all is refused, having undone nothing there.
func (progress *interactiveAutomationProgress) leaves(left interactiveAutomationLeftPages, asked int) error {
	if len(left) > 0 && len(left) == asked {
		return left.refusal()
	}
	for id, why := range left {
		if progress.left == nil {
			progress.left = interactiveAutomationLeftPages{}
		}
		progress.left[id] = why
	}
	return nil
}

// interactiveAutomationRowAccess is a person's role in those of the rows
// that open apart from their database (database_rows_apart.go), the others
// going by it; nil where none does. Only the rows named are asked, an automation running for each
// change of a database that may hold thousands shared on their own.
func interactiveAutomationRowAccess(app core.App, principalID string, rowIDs []string) (*databaseRowAccess, error) {
	apart, err := databaseRowsApart(app, rowIDs)
	if err != nil {
		return nil, err
	}
	return newDatabaseRowAccess(app, principalID, apart)
}

// interactiveAutomationRowClosed is whether the row that set off an
// automation is closed to whoever it runs as: it doesn't run on that row, as
// it would tell them of it, and goes on running on the others.
func interactiveAutomationRowClosed(app core.App, principalID, rowID string) (bool, error) {
	if rowID == "" {
		return false, nil
	}
	access, err := interactiveAutomationRowAccess(app, principalID, []string{rowID})
	return access.hides(rowID), err
}
