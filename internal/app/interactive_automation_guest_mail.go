package app

import (
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A guest presses the buttons of a page shared with them, whose emails go to
// whom the button's maker named: one press after another filled that mailbox
// as fast as the server took them, and an email sent isn't taken back. So a
// button sends ten a minute for all its guests together, one more guest being
// one more hand at the same button; a database's button is one on every row.
// An email over that isn't sent, then or later, and its press says so with
// what else it did (interactiveAutomationUnsent). A member's press sends as
// ever, and so does an automation. The count is the server's own while it
// runs, as its other windows are; no development or test profile lifts it,
// which counts emails and not requests.

const (
	interactiveAutomationGuestMailMax   = 10
	interactiveAutomationGuestMailOften = "email_guest_often"
)

// interactiveAutomationGuestMails is a guest's press's emails as they count
// against its button; nil for a press none are counted of.
type interactiveAutomationGuestMails struct {
	windows *requestWindowLimiter
	button  string
	taken   int
}

func (run *interactiveAutomationButtonRun) countGuestMails(app core.App, auth pageAuthorization) error {
	// A run taken again after its write waited counts once.
	run.guestMails.giveBack()
	run.guestMails = nil
	windows := requestWindowsFor(app)
	if windows == nil || !slices.ContainsFunc(run.actions, func(action interactiveAutomationAction) bool {
		return action.Type == interactiveAutomationActionSendEmail
	}) {
		return nil
	}
	guest, err := workspaceGuest(app, run.user.Id, auth.Workspace.WorkspaceID)
	if err != nil || !guest {
		return err
	}
	button := run.locator.PageID + "\x00" + run.locator.BlockID
	if run.locator.Kind == interactiveAutomationSourceDatabaseButton {
		button = run.locator.DatabaseID + "\x00" + run.locator.PropertyID
	}
	run.guestMails = &interactiveAutomationGuestMails{windows: windows.guestMails, button: button}
	return nil
}

// holds counts one email more, or says it isn't to be sent.
func (mails *interactiveAutomationGuestMails) holds() bool {
	if mails == nil {
		return false
	}
	allowed, _ := mails.windows.admit(mails.button, time.Now())
	if allowed {
		mails.taken++
	}
	return !allowed
}

// giveBack uncounts the emails of a press that wrote nothing.
func (mails *interactiveAutomationGuestMails) giveBack() {
	if mails != nil && mails.taken > 0 {
		mails.windows.refundN(mails.button, mails.taken)
		mails.taken = 0
	}
}
