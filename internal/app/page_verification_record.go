package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a page's or a database's own verification is kept: its owners, what is
// scheduled for when it runs out, and the record itself, for whoever verifies
// it (page_verification.go) and for an archive that brings it
// (workspace_archive_verification.go) alike. The people an archive couldn't
// match to an account are kept by name, and read by it.

// setVerificationOwners has a page's or a database's own verification owned
// by owners, in their order.
func setVerificationOwners(app core.App, target verificationTarget, owners []string, now time.Time) error {
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_wiki_page_owners}}
		WHERE [[page_id]] = {:pageId} AND [[data_source_id]] = {:dataSourceId}`).
		Bind(dbx.Params{"pageId": target.PageID, "dataSourceId": target.DataSourceID}).Execute(); err != nil {
		return err
	}
	for position, owner := range owners {
		// A page outside a wiki, or a database's page, is its owners' root.
		if _, err := app.DB().NewQuery(`INSERT INTO {{leafen_wiki_page_owners}}
			([[page_id]], [[data_source_id]], [[root_page_id]], [[user_id]], [[position]], [[created_at]])
			VALUES ({:pageId}, {:dataSourceId}, {:pageId}, {:userId}, {:position}, {:now})`).Bind(dbx.Params{
			"pageId": target.PageID, "dataSourceId": target.DataSourceID, "userId": owner, "position": position, "now": now.UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// scheduleVerification ends what the last verification scheduled — its turn
// in the queue and the reminders it has still to send — and has the new one
// remind as it runs out.
func scheduleVerification(app core.App, target verificationTarget, next storedPageVerification, now time.Time) error {
	millis := now.UnixMilli()
	cancelled := dbx.Params{"pageId": target.PageID, "dataSourceId": target.DataSourceID, "now": millis}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_wiki_verification_queue}}
		SET [[status]] = 'cancelled', [[lease_token]] = '', [[lease_until]] = 0,
			[[completed_at]] = {:now}, [[updated_at]] = {:now}
		WHERE [[page_id]] = {:pageId} AND [[data_source_id]] = {:dataSourceId}
			AND [[status]] NOT IN ('completed', 'cancelled', 'failed')
	`).Bind(cancelled).Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_wiki_verification_email_deliveries}}
		SET [[status]] = 'cancelled', [[lease_token]] = '', [[lease_until]] = 0, [[updated_at]] = {:now}
		WHERE [[page_id]] = {:pageId} AND [[data_source_id]] = {:dataSourceId}
			AND [[status]] NOT IN ('sent', 'skipped', 'failed', 'cancelled')
	`).Bind(cancelled).Execute(); err != nil {
		return err
	}
	// One that ran out before it came here says so on its page, and is announced to no one.
	until, err := time.Parse(time.RFC3339Nano, next.ExpiresAt)
	if next.VerifiedAt == "" || err != nil || !until.After(now) {
		return nil //nolint:nilerr // verified with no end, which has nothing to remind of
	}
	due := until.UnixMilli()
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_wiki_verification_queue}}
			([[page_id]], [[data_source_id]], [[generation]], [[workspace_id]], [[due_at]], [[status]], [[attempts]],
			 [[next_attempt_at]], [[lease_token]], [[lease_until]], [[error_code]], [[expired_at]],
			 [[completed_at]], [[created_at]], [[updated_at]])
		VALUES ({:pageId}, {:dataSourceId}, {:generation}, {:workspaceId}, {:due}, 'ready', 0, {:due}, '', 0, '', 0, 0, {:now}, {:now})
	`).Bind(dbx.Params{
		"pageId": target.PageID, "dataSourceId": target.DataSourceID, "generation": next.Generation, "workspaceId": next.WorkspaceID,
		"due": due, "now": millis,
	}).Execute(); err != nil {
		return err
	}
	notifyWikiVerificationAfterCommit(app)
	return nil
}

// saveVerification writes a page's or a database's own verification over the
// one of the revision named.
func saveVerification(app core.App, target verificationTarget, revision int, next storedPageVerification) error {
	update := `UPDATE {{leafen_pages}}
		SET [[verified_at]] = {:verifiedAt}, [[verified_by]] = {:verifiedBy},
			[[verification_expires_at]] = {:expiresAt}, [[wiki_verification_generation]] = {:generation},
			[[wiki_revision]] = [[wiki_revision]] + 1
		WHERE [[id]] = {:pageId} AND [[wiki_revision]] = {:revision}`
	if target.DataSourceID != "" {
		update = `UPDATE {{leafen_data_sources}}
		SET [[verified_at]] = {:verifiedAt}, [[verified_by]] = {:verifiedBy},
			[[verification_expires_at]] = {:expiresAt}, [[verification_generation]] = {:generation},
			[[verification_revision]] = [[verification_revision]] + 1
		WHERE [[id]] = {:dataSourceId} AND [[verification_revision]] = {:revision}`
	}
	result, err := app.DB().NewQuery(update).Bind(dbx.Params{
		"verifiedAt": next.VerifiedAt, "verifiedBy": next.VerifiedBy, "expiresAt": next.ExpiresAt, "generation": next.Generation,
		"pageId": target.PageID, "dataSourceId": target.DataSourceID, "revision": revision,
	}).Execute()
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return errVerificationRevisionMoved
	}
	return nil
}

// keptPeopleNames are the names of those among ids kept by name, by ID
// (keptActorProfiles).
func keptPeopleNames(app core.App, ids []string) (map[string]string, error) {
	profiles, err := keptActorProfiles(app, ids, map[string]bool{})
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(profiles))
	for _, profile := range profiles {
		names[profile.UserID] = profile.DisplayName
	}
	return names, nil
}

// verificationOwnersValue is a verification's owners as a person value has
// them, one kept by name as the object such a value keeps of them.
func verificationOwnersValue(app core.App, owners []string) ([]any, error) {
	names, err := keptPeopleNames(app, owners)
	if err != nil {
		return nil, err
	}
	people := make([]any, 0, len(owners))
	for _, owner := range owners {
		if !validImportedPeopleSourceID(owner) {
			people = append(people, owner)
			continue
		}
		person := map[string]any{"id": owner, "userId": owner, "displayName": nil, "email": nil}
		if names[owner] != "" {
			person["displayName"] = names[owner]
		}
		people = append(people, person)
	}
	return people, nil
}
