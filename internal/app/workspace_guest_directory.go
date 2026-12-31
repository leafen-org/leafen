package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's guests, as 설정 → 사람 → 게스트 lists them: the
// people outside the workspace whom its pages are shared with, by account
// or by an email address no member has, each with how many pages they can
// open there. Members read the list as they read the members; guests read
// neither. Pages in the trash and shares of deleted pages don't count. The
// pages themselves are named only to a reader with full access to them:
// the others are counted.

type storedWorkspaceGuestShare struct {
	PageID    string `db:"page_id"`
	Title     string `db:"title"`
	Icon      string `db:"icon"`
	IconType  string `db:"icon_type"`
	Role      string `db:"role"`
	CreatedAt int64  `db:"created_at"`
}

func readWorkspaceGuestDirectory(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query := event.Request.URL.Query()
	cursor, cursorValid := decodeWorkspaceGuestCursor(query.Get("cursor"))
	if workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength || !cursorValid ||
		len(query) > 1 || (len(query) == 1 && !query.Has("cursor")) {
		problem := "it takes cursor, the nextCursor the last answer gave, and nothing else"
		if !cursorValid {
			problem = queryCursorProblem
		}
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid, refusalMessage("Check the guest query.", problem))
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceRead)
	if err != nil {
		if isPermissionDenied(err) {
			return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
		}
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestListFailed,
			"Couldn't load the workspace guests.", "workspace_guest_directory", "authorize", errorCodeWorkspaceGuestListFailed, err)
	}
	response, err := loadWorkspaceGuestDirectory(event.App, workspaceID, user.Id, authorization.Restricted, cursor)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestListFailed,
			"Couldn't load the workspace guests.", "workspace_guest_directory", "read", errorCodeWorkspaceGuestListFailed, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	event.Response.Header().Set("Pragma", "no-cache")
	return event.JSON(http.StatusOK, response)
}

// workspaceGuestSharesSQL is a common table of the shares naming someone
// outside the workspace bound as workspaceId, on pages out of the trash
// (guestShareStandsSQL: a share on a page under one in the trash makes no
// guest until it is restored, but a database's page opened alone does): an
// account that is neither its owner nor a member, by its own share or an
// email address it verified and proved (account_email_identity.go: an
// unproven one opens nothing it names) or that the share's workspace trusts
// (account_email_workspace_trust.go), or an address no account has yet.
// An account is there while active in the workspace's organization, as a
// page shared with it opens (decidePageGrantWorkspace): a share left to
// someone removed from it or deactivated there opens nothing and makes no
// guest. guest_key names the guest: the account, or the address.
var workspaceGuestSharesSQL = guestSharesSQL(`[[permission]].[[workspace_id]] = {:workspaceId}`)

// guestSharesSQL is that table over the shares the filter keeps (an
// expression on [[permission]], a row of leafen_page_permissions), in any
// workspace: each share's own workspace decides who is outside it, kept as
// share_workspace_id — the one rule a workspace's guests and the server
// console's account places (administrator_account_places.go) both read, and
// whether a workspace has a guest at all (workspaceHasGuestSQL).
func guestSharesSQL(filter string) string {
	return `
	WITH [[guest_share]] AS (
		SELECT [[share]].*, COALESCE([[share]].[[account_id]], 'email:' || lower(trim([[share]].[[principal_id]]))) AS [[guest_key]]
		FROM (
			SELECT [[permission]].[[principal_type]], [[permission]].[[principal_id]], [[permission]].[[role]], [[permission]].[[created_at]], [[permission]].[[created_by]],
				[[permission]].[[workspace_id]] AS [[share_workspace_id]],
				[[page]].[[id]] AS [[page_id]], [[page]].[[title]], [[page]].[[icon]], [[page]].[[icon_type]],
				[[workspace]].[[workspace_owner]],
				` + guestShareAccountSQL("[[permission]].[[principal_type]]", "[[permission]].[[principal_id]]", "[[permission]].[[workspace_id]]") + ` AS [[account_id]]
			FROM {{leafen_page_permissions}} [[permission]]
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[permission]].[[page_id]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[permission]].[[workspace_id]]
			WHERE ` + filter + `
				AND [[permission]].[[principal_type]] IN ('user','email')
				AND ` + guestSharePageStandsSQL("[[page]]") + `
		) AS [[share]]
		WHERE ` + guestAccountOutsideSQL("[[share]].[[account_id]]", "[[share]].[[share_workspace_id]]", "[[share]].[[workspace_owner]]") + `
	)`
}

// guestShareAccountSQL is the account a share names, given its principal's
// type and ID and the share's workspace: a person's own share, or the account
// whose address it is, verified and proven or trusted by that workspace; NULL
// for an address no account has. An account's address is kept lowered and
// trimmed (its table's check), so it is found by its key: lowered again, each
// share's lookup read every address on the server, and a workspace's guests
// grew as their count times the server's addresses — every share window,
// every People sync and every share given read them.
func guestShareAccountSQL(principalType, principalID, workspaceID string) string {
	return `CASE WHEN ` + principalType + ` = 'user' THEN ` + principalID + ` ELSE (
					SELECT [[email]].[[user_id]] FROM {{leafen_account_emails}} [[email]]
					WHERE [[email]].[[email]] = lower(trim(` + principalID + `))
						AND ` + provenAccountEmailInSQL("[[email]].", workspaceID) + `
					ORDER BY [[email]].[[user_id]] LIMIT 1
				) END`
}

// workspaceGuestAccountSQL is whether the account in account is a guest of
// the workspace bound as workspaceId by the rule of its guests' table
// (workspaceGuestSharesSQL), asked of that account alone: outside it, with a
// share there of its own or at an address of theirs proven, or trusted there, on
// a page that counts — found by the account's shares and addresses, where a
// look in the table read every share of the workspace for each one asked.
func workspaceGuestAccountSQL(account string) string {
	return `(` + guestAccountOutsideSQL(account, "{:workspaceId}",
		"(SELECT [[guest_place]].[[workspace_owner]] FROM {{leafen_workspaces}} [[guest_place]] WHERE [[guest_place]].[[id]] = {:workspaceId})") + `
		AND (EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[guest_own_share]] INDEXED BY [[idx_leafen_page_permissions_actor_page]]
				JOIN {{leafen_pages}} [[guest_own_page]] ON [[guest_own_page]].[[id]] = [[guest_own_share]].[[page_id]]
				WHERE [[guest_own_share]].[[workspace_id]] = {:workspaceId} AND [[guest_own_share]].[[principal_type]] = 'user'
					AND [[guest_own_share]].[[principal_id]] = ` + account + ` AND ` + guestSharePageStandsSQL("[[guest_own_page]]") + `)
			OR EXISTS (SELECT 1 FROM {{leafen_account_emails}} [[guest_address]]
				WHERE [[guest_address]].[[user_id]] = ` + account + ` AND ` + provenAccountEmailInSQL("[[guest_address]].", "{:workspaceId}") + `
					AND EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[guest_address_share]] INDEXED BY [[idx_leafen_page_permissions_email_address]]
						JOIN {{leafen_pages}} [[guest_address_page]] ON [[guest_address_page]].[[id]] = [[guest_address_share]].[[page_id]]
						WHERE [[guest_address_share]].[[principal_type]] = 'email'
							AND lower(trim([[guest_address_share]].[[principal_id]])) = +[[guest_address]].[[email]]
							AND [[guest_address_share]].[[workspace_id]] = {:workspaceId} AND ` + guestSharePageStandsSQL("[[guest_address_page]]") + `))))`
}

// guestAccountOutsideSQL is whether the account a share names (account, NULL
// for an address no account has) is outside the share's workspace
// (workspaceID, owned by owner): neither its owner nor a member, and active
// in its organization.
func guestAccountOutsideSQL(account, workspaceID, owner string) string {
	return `(` + account + ` IS NULL OR (NOT (
			` + account + ` = ` + owner + `
			OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[membership]]
				WHERE [[membership]].[[workspace_id]] = ` + workspaceID + ` AND [[membership]].[[user_id]] = ` + account + `)
		) AND EXISTS (SELECT 1 FROM {{leafen_workspaces}} [[guest_workspace]]
			JOIN {{leafen_organization_memberships}} [[standing]] ON [[standing]].[[organization]] = [[guest_workspace]].[[organization]]
			WHERE [[guest_workspace]].[[id]] = ` + workspaceID + ` AND [[standing]].[[user]] = ` + account + `
				AND [[standing]].[[status]] = 'active')))`
}

// guestSharePageStandsSQL is whether the page a share is on (an alias of
// leafen_pages) makes a guest: not one an import is still staging, and
// standing as a guest's page does (guestShareStandsSQL).
func guestSharePageStandsSQL(page string) string {
	return page + `.[[notion_import_staging]] = 0 AND ` + guestShareStandsSQL(page)
}

// workspaceHasGuestSQL is whether the workspace bound as workspaceId has a
// guest, by the rule of its guests' table (guestSharesSQL), reading its
// people rather than its shares: the distinct people its shares name, walked
// one after another along the shares' index, each told inside or outside it
// once, and of those outside only whether one share of theirs is on a page
// that counts. A workspace whose pages are shared among its members alone,
// tens of thousands of shares, reads as many rows as it has people.
var workspaceHasGuestSQL = `
	WITH RECURSIVE [[principal]]([[principal_type]], [[principal_id]]) AS (
		SELECT [[kind]].[[column1]], (SELECT MIN([[next]].[[principal_id]])
			FROM {{leafen_page_permissions}} [[next]] INDEXED BY [[idx_leafen_page_permissions_actor_page]]
			WHERE [[next]].[[workspace_id]] = {:workspaceId} AND [[next]].[[principal_type]] = [[kind]].[[column1]])
		FROM (VALUES ('user'), ('email')) [[kind]]
		UNION ALL
		SELECT [[principal]].[[principal_type]], (SELECT MIN([[next]].[[principal_id]])
			FROM {{leafen_page_permissions}} [[next]] INDEXED BY [[idx_leafen_page_permissions_actor_page]]
			WHERE [[next]].[[workspace_id]] = {:workspaceId} AND [[next]].[[principal_type]] = [[principal]].[[principal_type]]
				AND [[next]].[[principal_id]] > [[principal]].[[principal_id]])
		FROM [[principal]] WHERE [[principal]].[[principal_id]] IS NOT NULL
	), [[person]] AS MATERIALIZED (
		SELECT [[principal]].[[principal_type]], [[principal]].[[principal_id]],
			` + guestShareAccountSQL("[[principal]].[[principal_type]]", "[[principal]].[[principal_id]]", "{:workspaceId}") + ` AS [[account_id]]
		FROM [[principal]] WHERE [[principal]].[[principal_id]] IS NOT NULL
	)
	SELECT EXISTS (SELECT 1 FROM [[person]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = {:workspaceId}
		WHERE ` + guestAccountOutsideSQL("[[person]].[[account_id]]", "{:workspaceId}", "[[workspace]].[[workspace_owner]]") + `
			AND EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[permission]] INDEXED BY [[idx_leafen_page_permissions_actor_page]]
				JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[permission]].[[page_id]]
				WHERE [[permission]].[[workspace_id]] = {:workspaceId}
					AND [[permission]].[[principal_type]] = [[person]].[[principal_type]]
					AND [[permission]].[[principal_id]] = [[person]].[[principal_id]]
					AND ` + guestSharePageStandsSQL("[[page]]") + `))`

type storedWorkspaceGuest struct {
	GuestKey    string  `db:"guest_key"`
	AccountID   *string `db:"account_id"`
	DisplayName string  `db:"display_name"`
	Email       string  `db:"email"`
	Avatar      *string `db:"avatar"`
	PageCount   int     `db:"page_count"`
	FirstShared int64   `db:"first_shared"`
}

// workspaceGuestCursor is where a guest directory window starts: after the
// guest first shared with at At, whose key is Key.
type workspaceGuestCursor struct {
	At  int64  `json:"a"`
	Key string `json:"k"`
}

func decodeWorkspaceGuestCursor(raw string) (*workspaceGuestCursor, bool) {
	if raw = strings.TrimSpace(raw); raw == "" {
		return nil, true
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	cursor := workspaceGuestCursor{}
	if len(raw) > 1024 || err != nil || json.Unmarshal(decoded, &cursor) != nil || cursor.Key == "" {
		return nil, false
	}
	return &cursor, true
}

// loadWorkspaceGuestDirectory reads a window of the workspace's guests in the
// order they were first shared with, from the cursor on, each with how many
// pages they can open, and how many guests there are; nextCursor goes on
// while more follow. A restricted reader sees the guests they share a place with,
// and no address of theirs (restricted_member_people.go).
func loadWorkspaceGuestDirectory(app core.App, workspaceID, readerID string, restricted bool, cursor *workspaceGuestCursor) (workspaceGuestDirectoryResponse, error) {
	params := dbx.Params{"workspaceId": workspaceID, "readerId": readerID, "limit": maxWorkspaceGuestDirectoryGuests + 1}
	visible, err := restrictedPeopleKept(app, params, restricted, "[[guest_share]].[[account_id]]")
	if err != nil {
		return workspaceGuestDirectoryResponse{}, err
	}
	if visible != "" {
		visible = `WHERE ` + visible
	}
	after := ""
	if cursor != nil {
		after = `HAVING (MIN([[guest_share]].[[created_at]]), [[guest_share]].[[guest_key]]) > ({:afterAt}, {:afterKey})`
		params["afterAt"], params["afterKey"] = cursor.At, cursor.Key
	}
	guests := []storedWorkspaceGuest{}
	if err := app.DB().NewQuery(workspaceGuestSharesSQL + `
		SELECT [[guest_share]].[[guest_key]], MAX([[guest_share]].[[account_id]]) AS [[account_id]],
			COALESCE(MAX(` + accountNameSQL("user") + `), '') AS [[display_name]],
			COALESCE(MAX(` + accountEmailSQL("user") + `), MAX([[guest_share]].[[principal_id]])) AS [[email]],
			NULLIF(MAX([[user]].[[profile_avatar]]),'') AS [[avatar]],
			COUNT(DISTINCT [[guest_share]].[[page_id]]) AS [[page_count]],
			MIN([[guest_share]].[[created_at]]) AS [[first_shared]]
		FROM [[guest_share]]
		LEFT JOIN {{users}} [[user]] ON [[user]].[[id]] = [[guest_share]].[[account_id]]
		` + visible + `
		GROUP BY [[guest_share]].[[guest_key]]
		` + after + `
		ORDER BY MIN([[guest_share]].[[created_at]]), [[guest_share]].[[guest_key]]
		LIMIT {:limit}
	`).Bind(params).All(&guests); err != nil {
		return workspaceGuestDirectoryResponse{}, err
	}
	response := workspaceGuestDirectoryResponse{WorkspaceID: workspaceID, Guests: []workspaceGuestDirectoryItem{}}
	// The count is of people: an app's account installed as a guest is
	// listed, marked as the app it is, and counted with no one.
	people := `([[guest_share]].[[account_id]] IS NULL OR NOT ` + integrationAccountSQL("[[guest_share]].[[account_id]]") + `)`
	if visible == "" {
		people = "WHERE " + people
	} else {
		people = visible + " AND " + people
	}
	if err := app.DB().NewQuery(workspaceGuestSharesSQL + `
		SELECT COUNT(DISTINCT [[guest_share]].[[guest_key]]) FROM [[guest_share]] ` + people,
	).Bind(params).Row(&response.Total); err != nil {
		return workspaceGuestDirectoryResponse{}, err
	}
	if len(guests) > maxWorkspaceGuestDirectoryGuests {
		guests = guests[:maxWorkspaceGuestDirectoryGuests]
		last := guests[len(guests)-1]
		encoded, _ := json.Marshal(workspaceGuestCursor{At: last.FirstShared, Key: last.GuestKey})
		response.NextCursor = base64.RawURLEncoding.EncodeToString(encoded)
	}
	accounts := make([]string, 0, len(guests))
	for _, guest := range guests {
		if guest.AccountID != nil {
			accounts = append(accounts, *guest.AccountID)
		}
	}
	apps, err := integrationAccountUsers(app, accounts)
	if err != nil {
		return workspaceGuestDirectoryResponse{}, err
	}
	stopped, err := accountsStopped(app, accounts)
	if err != nil {
		return workspaceGuestDirectoryResponse{}, err
	}
	for _, guest := range guests {
		item := workspaceGuestDirectoryItem{
			DisplayName: guest.DisplayName, Email: guest.Email, Avatar: guest.Avatar, PageCount: guest.PageCount,
		}
		if guest.AccountID != nil {
			item.UserID = *guest.AccountID
		}
		// An app's account has no address of its own to show.
		if item.App = apps[item.UserID]; item.App {
			item.Email = ""
		}
		item.Suspended = stopped[item.UserID] && !item.App
		item.Email = peopleEmailShown(restricted, readerID, item.UserID, item.Email)
		item.DisplayName = firstNonEmptyString(item.DisplayName, item.Email)
		response.Guests = append(response.Guests, item)
	}
	return response, nil
}

// readWorkspaceGuestPages lists the pages one guest can open in the
// workspace, a window at a time from the cursor, for the guest's page menu
// (GET .../guests/pages?guest=<account or email:address>): those the reader
// has full access to by title, the others only counted as noAccess, the
// menu ending with "공유된 페이지 또는 개인 페이지 N개 · 사용 권한 없음".
func readWorkspaceGuestPages(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query := event.Request.URL.Query()
	guest := normalizedWorkspaceGuestKey(query.Get("guest"))
	afterAt, afterPage := int64(0), ""
	if raw := strings.TrimSpace(query.Get("cursor")); raw != "" {
		at, page, found := strings.Cut(raw, ":")
		parsed, err := strconv.ParseInt(at, 10, 64)
		if !found || err != nil || page == "" {
			guest = ""
		}
		afterAt, afterPage = parsed, page
	}
	if workspaceID == "" || guest == "" || len(guest) > 512 {
		problem := "guest is the guest's key, as GET /workspaces/{workspaceId}/guests gives it"
		if strings.TrimSpace(query.Get("guest")) != "" && strings.TrimSpace(query.Get("cursor")) != "" {
			problem = queryCursorProblem
		}
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid, refusalMessage("Check the guest query.", problem))
	}
	guest, err := workspaceGuestKeyOf(event.App, workspaceID, guest)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestListFailed,
			"Couldn't load the guest's pages.", "workspace_guest_directory", "guest", errorCodeWorkspaceGuestListFailed, err)
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceRead)
	if err != nil {
		if isPermissionDenied(err) {
			return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
		}
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestListFailed,
			"Couldn't load the guest's pages.", "workspace_guest_directory", "authorize", errorCodeWorkspaceGuestListFailed, err)
	}
	params := dbx.Params{"workspaceId": workspaceID, "readerId": user.Id, "guest": guest, "afterAt": afterAt, "afterPage": afterPage,
		"limit": maxWorkspaceGuestDirectoryGuests + 1}
	visible, err := restrictedPeopleKept(event.App, params, authorization.Restricted, "[[guest_share]].[[account_id]]")
	if visible != "" {
		visible = `AND ` + visible
	}
	// A page shared with the guest's account and an address they proved is one page.
	shares := []storedWorkspaceGuestShare{}
	if err == nil {
		err = event.App.DB().NewQuery(workspaceGuestSharesSQL + `
		SELECT [[page_id]], MAX([[title]]) AS [[title]], MAX([[icon]]) AS [[icon]], MAX([[icon_type]]) AS [[icon_type]],
			MAX([[role]]) AS [[role]], MIN([[created_at]]) AS [[created_at]]
		FROM [[guest_share]]
		WHERE [[guest_key]] = {:guest} ` + visible + `
		GROUP BY [[page_id]]
		HAVING (MIN([[created_at]]), [[page_id]]) > ({:afterAt}, {:afterPage})
		ORDER BY MIN([[created_at]]), [[page_id]] LIMIT {:limit}
	`).Bind(params).All(&shares)
	}
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestListFailed,
			"Couldn't load the guest's pages.", "workspace_guest_directory", "pages", errorCodeWorkspaceGuestListFailed, err)
	}
	response := workspaceGuestPagesResponse{Pages: []workspaceGuestPage{}}
	if len(shares) > maxWorkspaceGuestDirectoryGuests {
		shares = shares[:maxWorkspaceGuestDirectoryGuests]
		last := shares[len(shares)-1]
		response.NextCursor = strconv.FormatInt(last.CreatedAt, 10) + ":" + last.PageID
	}
	for _, share := range shares {
		access, err := authorizePageAccessRole(event.App, user.Id, share.PageID, pageAccessRoleView)
		if isPermissionDenied(err) || (err == nil && access.apartFromHold().AccessRole < pageAccessRoleFullAccess) {
			response.NoAccess++
			continue
		}
		if err != nil {
			return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestListFailed,
				"Couldn't load the guest's pages.", "workspace_guest_directory", "page-access", errorCodeWorkspaceGuestListFailed, err)
		}
		response.Pages = append(response.Pages, workspaceGuestPage{
			PageID: share.PageID, Title: share.Title, Icon: share.Icon, IconType: share.IconType, Role: share.Role,
		})
	}
	names := newListedNames()
	for index := range response.Pages {
		names.page(response.Pages[index].PageID, &response.Pages[index].Title)
	}
	names.asRead(event.App, user.Id)
	// Each named as the app names a page with no title, by its kind.
	pageIDs := make([]string, 0, len(response.Pages))
	for _, page := range response.Pages {
		pageIDs = append(pageIDs, page.PageID)
	}
	kinds, err := loadPageNameKinds(event.App, readerCloser(event.App, user.Id), pageIDs)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceGuestListFailed,
			"Couldn't load the guest's pages.", "workspace_guest_directory", "page-kinds", errorCodeWorkspaceGuestListFailed, err)
	}
	for index := range response.Pages {
		named := kinds[response.Pages[index].PageID]
		response.Pages[index].PageKind, response.Pages[index].ViewBlock, response.Pages[index].SourceTitles = named.Kind, named.ViewBlock, named.SourceTitles
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

// normalizedWorkspaceGuestKey is a guest as the directory names them: an
// account id, or "email:" and an address in lower case.
func normalizedWorkspaceGuestKey(raw string) string {
	guest := strings.TrimSpace(raw)
	if address, isEmail := strings.CutPrefix(guest, "email:"); isEmail {
		address = strings.ToLower(strings.TrimSpace(address))
		if address == "" {
			return ""
		}
		return "email:" + address
	}
	return guest
}
