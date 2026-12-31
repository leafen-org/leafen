package app

import (
	"context"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A Notion person without an e-mail can't be matched to a member by it or
// invited, and there are two causes with nothing in common to do: the
// connection isn't set to read e-mail addresses, which the person can change
// in Notion, or Notion has none to give for them — an example person one of
// its templates came with, someone who left the workspace — which no setting
// changes. Telling the second as the first sends the person to a setting that
// is on already. Notion's answers tell the two apart: it describes a member or
// guest without an e-mail to a connection not set to read them; about someone
// else it answers that there is no such user, as it does about everyone to a
// connection that may read no one, which its list of users refuses.

const (
	// notionMigrationNoEmailConnection is a connection not set to read
	// e-mail addresses.
	notionMigrationNoEmailConnection = "connection"
	// notionMigrationNoEmailNotion is a person Notion has no e-mail to give
	// for.
	notionMigrationNoEmailNotion = "notion"
)

// notionMigrationPersonNotDescribed is why a person Notion wouldn't describe
// (refused) has no e-mail. A scan asks for the list of users at most until
// one person tells it.
func notionMigrationPersonNotDescribed(
	ctx context.Context, client notionProviderClient, store notionMigrationScanStore, change *notionMigrationScanChange, refused error,
) (string, error) {
	if notionProviderForbidden(refused) {
		return notionMigrationNoEmailConnection, nil
	}
	told := []string{}
	if err := store.app.DB().NewQuery(`
		SELECT CASE WHEN COALESCE(json_extract([[value]], '$.name'), '') != '' THEN {:notion} ELSE json_extract([[value]], '$.noEmail') END
		FROM {{leafen_notion_migration_scan_items}}
		WHERE [[migration_id]]={:migrationId} AND [[kind]]='person' AND COALESCE(json_extract([[value]], '$.type'), '') != {:integration}
			AND (COALESCE(json_extract([[value]], '$.name'), '') != '' OR COALESCE(json_extract([[value]], '$.noEmail'), '') != '')
		LIMIT 1
	`).Bind(dbx.Params{"migrationId": store.migrationID, "notion": notionMigrationNoEmailNotion, "integration": notionMigrationPersonIntegration}).
		Column(&told); err != nil {
		return "", err
	}
	if len(told) == 1 {
		return told[0], nil
	}
	change.extra++
	err := client.request(ctx, http.MethodGet, "/v1/users?page_size=1", nil, &struct{}{})
	switch {
	case err == nil:
		return notionMigrationNoEmailNotion, nil
	case notionProviderForbidden(err):
		return notionMigrationNoEmailConnection, nil
	case notionProviderRefused(err):
		return "", nil
	}
	return "", err
}

// notionProviderForbidden reports whether Notion refused something the
// connection isn't set to do.
func notionProviderForbidden(err error) bool {
	var status *notionProviderStatusError
	return errors.As(err, &status) && status.status == http.StatusForbidden
}

// sayNoEmail says why each of the scan's people without an e-mail has none:
// once the scan read one e-mail the connection reads them, and someone Notion
// described by name without one wasn't given it.
func (store notionMigrationScanStore) sayNoEmail(people []notionMigrationPerson) error {
	var emails bool
	if err := store.app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_notion_migration_scan_items}}
		WHERE [[migration_id]]={:migrationId} AND [[kind]]='person' AND COALESCE(json_extract([[value]], '$.email'), '') != '')`).
		Bind(dbx.Params{"migrationId": store.migrationID}).Row(&emails); err != nil {
		return err
	}
	for index := range people {
		person := &people[index]
		switch {
		case person.Email != "" || person.Type == notionMigrationPersonIntegration:
			person.NoEmail = ""
		case emails:
			person.NoEmail = notionMigrationNoEmailNotion
		case person.NoEmail == "" && person.Name != "":
			person.NoEmail = notionMigrationNoEmailConnection
		}
	}
	return nil
}

// notionMigrationConfirmNoEmail is what the plan's one question recommends for
// a person without an e-mail, by why they have none, naming Leafen's screen in
// language.
func notionMigrationConfirmNoEmail(why, language string) string {
	const setting = "“Read user information including email addresses” (its Capabilities in Notion)"
	const choose = "choose it yourself after one yes, under “User capabilities” " +
		"on the connection’s own page in Notion (" + notionConnectionsPage + ", the connection Leafen reads with; in their browser that choice is the one step " +
		"you show them, marked), and run the scan again, and they can be. "
	keep := "ecommend keep: their values and what they made show their Notion name, " +
		"and the owner can match them to a member later in " + notionMigrationImportedPeopleScreen(language) + ". Or clear them from person values."
	switch why {
	case notionMigrationNoEmailConnection:
		return "Notion gave no e-mail, as this connection isn’t set to " + setting + ", so they can’t be matched to a member by it or invited: " + choose + "Else r" + keep
	case notionMigrationNoEmailNotion:
		return "Notion has no e-mail to give for them, so they can’t be matched to a member by it or invited: an example person a template came with, " +
			"or someone who isn’t in the Notion workspace now. No setting of the connection brings one, so ask for none. R" + keep
	}
	return "Notion gave no e-mail, so they can’t be matched to a member by it or invited. Where the connection isn’t set to " + setting + ", " + choose +
		"Where it is, Notion has none to give for them: an example person a template came with, or someone who isn’t in the Notion workspace now. R" + keep
}
