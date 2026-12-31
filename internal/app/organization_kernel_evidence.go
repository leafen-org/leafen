package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the organization module's legal holds and evidence files use of the
// core: their wire, the 30 days after a deletion for good, and the people an
// audit line lists.

type (
	LegalHoldScopeChangeInput = legalHoldScopeChangeInput
	LegalHoldTarget           = legalHoldTarget
	LegalHoldDetail           = legalHoldDetail
)

const (
	LegalHoldReadPath                     = legalHoldReadPath
	LegalHoldScopeChangePath              = legalHoldScopeChangePath
	LegalHoldMaxNamedTargets              = legalHoldMaxNamedTargets
	OrganizationDiscoveryExportBundlePath = organizationDiscoveryExportBundlePath
	// OrganizationAuditPeopleKey is a line's list of the people it is about,
	// by account alone: whoever reads the line is given their names as they
	// are then (nameOrganizationAuditPeopleLists).
	OrganizationAuditPeopleKey = "people"
)

const organizationAuditPeopleNamesKey = "peopleNames"

// PageDeletedForGood is a deletion for good that waits out its 30 days: when
// it was asked, by whom ("" for the trash's own end) and when the page goes.
type PageDeletedForGood struct {
	At     int64
	EndsAt int64
	By     string
}

// PagesDeletedForGood says which of the workspace's pages are deleted for
// good and kept for their 30 days only (page_deletion_hold.go): the page
// itself, or one it is under.
func PagesDeletedForGood(app core.App, workspaceID string, pageIDs []string) (map[string]PageDeletedForGood, error) {
	deleted := map[string]PageDeletedForGood{}
	if len(pageIDs) == 0 {
		return deleted, nil
	}
	holds := []storedPageDeletionHold{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]], [[workspace_id]], [[actor_id]], [[request_id]], [[held_at]], [[purge_at]]
		FROM {{leafen_page_deletion_holds}} WHERE [[workspace_id]] = {:workspaceId}
	`).Bind(dbx.Params{"workspaceId": workspaceID}).All(&holds); err != nil || len(holds) == 0 {
		return deleted, err
	}
	byFence := make(map[string]PageDeletedForGood, len(holds))
	for _, hold := range holds {
		by := hold.ActorID
		if by == leafenSystemAuthorID {
			by = ""
		}
		byFence[pageDeletionFence(hold.PageID)] = PageDeletedForGood{At: hold.HeldAt, EndsAt: hold.PurgeAt, By: by}
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	fences := []struct {
		ID    string `db:"id"`
		Fence string `db:"fence"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[asked]].[[value]] AS [[id]], COALESCE((` + legalHoldPagePathSQL("SELECT [[asked]].[[value]]") + `
			SELECT [[fenced]].[[deletion_job_id]] FROM [[held_path]]
			CROSS JOIN {{leafen_pages}} AS [[fenced]] ON [[fenced]].[[id]] = [[held_path]].[[id]]
			WHERE substr([[fenced]].[[deletion_job_id]], 1, length({:prefix})) = {:prefix} LIMIT 1), '') AS [[fence]]
		FROM json_each({:ids}) AS [[asked]]
	`).Bind(dbx.Params{"ids": string(encoded), "prefix": pageDeletionHoldFencePrefix}).All(&fences); err != nil {
		return nil, err
	}
	for _, row := range fences {
		if hold, found := byFence[row.Fence]; found {
			deleted[row.ID] = hold
		}
	}
	return deleted, nil
}

// nameOrganizationAuditPeopleLists gives each line that lists people their
// names now, in the list's order, "" for a deleted account's.
func nameOrganizationAuditPeopleLists(app core.App, lines []map[string]any) error {
	ids := []string{}
	for _, metadata := range lines {
		ids = append(ids, organizationAuditPeopleOf(metadata)...)
	}
	if len(ids) == 0 {
		return nil
	}
	people, err := AccountsNamed(app, ids)
	if err != nil {
		return err
	}
	for _, metadata := range lines {
		if listed := organizationAuditPeopleOf(metadata); len(listed) > 0 {
			said := make([]string, 0, len(listed))
			for _, id := range listed {
				said = append(said, people[id].Name)
			}
			metadata[organizationAuditPeopleNamesKey] = said
		}
	}
	return nil
}

// AccountNamed is an account's name, its email without one, and its email.
type AccountNamed struct {
	ID    string `db:"id"`
	Name  string `db:"name"`
	Email string `db:"email"`
}

// AccountsNamed are the accounts of the IDs that are still there.
func AccountsNamed(app core.App, ids []string) (map[string]AccountNamed, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	people := []AccountNamed{}
	if err := app.DB().NewQuery(`
		SELECT [[person]].[[id]], ` + accountNameOrEmailSQL("person") + ` AS [[name]], ` + accountEmailSQL("person") + ` AS [[email]]
		FROM {{users}} [[person]]
		WHERE [[person]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND ` + accountKeptSQL("person") + `
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&people); err != nil {
		return nil, err
	}
	named := make(map[string]AccountNamed, len(people))
	for _, person := range people {
		named[person.ID] = person
	}
	return named, nil
}

func organizationAuditPeopleOf(metadata map[string]any) []string {
	listed, _ := metadata[OrganizationAuditPeopleKey].([]any)
	ids := make([]string, 0, len(listed))
	for _, one := range listed {
		if id, ok := one.(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}
