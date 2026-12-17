package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app's events run as its account, with no person (docs/apps.md,
// docs/platform-apps.md), and that account hears only of what is not
// someone else's own: a change to a page in a person's private pages in the
// app's workspace — the tables kept for each person, the private page they
// sit under, a private page of theirs that has nothing of the app's — is
// theirs alone, as the page is, and calls no app, a page plugin's or a
// platform app's. What a person sees of their own pages, in the app's screen
// or anywhere else, they see as themselves, as before.
//
// The page judged is the one whose readers may see the change
// (eventWebhookEventInput.PageID), the one a webhook's subscription is held
// to as well: for a database's row its own page or the page holding its
// database, for a comment the page it is on. A change no page holds, or
// whose page is gone, is in no one's private pages.

// appEventPagePrivate says the change is to a page in the private pages of
// someone other than the app's account; err is that page not read, which
// queues nothing (recordAppDataEvent).
func appEventPagePrivate(app core.App, accountID string, input eventWebhookEventInput) (bool, error) {
	if input.PageID == "" {
		return false, nil
	}
	owner := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[`+privatePageOwnerField+`]] FROM {{leafen_pages}}
		WHERE [[id]] = {:page} AND [[teamspace_id]] = ''`).Bind(dbx.Params{"page": input.PageID}), &owner); err != nil {
		return false, err
	}
	return owner != "" && owner != accountID, nil
}
