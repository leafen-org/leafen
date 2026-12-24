package app

import (
	"encoding/base64"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The share window, once it has shared a page with people, asks which of the
// pages the page links to — a mention in its body, title or cells, a link
// to a page, the database a linked view on it shows — those people still
// can't open, as the window then says
// "일부 링크된 콘텐츠가 표시되지 않습니다" over the list and offers to let
// them read each ("사용 권한 허용" gives a member "읽기 허용" on a private
// page of the sharer's the page mentions, "확인" changes nothing; a linked
// view's database is listed by its name, and "사용 권한 허용" lets a guest
// read that database alone). Only
// pages the asker may share — their full access — are listed, since only
// those can be opened to them from here; the page itself and the pages under
// it, which its share reaches, are not. A linked view's database is its own
// page for a full-page database, and for one inside a page the database
// alone, which its own share opens. The page's links are read a window at a
// time, in the order the page links them, and the answer names the next
// window's cursor while links are left, so every link is asked about however
// many there are; the window asks for as many people at once as a request
// names, a share to more asking in turns.

const (
	maxShareLinkedClosedPrincipals = 20
	shareLinkedClosedLinkWindow    = 100
)

// shareLinkedClosedCursor is where the next window of a page's links starts:
// after the link at this place, to this page, through this database.
type shareLinkedClosedCursor struct{ At, Page, Database string }

// The cursor goes out as one opaque word: its three parts, apart.
const shareLinkedClosedCursorApart = "\x1f"

func (cursor shareLinkedClosedCursor) encoded() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{cursor.At, cursor.Page, cursor.Database}, shareLinkedClosedCursorApart)))
}

// decodeShareLinkedClosedCursor reads a cursor an answer gave; false for any other word.
func decodeShareLinkedClosedCursor(raw string) (shareLinkedClosedCursor, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	parts := strings.Split(string(decoded), shareLinkedClosedCursorApart)
	if err != nil || len(parts) != 3 || parts[1] == "" {
		return shareLinkedClosedCursor{}, false
	}
	return shareLinkedClosedCursor{At: parts[0], Page: parts[1], Database: parts[2]}, true
}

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
	after := shareLinkedClosedCursor{}
	if raw := strings.TrimSpace(event.Request.URL.Query().Get("cursor")); raw != "" {
		var read bool
		if after, read = decodeShareLinkedClosedCursor(raw); !read {
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Check the cursor: the nextCursor the last answer gave, or none to start.")
		}
	}
	pages, next, err := shareLinkedClosedPages(event.App, user.Id, authorization.Workspace.WorkspaceID, pageID, people, after)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeGraphReadFailed,
			"Couldn't read the page's links.", "page_share_linked_closed", "read", errorCodeGraphReadFailed, err)
	}
	answer := map[string]any{"pages": pages}
	if next != nil {
		answer["nextCursor"] = next.encoded()
	}
	return event.JSON(http.StatusOK, answer)
}

// shareLinkedClosedPages lists, of a window of the links of page `pageID`
// after `after`, the pages one of `people` can't read ("" for an address no
// account has proven) and the asker may share, in the order the page links
// them, and where the next window starts while links are left. A linked
// view's source inside a page is listed as that database alone, which its
// own share opens to them (database_share_access.go); its page stays as it
// is.
func shareLinkedClosedPages(
	app core.App, askerID, workspaceID, pageID string, people []string, after shareLinkedClosedCursor,
) ([]shareLinkedClosedPage, *shareLinkedClosedCursor, error) {
	linked := []struct {
		shareLinkedClosedPage
		Database string `db:"database_id"`
		At       string `db:"at"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[title]], [[page]].[[icon]], [[page]].[[icon_type]], [[page]].[[kind]], [[link]].[[database_id]],
			[[link]].[[at]]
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
			AND ({:afterPage}='' OR ([[link]].[[at]], [[page]].[[id]], [[link]].[[database_id]]) > ({:afterAt}, {:afterPage}, {:afterDatabase}))
		ORDER BY [[link]].[[at]], [[page]].[[id]], [[link]].[[database_id]]
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"page": pageID, "workspace": workspaceID, "limit": shareLinkedClosedLinkWindow + 1,
		"afterAt": after.At, "afterPage": after.Page, "afterDatabase": after.Database,
	}).All(&linked)
	if err != nil {
		return nil, nil, err
	}
	var next *shareLinkedClosedCursor
	if len(linked) > shareLinkedClosedLinkWindow {
		linked = linked[:shareLinkedClosedLinkWindow]
		last := linked[len(linked)-1]
		next = &shareLinkedClosedCursor{At: last.At, Page: last.ID, Database: last.Database}
	}
	databases := []string{}
	for _, target := range linked {
		if target.Database != "" {
			databases = append(databases, target.Database)
		}
	}
	closed, listed, closer := []shareLinkedClosedPage{}, map[string]bool{}, readerCloser(app, askerID)
	names, err := databaseContainerNamesFor(app, closer, databases)
	if err != nil {
		return nil, nil, err
	}
	for _, row := range linked {
		target := row.shareLinkedClosedPage
		// A full-page database is its page, which its share opens.
		if name, found := names[row.Database]; found && row.Database != "" && !name.FullPage && target.Kind != pageKindDatabase {
			target = shareLinkedClosedPage{ID: row.Database, Title: databaseNameAsRead(closer, name.Title, name.Spans), Kind: pageKindDatabase, Page: row.ID}
		} else {
			target.Title = pageTitleAsReadBy(app, closer, target.ID, target.Title)
		}
		if listed[target.ID] {
			continue
		}
		listed[target.ID] = true
		under, err := pageAncestryIncludes(app, row.ID, pageID)
		if err != nil {
			return nil, nil, err
		}
		if under {
			continue
		}
		shut, err := linkedPageShutToSomeone(app, target, people)
		if err != nil {
			return nil, nil, err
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
			return nil, nil, err
		}
		closed = append(closed, target)
	}
	return closed, next, nil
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
