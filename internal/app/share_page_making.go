package app

import (
	"cmp"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A share that lets someone read a database or comment on it may let them
// make pages in it too (createPages): a full-page database's page's share,
// which its page and it have as one, or a database's own. Whoever has it adds
// items, which are theirs to edit, and reads the others as before; the
// database's structure and the page around it stay as their role leaves them.
//
// It is of the database it was given on alone: it reaches neither what is
// under the page nor what a page above shares. A share that edits the
// database makes pages without it, so a role raised past commenting ends it
// (sharePageMakingSetSQL), and it stays as the role goes between reading and
// commenting.
//
// The items made are given their maker by a share of each item's own, as an
// item shared with someone to edit is (database_row_own_share_edits.go) —
// unless the database has a page rule by who made a page, which then says
// what its makers have (shareMadePagesWithMaker).

// sharePageMakingRolesSQL are the roles that may go with it.
const sharePageMakingRolesSQL = `('` + publicMutationRoleView + `','` + publicMutationRoleComment + `')`

// sharePageMakingRole is whether a share of the role may let its people make
// pages, which wider ones do as they are.
func sharePageMakingRole(role string) bool {
	return role == publicMutationRoleView || role == publicMutationRoleComment
}

// sharePageMakingSetSQL sets it on a share as its role is changed to
// {:role}: to what was asked ({:makesPages}, null where the change doesn't
// say), else as the share had it where both roles may.
const sharePageMakingSetSQL = `[[makes_pages]]=CASE WHEN {:role} NOT IN ` + sharePageMakingRolesSQL + ` THEN 0
	WHEN {:makesPages} IS NOT NULL THEN {:makesPages}
	WHEN [[role]] IN ` + sharePageMakingRolesSQL + ` THEN [[makes_pages]] ELSE 0 END`

// sharePageMakingKeptSQL is that of a change that only sets the role, to an
// SQL expression: as the share had it where both roles may.
func sharePageMakingKeptSQL(role string) string {
	return `[[makes_pages]]=CASE WHEN ` + role + ` IN ` + sharePageMakingRolesSQL + ` AND [[role]] IN ` + sharePageMakingRolesSQL + ` THEN [[makes_pages]] ELSE 0 END`
}

// sharePageMakingAsked is {:makesPages} of a change of a share.
func sharePageMakingAsked(asked *bool) any {
	if asked == nil {
		return nil
	}
	if *asked {
		return 1
	}
	return 0
}

// sharePageMakingRefusal is why a change of a share can't have it say
// whether its people make pages as sent, or nil.
func sharePageMakingRefusal(input publicMutationInput) error {
	if input.CreatePages == nil || !*input.CreatePages || sharePageMakingRole(input.Role) {
		return nil
	}
	return publicMutationFieldRefused(publicMutationFieldCreatePages,
		"createPages goes with role view or comment: a wider role makes pages in the database as it is")
}

// refusePageMakingOffDatabase refuses letting the people of a page's share
// make pages where the page is no full-page database with items of its own.
func refusePageMakingOffDatabase(app core.App, page *core.Record, input publicMutationInput) error {
	if input.CreatePages == nil || !*input.CreatePages {
		return nil
	}
	gives, err := pageGivesContentEdit(app, page)
	if err == nil && !gives {
		err = publicMutationFieldRefused(publicMutationFieldCreatePages,
			"createPages is only for a share of a database with items of its own: a full-page one's page, or a database in a page named by database")
	}
	return err
}

// settlePersonPageMaking takes page making from every other share held with
// the person the share just changed names, where that one gives none now, as
// their wider roles are lowered with it (settlePersonShares).
func settlePersonPageMaking(app core.App, holder shareHolder, theirs string, params dbx.Params) error {
	_, err := app.DB().NewQuery(`UPDATE {{` + holder.table + `}} SET [[makes_pages]]=0, [[updated_at]]=MAX([[created_at]],{:now})
		WHERE [[makes_pages]]=1 AND [[id]] IN (` + theirs + `)
			AND NOT EXISTS (SELECT 1 FROM {{` + holder.table + `}} [[changed]] WHERE [[changed]].[[` + holder.column + `]]={:held}
				AND [[changed]].[[principal_type]]={:type} AND [[changed]].[[principal_id]]={:principal} AND [[changed]].[[makes_pages]]=1)`).
		Bind(params).Execute()
	return err
}

type sharePageMakingMemoKey struct{ principalID, pageID, containerID string }

// sharesMakePages is whether a share of the database lets the person make
// pages in it: its page's where it is a full-page database, else its own.
func sharesMakePages(app core.App, workspaceID, pageID, containerID, principalID string, inline bool) (bool, error) {
	return remembered(app, sharePageMakingMemoKey{principalID, pageID, containerID}, func() (bool, error) {
		principals, err := loadPageSharePrincipals(app, workspaceID, principalID)
		if err != nil {
			return false, err
		}
		params := dbx.Params{"workspaceId": workspaceID, "pageId": pageID, "containerId": containerID}
		shares := `{{leafen_page_permissions}} [[share]] WHERE [[share]].[[page_id]]={:pageId}`
		if inline {
			shares = `{{leafen_database_shares}} [[share]] WHERE [[share]].[[container_id]]={:containerId} AND [[share]].[[page_id]]={:pageId}
				AND ` + databaseSharedHereSQL("[[share]]")
		}
		makes := false
		err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM ` + shares + `
			AND [[share]].[[makes_pages]]=1 AND [[share]].[[role]] IN ` + sharePageMakingRolesSQL + `
			AND ` + principals.condition("[[share]]", "workspaceId", params) + `)`).Bind(params).Row(&makes)
		return makes, err
	})
}

// authorizePageMaking admits someone who reads a database standing on a page
// and whom a share of it lets make pages in it, to add items and nothing
// else (pageAuthorization.MakesPages), as the page's state lets its editors
// change it: held by a copy or a move, it refuses them as it does those.
func authorizePageMaking(app core.App, principalID, pageID, containerID string) (pageAuthorization, error) {
	if principalID == "" || pageID == "" || containerID == "" {
		return pageAuthorization{}, permissionDenied()
	}
	app = withAccessMemo(app)
	page, fences, err := loadAccessPage(app, pageID, pageAccessRoleEdit)
	if err != nil {
		return pageAuthorization{}, err
	}
	if isDatabaseRowPageRecord(page) {
		return pageAuthorization{}, permissionDenied()
	}
	inline, err := pageHoldsDatabase(app, pageID, containerID)
	if err != nil {
		return pageAuthorization{}, err
	}
	if !inline {
		if err := refuseDatabaseOffPage(app, pageID, containerID); err != nil {
			return pageAuthorization{}, err
		}
	}
	if makes, err := sharesMakePages(app, page.GetString("workspace"), pageID, containerID, principalID, inline); err != nil || !makes {
		return pageAuthorization{}, cmp.Or(err, permissionDenied())
	}
	// Read as whoever reads the database is let in, the workspace's and its
	// guests' own terms among them.
	authorization, err := pageAuthorization{}, error(nil)
	if inline {
		authorization, err = pageAccessToRead(authorizeInlineDatabase(app, principalID, pageID, containerID, pageAccessRoleView))
	} else {
		authorization, err = pageAccessToRead(authorizePageAccessRole(app, principalID, pageID, pageAccessRoleView))
	}
	if err != nil {
		return pageAuthorization{}, err
	}
	_, held, err := pageStateAdmitsHeld(app, page, pageAccessRoleEdit, fences)
	if err != nil {
		return pageAuthorization{}, err
	}
	if held = cmp.Or(authorization.HeldBy, held); held == "" {
		if held, err = pageMovesHoldOn(app, principalID, pageID, "", fences); err != nil {
			return pageAuthorization{}, err
		}
	}
	if held, err = databaseHoldOfContainer(app, held, pageID, containerID); err != nil {
		return pageAuthorization{}, err
	}
	authorization = authorization.apartFromHold()
	authorization.MakesPages = true
	return decisionUnderHold(app, held, pageAccessRoleEdit, authorization, nil)
}

// authorizeSourcePageMaking is authorizePageMaking for the database a data
// source is one of the own sources of, where that stands on the page.
func authorizeSourcePageMaking(app core.App, principalID, pageID, sourceID string) (pageAuthorization, error) {
	if sourceID == "" {
		return pageAuthorization{}, permissionDenied()
	}
	database, err := dataSourceOwnDatabase(app, sourceID)
	if err != nil || database.ContainerID == "" || database.PageID != pageID {
		return pageAuthorization{}, cmp.Or(err, permissionDenied())
	}
	return authorizePageMaking(app, principalID, pageID, database.ContainerID)
}

// authorizeSourceItemMaking admits someone a page refused who may add items
// to a data source on it: whoever edits its database alone
// (authorizeSourceEditedAlone), or makes pages in it by a share of it.
func authorizeSourceItemMaking(
	app core.App, principalID, pageID, sourceID string, authorization pageAuthorization, err error,
) (pageAuthorization, error) {
	authorization, err = authorizeSourceEditedAlone(app, principalID, pageID, sourceID, authorization, err)
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) {
		return authorization, err
	}
	making, makingErr := authorizeSourcePageMaking(app, principalID, pageID, sourceID)
	if isPermissionDenied(makingErr) && pageAccessHeld(makingErr) == "" && !isGuestMFARequired(makingErr) {
		return pageAuthorization{}, err
	}
	return making, makingErr
}

// authorizeRowCopy authorizes a copy of an item someone edits, made in its
// database: whoever changes the database's items, or makes pages in it by a
// share of it.
func authorizeRowCopy(app core.App, principalID string, authority databaseRowPageAuthority) (pageAuthorization, error) {
	authorization, err := authorizeRowDatabase(app, principalID, authority, permissionWorkspaceWrite)
	return authorizeSourceItemMaking(app, principalID, authority.ContainerPageID, authority.DataSourceID, authorization, err)
}

// authorizeGraphPageMaking authorizes a change of a page's content that only
// adds items to databases of it whose shares let the writer make pages there:
// new ones, an item that is there already being changed by its own page's
// authority alone. The same change sent again is let through to be answered
// as it was (storedGraphMutationReplay). Anything else is refused as said.
func authorizeGraphPageMaking(
	app core.App, principalID, pageID string, input graphMutationInput, refusal error,
) (pageAuthorization, error) {
	if !graphMutationOfOperationsAlone(input) {
		return pageAuthorization{}, refusal
	}
	making := pageAuthorization{}
	decided := map[string]bool{}
	for _, operation := range input.Operations {
		row := operation.Row
		if operation.Kind != graphOperationKindUpsertRow || row == nil || row.ID == "" || row.DataSourceID == "" {
			return pageAuthorization{}, refusal
		}
		if !decided[row.DataSourceID] {
			authorization, err := authorizeSourcePageMaking(app, principalID, pageID, row.DataSourceID)
			if err != nil {
				if isPermissionDenied(err) && pageAccessHeld(err) == "" && !isGuestMFARequired(err) {
					err = refusal
				}
				return pageAuthorization{}, err
			}
			making, decided[row.DataSourceID] = authorization, true
		}
		var there bool
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]]={:id})
			OR EXISTS (SELECT 1 FROM {{leafen_database_rows}} WHERE [[id]]={:id})`).Bind(dbx.Params{"id": row.ID}).Row(&there); err != nil {
			return pageAuthorization{}, err
		}
		if !there {
			continue
		}
		var made bool
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_graph_mutations}}
			WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[mutation_id]]={:mutationId})`).Bind(dbx.Params{
			"owner": making.Workspace.OwnerID, "pageId": pageID, "mutationId": input.MutationID,
		}).Row(&made); err != nil {
			return pageAuthorization{}, err
		}
		if !made {
			return pageAuthorization{}, refusal
		}
	}
	return making, nil
}

// shareMadePagesWithMaker gives whoever made items by a share that lets them
// make pages (pageAuthorization.MakesPages) each of those items to edit, by
// a share of its own, unless a page rule of its database goes by who made a
// page: what makers have is then the rule's to say, and to take back.
func shareMadePagesWithMaker(app core.App, authorization pageAuthorization, makerID string, rowIDs []string, at time.Time) error {
	if !authorization.MakesPages || makerID == "" {
		return nil
	}
	for _, rowID := range rowIDs {
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_page_permissions}}
				([[id]],[[workspace_id]],[[page_id]],[[principal_type]],[[principal_id]],[[role]],
				 [[created_by]],[[created_at]],[[updated_at]])
			SELECT {:id},[[page]].[[workspace]],[[page]].[[id]],'user',{:maker},{:role},{:maker},{:at},{:at} FROM {{leafen_pages}} [[page]]
			WHERE [[page]].[[id]]={:rowId} AND [[page]].[[data_source_id]]!='' AND NOT EXISTS (
				SELECT 1 FROM {{leafen_database_page_rules}} [[rule]]
				WHERE [[rule]].[[data_source_id]]=[[page]].[[data_source_id]] AND [[rule]].[[property_id]]={:creator})
			ON CONFLICT ([[page_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
				[[role]]=excluded.[[role]],[[updated_at]]=excluded.[[updated_at]],[[rule_id]]=''
				WHERE ` + shareRankSQL("{{leafen_page_permissions}}") + `<` + shareRankSQL("excluded") + `
		`).Bind(dbx.Params{
			"id": securityRandomID(), "rowId": rowID, "maker": makerID, "role": publicMutationRoleEdit,
			"creator": databasePageRuleCreator, "at": at.UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
