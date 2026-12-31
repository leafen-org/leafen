package app

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The workspace's members, as 설정 › 사람 lists them, come a window at a
// time in the order its members table shows them when sort names one: by
// name in the reader's language, A to Z at first, or by role with the owners
// first and then by name, either way round; q finds those whose name or
// email holds it, and those of the roles the reader's language names with
// it (roles). The table reads the next window as its end comes into view
// and asks for another order or words; each answer says how many people
// the workspace has, its owners and how many the words find. Read
// whole first, a workspace of 10,000 showed its people some forty seconds
// after the tab opened. Without sort the list goes by account, as it always
// has, for those that need every member (a group's names and choices): in
// pages of up to 5,000, where 32 at a time took that workspace some three
// hundred reads, one after another.

const workspaceMemberWindowCursorVersion = 2

// workspaceMemberDirectoryOrder is the order and words a windowed read asks for.
type workspaceMemberDirectoryOrder struct {
	Sort       string
	Descending bool
	Locale     string
	Query      string
	// Roles are those whose name, in the reader's language, holds the words:
	// the people of one are found as those whose own name holds them are.
	Roles string
}

func (order workspaceMemberDirectoryOrder) ordered() bool { return order.Sort != "" }

// places is the order the organization's members table keeps too: the same
// names, the same roles first, the same ties by account.
func (order workspaceMemberDirectoryOrder) places() organizationSettingsMemberOrder {
	return organizationSettingsMemberOrder{Sort: order.Sort, Descending: order.Descending, Locale: order.Locale, Query: order.Query}
}

// workspaceMemberWindowCursor says where a window ended, for which order and
// words, so the next goes on from there however the members changed meanwhile.
type workspaceMemberWindowCursor struct {
	Version     int    `json:"v"`
	PrincipalID string `json:"p"`
	WorkspaceID string `json:"w"`
	Sort        string `json:"sort"`
	Order       string `json:"order"`
	Locale      string `json:"locale,omitempty"`
	Query       string `json:"q,omitempty"`
	Roles       string `json:"roles,omitempty"`
	Rank        int    `json:"rank"`
	Group       int    `json:"group"`
	Key         string `json:"key"`
	UserID      string `json:"userId"`
}

// storedWorkspaceMemberName is what a listed person is ordered, found and counted by.
type storedWorkspaceMemberName struct {
	UserID      string `db:"user_id"`
	DisplayName string `db:"display_name"`
	Email       string `db:"email"`
	Role        string `db:"role"`
	App         int    `db:"app"`
}

// workspaceMemberRestrictedRole is how a directory search names a restricted
// member's role; an owner's and a member's are their own.
const workspaceMemberRestrictedRole = "restricted"

// parseWorkspaceMemberDirectoryOrder reads sort (user or role), order (asc,
// the default, or desc), locale (the reader's language), q and, with it,
// roles (owner, member and restricted, comma between); without sort the
// others aren't taken.
func parseWorkspaceMemberDirectoryOrder(values url.Values) (workspaceMemberDirectoryOrder, error) {
	order := workspaceMemberDirectoryOrder{
		Sort: strings.TrimSpace(values.Get("sort")), Locale: strings.TrimSpace(values.Get("locale")),
		Query: strings.TrimSpace(values.Get("q")), Roles: strings.TrimSpace(values.Get("roles")),
	}
	direction := strings.TrimSpace(values.Get("order"))
	switch order.Sort {
	case "":
		for _, given := range [][2]string{{"order", direction}, {"locale", order.Locale}, {"q", order.Query}, {"roles", order.Roles}} {
			if given[1] != "" {
				return order, refuse(errWorkspaceMemberListInvalid, "%s goes with sort, which is %s or %s", given[0],
					organizationSettingsMemberSortUser, organizationSettingsMemberSortRole)
			}
		}
		return order, nil
	case organizationSettingsMemberSortUser, organizationSettingsMemberSortRole:
	default:
		return order, refuse(errWorkspaceMemberListInvalid, "sort is %s or %s, not %q",
			organizationSettingsMemberSortUser, organizationSettingsMemberSortRole, order.Sort)
	}
	switch direction {
	case "", organizationSettingsMemberOrderAscending:
	case organizationSettingsMemberOrderDescending:
		order.Descending = true
	default:
		return order, refuse(errWorkspaceMemberListInvalid, "order is %s or %s, not %q",
			organizationSettingsMemberOrderAscending, organizationSettingsMemberOrderDescending, direction)
	}
	if len(order.Locale) > organizationSettingsLocaleBytes {
		return order, refuse(errWorkspaceMemberListInvalid, "locale is a language tag, such as en or ko, of at most %d characters", organizationSettingsLocaleBytes)
	}
	if utf8.RuneCountInString(order.Query) > workspaceMemberListQueryRunes {
		return order, refuse(errWorkspaceMemberListInvalid, "q has at most %d characters", workspaceMemberListQueryRunes)
	}
	if order.Roles != "" {
		if order.Query == "" {
			return order, refuse(errWorkspaceMemberListInvalid, "roles goes with q, the words to find")
		}
		seen := map[string]bool{}
		for _, role := range strings.Split(order.Roles, ",") {
			if (role != workspaceRoleOwner && role != workspaceRoleMember && role != workspaceMemberRestrictedRole) || seen[role] {
				return order, refuse(errWorkspaceMemberListInvalid, "roles lists %s, %s and %s, each at most once with a comma between, not %q",
					workspaceRoleOwner, workspaceRoleMember, workspaceMemberRestrictedRole, order.Roles)
			}
			seen[role] = true
		}
	}
	return order, nil
}

// rolesFound says whether the words name a person's role.
func (order workspaceMemberDirectoryOrder) rolesFound(app core.App, workspaceID string) (func(userID, role string) bool, error) {
	if order.Query == "" || order.Roles == "" {
		return func(string, string) bool { return false }, nil
	}
	restricted, err := workspaceRestrictedMembers(app, workspaceID)
	if err != nil {
		return nil, err
	}
	named := strings.Split(order.Roles, ",")
	return func(userID, role string) bool {
		if role != workspaceRoleOwner {
			role = workspaceRoleMember
			if restricted[userID] {
				role = workspaceMemberRestrictedRole
			}
		}
		return slices.Contains(named, role)
	}, nil
}

// workspaceMemberDirectoryWindow is a window of limit of the people the
// reader lists, in order, after the place a cursor names (nil from the
// first), with the counts the table shows and where the next window starts
// (nil at the end). Each read orders the names of all of them, which only
// the reader's language can, and reads the rest of what the window shows for
// its own people only. The words find people by the addresses the reader is
// shown, an app no one's (query.App).
func workspaceMemberDirectoryWindow(
	app core.App, workspaceID, readerID string, restricted bool, query workspaceMemberListQuery,
	after *organizationSettingsMemberPlace, response *workspaceMemberDirectoryResponse,
) ([]storedWorkspaceMemberDirectoryRow, error) {
	names := []storedWorkspaceMemberName{}
	params := dbx.Params{"workspaceId": workspaceID, "readerId": readerID}
	visible, err := restrictedPeopleFilter(app, params, restricted)
	if err != nil {
		return nil, err
	}
	if err := app.DB().NewQuery(`
		SELECT [[user]].[[id]] AS [[user_id]],
			` + accountNameSQL("user") + ` AS [[display_name]],
			[[user]].[[email]], 'owner' AS [[role]],
			CASE WHEN ` + integrationAccountSQL("[[user]].[[id]]") + ` THEN 1 ELSE 0 END AS [[app]]
		FROM {{leafen_workspaces}} [[workspace]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[workspace]].[[workspace_owner]]
		WHERE [[workspace]].[[id]]={:workspaceId}
		UNION ALL
		SELECT [[user]].[[id]], ` + accountNameSQL("user") + `,
			[[user]].[[email]], ` + workspaceMemberRoleSQL + `,
			CASE WHEN ` + integrationAccountSQL("[[user]].[[id]]") + ` THEN 1 ELSE 0 END
		FROM {{leafen_workspace_memberships}} [[membership]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user_id]]
		WHERE [[membership]].[[workspace_id]]={:workspaceId}
			AND [[membership]].[[user_id]] != (SELECT [[workspace_owner]] FROM {{leafen_workspaces}} WHERE [[id]]={:workspaceId})` +
		visible).Bind(params).All(&names); err != nil {
		return nil, err
	}
	order := query.Order.places()
	wanted := strings.ToLower(query.Order.Query)
	collation := newPeopleNameOrder(query.Order.Locale)
	ofRoleFound, err := query.Order.rolesFound(app, workspaceID)
	if err != nil {
		return nil, err
	}
	people, owners := 0, 0
	places := make([]organizationSettingsMemberPlace, 0, len(names))
	for _, row := range names {
		if row.App == 0 {
			people++
			if row.Role == workspaceRoleOwner {
				owners++
			}
		}
		// A restricted reader, and an app, is shown no one's address but their own: it neither names
		// nor finds them (findsByAddress). An app's account has no address of its own to find it by.
		email := peopleEmailShown(restricted || query.App, readerID, row.UserID, row.Email)
		if row.App != 0 {
			email = ""
		}
		// Nor is an app told the address someone without a name goes by (peopleNames).
		if query.App && email == "" && row.DisplayName == row.Email {
			row.DisplayName = ""
		}
		if wanted != "" && !strings.Contains(strings.ToLower(row.DisplayName), wanted) &&
			!strings.Contains(strings.ToLower(email), wanted) && !strings.Contains(strings.ToLower(row.UserID), wanted) &&
			!ofRoleFound(row.UserID, row.Role) {
			continue
		}
		rank := 1
		if row.Role == workspaceRoleOwner {
			rank = 0
		}
		label := strings.TrimSpace(row.DisplayName)
		if label == "" {
			label = visibleAccountEmail(strings.TrimSpace(email))
		}
		if label == "" {
			label = row.UserID
		}
		places = append(places, organizationSettingsMemberPlace{rank: rank, name: collation.key(label), userID: row.UserID, id: row.UserID})
	}
	response.PeopleCount, response.OwnerCount = &people, &owners
	listed := len(places)
	response.ListedCount = &listed
	slices.SortFunc(places, order.compare)
	start := 0
	if after != nil {
		start, _ = slices.BinarySearchFunc(places, *after, order.compare)
		for start < len(places) && order.compare(places[start], *after) <= 0 {
			start++
		}
	}
	end := min(start+query.Limit, len(places))
	ids := make([]string, 0, end-start)
	for _, place := range places[start:end] {
		ids = append(ids, place.userID)
	}
	rows, err := loadWorkspaceMemberDirectoryRowsByID(app, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	if end < len(places) && end > start {
		last := places[end-1]
		next, err := encodeWorkspaceMemberWindowCursor(workspaceMemberWindowCursor{
			Version: workspaceMemberWindowCursorVersion, PrincipalID: readerID, WorkspaceID: workspaceID,
			Sort: order.Sort, Order: order.orderWord(), Locale: order.Locale, Query: order.Query, Roles: query.Order.Roles,
			Rank: last.rank, Group: last.name.group, Key: base64.RawURLEncoding.EncodeToString(last.name.key),
			UserID: last.userID,
		})
		if err != nil {
			return nil, err
		}
		response.NextCursor = &next
	}
	return rows, nil
}

// loadWorkspaceMemberDirectoryRowsByID reads the people named, in the order named.
func loadWorkspaceMemberDirectoryRowsByID(app core.App, workspaceID string, ids []string) ([]storedWorkspaceMemberDirectoryRow, error) {
	if len(ids) == 0 {
		return []storedWorkspaceMemberDirectoryRow{}, nil
	}
	named, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	found := []storedWorkspaceMemberDirectoryRow{}
	if err := app.DB().NewQuery(`
		SELECT [[user]].[[id]] AS [[id]],[[workspace]].[[id]] AS [[workspace_id]],[[user]].[[id]] AS [[user_id]],
			` + accountNameSQL("user") + ` AS [[display_name]],
			[[user]].[[email]],NULLIF([[user]].[[profile_avatar]],'') AS [[avatar]],'owner' AS [[role]],
			CAST(unixepoch([[user]].[[created]])*1000 AS INTEGER) AS [[created_at]],
			CAST(unixepoch([[user]].[[updated]])*1000 AS INTEGER) AS [[updated_at]]
		FROM {{leafen_workspaces}} [[workspace]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[workspace]].[[workspace_owner]]
		WHERE [[workspace]].[[id]]={:workspaceId} AND [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:named}))
		UNION ALL
		SELECT [[user]].[[id]],[[membership]].[[workspace_id]],[[user]].[[id]],
			` + accountNameSQL("user") + `,
			[[user]].[[email]],NULLIF([[user]].[[profile_avatar]],''),
			` + workspaceMemberRoleSQL + `,[[membership]].[[created]],[[membership]].[[updated]]
		FROM {{leafen_workspace_memberships}} [[membership]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user_id]]
		WHERE [[membership]].[[workspace_id]]={:workspaceId}
			AND [[membership]].[[user_id]] IN (SELECT [[value]] FROM json_each({:named}))
			AND [[membership]].[[user_id]] != (SELECT [[workspace_owner]] FROM {{leafen_workspaces}} WHERE [[id]]={:workspaceId})
	`).Bind(dbx.Params{"workspaceId": workspaceID, "named": string(named)}).All(&found); err != nil {
		return nil, err
	}
	byID := make(map[string]storedWorkspaceMemberDirectoryRow, len(found))
	for _, row := range found {
		byID[row.UserID] = row
	}
	rows := make([]storedWorkspaceMemberDirectoryRow, 0, len(ids))
	for _, id := range ids {
		if row, ok := byID[id]; ok {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func encodeWorkspaceMemberWindowCursor(cursor workspaceMemberWindowCursor) (string, error) {
	encoded, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	result := base64.RawURLEncoding.EncodeToString(encoded)
	if len(result) > workspaceMemberListCursorBytes {
		return "", errWorkspaceMemberListCursorInvalid
	}
	return result, nil
}

// decodeWorkspaceMemberWindowCursor reads where a window ended; one made for
// another reader, workspace, order or words is refused, as it says where in
// them it stands; how many follow is the read's to say.
func decodeWorkspaceMemberWindowCursor(
	raw, principalID, workspaceID string, query workspaceMemberListQuery,
) (*organizationSettingsMemberPlace, error) {
	if raw == "" {
		return nil, nil
	}
	if len(raw) > workspaceMemberListCursorBytes {
		return nil, refuseWorkspaceMemberListCursor()
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, refuseWorkspaceMemberListCursor()
	}
	cursor := workspaceMemberWindowCursor{}
	order := query.Order.places()
	if json.Unmarshal(decoded, &cursor) != nil || cursor.Version != workspaceMemberWindowCursorVersion ||
		cursor.PrincipalID != principalID || cursor.WorkspaceID != workspaceID ||
		cursor.UserID == "" || len(cursor.UserID) > maxWorkspacePermissionIdentifierLength {
		return nil, refuseWorkspaceMemberListCursor()
	}
	if cursor.Sort != order.Sort || cursor.Order != order.orderWord() || cursor.Locale != order.Locale ||
		cursor.Query != order.Query || cursor.Roles != query.Order.Roles {
		return nil, refuse(errWorkspaceMemberListCursorInvalid, "cursor goes on with the sort, order, locale, q and roles it was given with")
	}
	key, err := base64.RawURLEncoding.DecodeString(cursor.Key)
	if err != nil {
		return nil, refuseWorkspaceMemberListCursor()
	}
	return &organizationSettingsMemberPlace{
		rank: cursor.Rank, name: peopleNameKey{group: cursor.Group, key: key}, userID: cursor.UserID,
	}, nil
}
