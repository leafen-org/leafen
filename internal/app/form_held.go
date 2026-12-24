package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form whose database's page an operation holds for a while (page_busy.go)
// — its database on its way to another page, or stuck on its way back — is
// open still: it takes no answer till that is over, and says so to whoever
// opens or answers it, 423 LEAFEN_PAGE_BUSY, rather than that there is no such
// form or that it is closed. Its page keeps what was written in it and opens
// again by itself (web components/PublicFormView.tsx). A visitor is told no
// more than that: what holds the page is its workspace's to know.

// formHeldError is a form refused while an operation holds its database's
// page. It is a form not found to everything that doesn't ask.
type formHeldError struct{ busy string }

func (held *formHeldError) Error() string { return errFormNotFound.Error() + ": held" }
func (held *formHeldError) Unwrap() error { return errFormNotFound }

const (
	formHeldMessage     = "This form can't take responses for a moment, while the database it adds them to is being changed. Try again shortly."
	formHeldLongMessage = "This form can't take responses for now, as a change of the database it adds them to isn't finished. Nothing is lost: try again later."
)

// refuseHeldForm refuses a form whose database's page an operation holds.
func refuseHeldForm(app core.App, link storedFormLink) error {
	busy, err := pageHeldForNow(app, link.PageID)
	if err != nil || busy == "" {
		return err
	}
	return &formHeldError{busy: busy}
}

// writeFormHeld answers a form refused as held.
func writeFormHeld(event *core.RequestEvent, held *formHeldError) error {
	message := formHeldMessage
	if pageHoldLeavesReading(held.busy) {
		message = formHeldLongMessage
	}
	return apiError(event, http.StatusLocked, errorCodePageBusy, message)
}
