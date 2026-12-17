package app

import (
	"bytes"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// formSavedAsItIs says whether a save leaves the form as it is, its link
// made if it had none: its page is then not written, and keeps when it was
// last edited and by whom. The builder asks for a form's link so, opening its
// share window or its preview (useFormBuilderDraft.ts readLink). Written
// again each time, a form looked at read as edited then. A change sent again
// under the ID its page took it by answers as that change.
func formSavedAsItIs(app core.App, principalID string, input formConfigureRequest, prepared preparedFormConfiguration) (bool, error) {
	link := prepared.Link
	view := prepared.Source
	audience, _ := view.ViewConfig["leafenFormAudience"].(string)
	access, _ := view.ViewConfig["leafenFormSubmitterAccess"].(string)
	if audience != prepared.Audience || formSubmitterAccessOrNone(access) != formSubmitterAccessOrNone(link.SubmitterAccess) {
		return false, nil
	}
	current, err := loadFormSource(app, link.Owner, link.PageID, link.DataSourceID, link.ViewID, audience, nil)
	if err != nil {
		// One kept that doesn't read is written over.
		return false, refusedUnlessStorage(nil, err)
	}
	same, err := sameForm(current.Form, view.Form)
	if err != nil || !same {
		return false, err
	}
	if _, taken, err := storedGraphMutationRequestHash(app, link.Owner, link.PageID, input.MutationID); err != nil || taken {
		return false, err
	}
	stored, found, err := loadStoredFormLinkByView(app, link.Owner, link.PageID, link.ViewID)
	if err != nil {
		return false, err
	}
	if found {
		return stored.Audience == prepared.Audience && stored.TokenDigest == link.TokenDigest &&
			formSubmitterAccessOrNone(stored.SubmitterAccess) == formSubmitterAccessOrNone(link.SubmitterAccess), nil
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		if _, err := authorizePageBody(txApp, principalID, link.PageID, permissionWorkspaceWrite); err != nil {
			return err
		}
		return setFormAudience(txApp, link, link.TokenDigest, prepared.Audience, principalID)
	})
	return err == nil, err
}

func sameForm(left, right formViewConfiguration) (bool, error) {
	leftJSON, err := json.Marshal(left)
	if err != nil {
		return false, err
	}
	rightJSON, err := json.Marshal(right)
	return bytes.Equal(leftJSON, rightJSON), err
}
