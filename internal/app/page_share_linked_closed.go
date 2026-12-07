package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The share window, once it has shared a page with people, asks which of the
// pages the page links to — a mention in its body, title or cells, a link
// to a page, the database a linked view on it shows — those people still
// can't open, as Notion's window then says
// "일부 링크된 콘텐츠가 표시되지 않습니다" over the list and offers to let
// them read each (seen 2026-12-03 in Chrome at 1440, two tabs at two times:
// a page mentioning the sharer's private page shared with a member who
// couldn't open it; "사용 권한 허용" gave the member "읽기 허용" on it,
// "확인" changed nothing; seen again 2026-12-06 for a linked view whose
// database a guest couldn't open, which Notion listed by the database's
// name, and "사용 권한 허용" let the guest read that database alone). Only
// pages the asker may share — their full access — are listed, since only
// those can be opened to them from here; the page itself and the pages under
// it, which its share reaches, are not. A linked view's database is its own
// page for a full-page database, and for one inside a page the database
// alone, which its own share opens.

const (
	maxShareLinkedClosedPrincipals = 20
	maxShareLinkedClosedPages      = 50
)

// shareLinkedClosedPage is a linked page as the window lists it.
type shareLinkedClosedPage struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Icon     string `json:"icon"`
	IconType string `json:"iconType"`
	Kind     string `json:"kind"`
	// Page is the page a database listed alone is in; its ID is the database's.
	Page string `json:"page,omitempty" db:"-"`
}

func registerPageShareLinkedClosedRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/pages/{id}/share-linked-closed", readPageShareLinkedClosed)
}

func readPageShareLinkedClosed(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("id"))
	principals := event.Request.URL.Query()["principal"]
	if pageID == "" || len(principals) == 0 || len(principals) > maxShareLinkedClosedPrincipals {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Name the people the page was shared with, as principal=user:<id> or principal=email:<address>.")
	}
	authorization, err := authorizePage(event.App, user.Id, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
	} else if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeGraphReadFailed,
			"Couldn't read the page's links.", "page_share_linked_closed", "authorize", errorCodeGraphReadFailed, err)
	}
	people := make([]string, 0, len(principals))
	for _, principal := range principals {
		kind, id, found := strings.Cut(strings.TrimSpace(principal), ":")
		switch {
		case !found || id == "" || len(id) > maxWorkspacePermissionIdentifierLength:
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Check the principals: user:<id> or email:<address>.")
		case kind == "user":
			people = append(people, id)
		case kind == "email":
			// An address no account has proven opens nothing beyond the page's own share yet.
			account, err := pageShareEmailAccount(event.App, authorization.Workspace.WorkspaceID, id)
			if err != nil {
				return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeGraphReadFailed,
					"Couldn't read the page's links.", "page_share_linked_closed", "email", errorCodeGraphReadFailed, err)
			}
			people = append(people, account)
		default:
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Check the principals: user:<id> or email:<address>.")
		}
	}
	pages, err := shareLinkedClosedPages(event.App, user.Id, authorization.Workspace.WorkspaceID, pageID, people)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeGraphReadFailed,
			"Couldn't read the page's links.", "page_share_linked_closed", "read", errorCodeGraphReadFailed, err)
	}
	return event.JSON(http.StatusOK, map[string]any{"pages": pages})
}

// shareLinkedClosedPages lists the pages page `pageID` links to that one of
// `people` can't read ("" for an address no account has proven) and the
// asker may share, in the order the page links them. A linked view's source
// inside a page is listed as that database alone, as Notion's lists it and
// lets them read it alone (database_share_access.go); its page stays as it is.
func shareLinkedClosedPages(app core.App, askerID, workspaceID, pageID string, people []string) ([]shareLinkedClosedPage, error) {
	linked := []struct {
		shareLinkedClosedPage
		Database string `db:"database_id"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[title]], [[page]].[[icon]], [[page]].[[icon_type]], [[page]].[[kind]], [[link]].[[database_id]]
		FROM (
			SELECT [[target_page_id]], [[database_id]], MIN([[at]]) AS [[at]] FROM (
				SELECT [[target_page_id]], '' AS [[database_id]], [[source_position]] AS [[at]] FROM {{leafen_block_page_references}}
				WHERE [[source_page_id]]={:page} AND [[workspace_id]]={:workspace}
				UNION ALL
				SELECT [[source]].[[page_id]], [[source]].[[id]], [[linked]].[[position]]
				FROM {{leafen_database_container_sources}} [[member]]
				JOIN {{leafen_database_containers}} [[linked]] ON [[linked]].[[id]]=[[member]].[[container_id]]
				JOIN {{leafen_database_containers}} [[source]] ON [[source]].[[id]]=[[member]].[[source_container_id]]
				WHERE [[member]].[[page_id]]={:page} AND [[member]].[[workspace_id]]={:workspace} AND [[member]].[[source_container_id]]!=''
			)
			WHERE [[target_page_id]]!={:page}
			GROUP BY [[target_page_id]], [[database_id]]
		) [[link]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]]=[[link]].[[target_page_id]]
		WHERE [[page]].[[workspace]]={:workspace} AND [[page]].[[in_trash]]=0
		ORDER BY [[link]].[[at]], [[page]].[[id]]
		LIMIT {:limit}
	`).Bind(dbx.Params{"page": pageID, "workspace": workspaceID, "limit": maxShareLinkedClosedPages}).All(&linked)
	if err != nil {
		return nil, err
	}
	databases := []string{}
	for _, target := range linked {
		if target.Database != "" {
			databases = append(databases, target.Database)
		}
	}
	names, err := databaseContainerNames(app, databases)
	if err != nil {
		return nil, err
	}
	closed, listed := []shareLinkedClosedPage{}, map[string]bool{}
	for _, row := range linked {
		target := row.shareLinkedClosedPage
		// A full-page database is its page, which its share opens.
		if name, found := names[row.Database]; found && row.Database != "" && !name.FullPage && target.Kind != pageKindDatabase {
			target = shareLinkedClosedPage{ID: row.Database, Title: name.Title, Kind: pageKindDatabase, Page: row.ID}
		}
		if listed[target.ID] {
			continue
		}
		listed[target.ID] = true
		under, err := pageAncestryIncludes(app, row.ID, pageID)
		if err != nil {
			return nil, err
		}
		if under {
			continue
		}
		shut, err := linkedPageShutToSomeone(app, target, people)
		if err != nil {
			return nil, err
		}
		if !shut {
			continue
		}
		if target.Page != "" {
			_, err = authorizeInlineDatabase(app, askerID, target.Page, target.ID, pageAccessRoleFullAccess)
		} else {
			_, err = authorizePageBody(app, askerID, target.ID, permissionWorkspaceOwner)
		}
		if isPermissionDenied(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		closed = append(closed, target)
	}
	return closed, nil
}

// linkedPageShutToSomeone reports whether one of the people can't read the
// page, or the database alone; "" stands for an address no account has proven.
func linkedPageShutToSomeone(app core.App, target shareLinkedClosedPage, people []string) (bool, error) {
	for _, person := range people {
		if person == "" {
			return true, nil
		}
		var err error
		if target.Page != "" {
			_, err = authorizeInlineDatabase(app, person, target.Page, target.ID, pageAccessRoleView)
		} else {
			_, err = authorizePage(app, person, target.ID, permissionWorkspaceRead)
		}
		if isPermissionDenied(err) {
			return true, nil
		} else if err != nil {
			return false, err
		}
	}
	return false, nil
}
