package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What keeps a database's page layout as it stands, asked by every road that
// writes it (database_page_layout.go): the app's "레이아웃 사용자 지정" and
// the comments a page's "페이지 사용자 지정" shows, and an agent's
// leafen_database_page_layout and notion-update-data-source page_layout.
//
// The trash keeps it on every road: a database in the trash — itself, or
// with the page holding it or a page above that — changes once restored:
// its pages show no "레이아웃 사용자 지정" and their property names open no
// menu, the database's "⋯" holds only 업데이트와 애널리틱스 and 내보내기, and
// its view settings' 추가 설정 is faint. The refusal is the trash's
// of the page write table (page_write_refusal.go).
//
// The database's own lock (databaseLockedFor) keeps it for a change made in
// the app, all but which comments its pages show: a locked database's page
// shows no "레이아웃 사용자 지정" over its title, its "⋯" › 테마와 레이아웃
// has it faint and its property names open no menu, while its page's
// "페이지 사용자 지정" still turns the comments of every page. A tab's view
// kept in the layout isn't held, and saves as before. An agent's change
// isn't held by a lock, as the API changes a locked database
// (page_write_refusal.go).

func writeDatabasePageLayout(event *core.RequestEvent, reset bool) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID, dataSourceID := databasePageLayoutTarget(event)
	input := databasePageLayoutInput{}
	if err := event.BindBody(&input); err != nil {
		return databasePageLayoutError(event, bodyRefusal(errDatabasePageLayoutInvalid, "page layout change", err), "input")
	}
	if input.ExpectedRevision == nil || *input.ExpectedRevision < 0 {
		return databasePageLayoutError(event, refuse(errDatabasePageLayoutInvalid, "expectedRevision is the layout's revision as GET reads it, 0 or more"), "input")
	}
	if !reset && len(input.Layout) == 0 {
		return databasePageLayoutError(event, refuse(errDatabasePageLayoutInvalid, "layout is empty: send the whole layout, or DELETE to go back to the default"), "input")
	}
	var response databasePageLayoutResponse
	err := event.App.RunInTransaction(func(txApp core.App) error {
		workspaceID, err := authorizeDatabasePageLayout(txApp, user.Id, pageID, dataSourceID, pageAccessRoleEdit)
		if err != nil {
			return err
		}
		if err := refuseDatabasePageLayoutInTrash(txApp, dataSourceID); err != nil {
			return err
		}
		current, err := loadDatabasePageLayout(txApp, dataSourceID)
		if err != nil {
			return err
		}
		if current.Revision != *input.ExpectedRevision {
			return errDatabasePageLayoutConflict
		}
		now := time.Now().UTC().UnixMilli()
		if reset {
			if err := refuseDatabasePageLayoutLocked(txApp, user.Id, pageID, dataSourceID, current, nil); err != nil {
				return err
			}
			if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_database_page_layouts}} WHERE [[data_source_id]] = {:dataSourceId}`).
				Bind(dbx.Params{"dataSourceId": dataSourceID}).Execute(); err != nil {
				return err
			}
			response = databasePageLayoutResponse{DataSourceID: dataSourceID}
			return nil
		}
		layout, err := parseDatabasePageLayout(txApp, input.Layout, pageID, dataSourceID, workspaceID)
		if err != nil {
			return err
		}
		if err := refuseDatabasePageLayoutLocked(txApp, user.Id, pageID, dataSourceID, current, &layout); err != nil {
			return err
		}
		encoded, err := json.Marshal(layout)
		if err != nil {
			return err
		}
		revision := current.Revision + 1
		if err := storeDatabasePageLayout(txApp, dataSourceID, workspaceID, encoded, revision, user.Id, now); err != nil {
			return err
		}
		response = databasePageLayoutResponse{
			DataSourceID: dataSourceID, Revision: revision, Layout: &layout, UpdatedBy: user.Id, UpdatedAt: now,
		}
		return nil
	})
	if err != nil {
		// The trash and the lock answer as any page write they refuse does.
		if pageWriteTrashRefusal(err) || isLockRefusal(err) {
			if answered, answerErr := answerPageWrite(event, user.Id, pageID, err, false, "write"); answered {
				return answerErr
			}
		}
		return databasePageLayoutError(event, err, "write")
	}
	return event.JSON(http.StatusOK, response)
}

// dataSourceInTrash reports whether the data source is in the trash —
// itself, with its database, or on a page in the trash — by the rule the
// tools read one so (mcpDataSourceInTrash).
func dataSourceInTrash(app core.App, dataSourceID string) (bool, error) {
	location, err := loadMCPDataSourceLocationToRead(app, dataSourceID)
	if err != nil {
		return false, err
	}
	return mcpDataSourceInTrash(app, location)
}

// refuseDatabasePageLayoutInTrash refuses a change of the layout of a data
// source in the trash, as the trash refuses a page write.
func refuseDatabasePageLayoutInTrash(app core.App, dataSourceID string) error {
	trashed, err := dataSourceInTrash(app, dataSourceID)
	if err != nil {
		return err
	}
	if trashed {
		return pageInTrashError()
	}
	return nil
}

// refuseDatabasePageLayoutLocked refuses a change made in the app that the
// database's own lock keeps from this person: any but one of which comments
// its pages show (or a tab's view); next is nil for going back to the
// original layout.
func refuseDatabasePageLayoutLocked(
	app core.App, principalID, pageID, dataSourceID string, current databasePageLayoutResponse, next *databasePageLayout,
) error {
	container, err := findRecordRemembered(app, pagesCollection, pageID)
	if err != nil {
		return err
	}
	locked, err := databaseLockedFor(app, principalID, container.GetString("owner"), container, dataSourceID)
	if err != nil || !locked {
		return err
	}
	if next != nil {
		alone, err := databasePageLayoutCommentsAlone(current, *next)
		if err != nil || alone {
			return err
		}
	}
	return databaseLockedRefusal(app, principalID, pageID)
}

// databasePageLayoutCommentsAlone reports whether next leaves the layout the
// pages show now (the original page's until one is applied) as it is but for
// which comments they show and the views its tabs keep.
func databasePageLayoutCommentsAlone(current databasePageLayoutResponse, next databasePageLayout) (bool, error) {
	shown := defaultDatabasePageLayout()
	if current.Layout != nil {
		shown = *current.Layout
	}
	next.Options.InlineComments, next.Options.PageComments = shown.Options.InlineComments, shown.Options.PageComments
	views := map[string]*databasePageLayoutTabView{}
	for _, tab := range shown.Tabs {
		views[tab.ID] = tab.View
	}
	next.Tabs = slices.Clone(next.Tabs)
	for index, tab := range next.Tabs {
		if view, found := views[tab.ID]; found {
			next.Tabs[index].View = view
		}
	}
	before, err := json.Marshal(shown)
	if err != nil {
		return false, err
	}
	after, err := json.Marshal(next)
	return err == nil && bytes.Equal(before, after), err
}

// databasePageLayoutAgentHeld is an agent's change of a database's page
// layout refused for the trash, in the words the page write table gives a
// tool (page_write_refusal_answers.go): the database is in the trash itself
// — a full-page one, or one whose block left its page — or under a page in
// it; nil for one out of the trash.
func databasePageLayoutAgentHeld(app core.App, authority mcpAuthority, location mcpDataSourceLocation) error {
	trashed, err := mcpDataSourceInTrash(app, location)
	if err != nil {
		return failedBecause(errMCPToolFailed, err)
	}
	if !trashed {
		return nil
	}
	refusal, err := pageWriteRefusalOf(app, authority.PrincipalID, location.PageID, pageInTrashError(), false)
	if err != nil {
		return failedBecause(errMCPToolFailed, err)
	}
	if refusal.reason == pageWriteInTrash {
		page, err := findRecordRemembered(app, pagesCollection, location.PageID)
		if err != nil {
			return failedBecause(errMCPToolFailed, err)
		}
		pageTrashed, err := pageInTrashPath(app, location.PageID)
		if err != nil {
			return failedBecause(errMCPToolFailed, err)
		}
		refusal.itself = !pageTrashed || isFullPageDatabase(page) && page.GetBool("in_trash")
	}
	return refusal.mcpError(app, authority, mcpPageWriteTarget{
		what: "that database", then: "change its page layout", unreached: errMCPCantChange,
	})
}
