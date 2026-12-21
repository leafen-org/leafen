package app

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// organizationSettingsLocaleBytes is the longest language tag a members read
// takes (BCP 47's longest are far shorter).
const organizationSettingsLocaleBytes = 35

// The organization's members in its settings come a window at a time, in the
// order the members table shows them: by name in the reader's language,
// A to Z at first, or by role with the owner first and then by name; the
// table asks for another order or words to find, and reads the next window
// as its end comes into view (2026-12-12: the settings read and drew all
// of them, 10,000 rows, before their controls let go).

// organizationSettingsMemberOrder is the order and words a members read asks for.
type organizationSettingsMemberOrder struct {
	Sort       string
	Descending bool
	Locale     string
	Query      string
}

// storedOrganizationSettingsMemberName is what a member is ordered and found by.
type storedOrganizationSettingsMemberName struct {
	ID          string `db:"id"`
	UserID      string `db:"user_id"`
	DisplayName string `db:"display_name"`
	Email       string `db:"email"`
	Role        string `db:"role"`
	Status      string `db:"status"`
}

// organizationSettingsMembersRead is the window a members read asks for.
type organizationSettingsMembersRead struct {
	Order organizationSettingsMemberOrder
	// After is the place the last window ended at; nil starts from the first.
	After *organizationSettingsMemberPlace
	Size  int
	// AdminRole keeps those this admin role can be given to, who don't hold
	// it yet, and Excluded leaves out accounts: whom its "멤버 추가" offers.
	AdminRole string
	Excluded  map[string]bool
}

// organizationSettingsMemberPlace is where a member stands in an order.
type organizationSettingsMemberPlace struct {
	rank   int
	name   peopleNameKey
	userID string
	id     string
}

// organizationSettingsMembersCursor says where a window ended, and for which
// order and words, so the next goes on from there however the members
// changed meanwhile.
type organizationSettingsMembersCursor struct {
	Version int    `json:"v"`
	Sort    string `json:"sort"`
	Order   string `json:"order"`
	Locale  string `json:"locale,omitempty"`
	Query   string `json:"q,omitempty"`
	Rank    int    `json:"rank"`
	Group   int    `json:"group"`
	Key     string `json:"key"`
	UserID  string `json:"userId"`
}

// organizationSettingsRoleRank is a role's place in an order by role: the
// roles as the organization lists them, the owner first.
var organizationSettingsRoleRank = map[string]int{
	organizationRoleOwner: 0, organizationRoleAdmin: 1, organizationRoleSecurityAdmin: 2,
	organizationRoleBillingAdmin: 3, organizationRoleMember: 4, organizationRoleGuest: 5,
}

func (order organizationSettingsMemberOrder) orderWord() string {
	if order.Descending {
		return organizationSettingsMemberOrderDescending
	}
	return organizationSettingsMemberOrderAscending
}

// compare orders two members as the table does: by name, or by role then by
// name; turned around, a role order turns the roles around and keeps names
// A to Z within each. Equal names keep the order of their accounts.
func (order organizationSettingsMemberOrder) compare(left, right organizationSettingsMemberPlace) int {
	byName := comparePeopleNameKeys(left.name, right.name)
	if byName == 0 {
		byName = strings.Compare(left.userID, right.userID)
	}
	if order.Sort == organizationSettingsMemberSortRole {
		if byRank := cmp.Compare(left.rank, right.rank); byRank != 0 {
			if order.Descending {
				return -byRank
			}
			return byRank
		}
		return byName
	}
	if order.Descending {
		return -byName
	}
	return byName
}

// organizationSettingsMemberLabel is what a member is ordered by: their name,
// else their email, else their account, as the table names them.
func organizationSettingsMemberLabel(row storedOrganizationSettingsMemberName) string {
	switch {
	case row.DisplayName != "":
		return row.DisplayName
	case row.Email != "":
		return row.Email
	}
	return row.UserID
}

// takes says whether the read lists a member, its words aside.
func (read organizationSettingsMembersRead) takes(
	app core.App, authorization organizationAuthorization,
) (func(storedOrganizationSettingsMemberName) bool, error) {
	if read.AdminRole == "" {
		return func(row storedOrganizationSettingsMemberName) bool { return !read.Excluded[row.UserID] }, nil
	}
	held, err := loadOrganizationMembersAdminRoles(app, authorization.OrganizationID)
	if err != nil {
		return nil, err
	}
	// Those who hold the role by a group may be given it themselves too.
	return func(row storedOrganizationSettingsMemberName) bool {
		member := organizationSettingsMember{
			UserID: row.UserID, Role: row.Role, Status: row.Status,
			AdminRoles: effectiveOrganizationAdminRoles(row.Role, held[row.UserID].Given),
		}
		applyOrganizationSettingsMemberCapabilities(&member, authorization)
		return !read.Excluded[row.UserID] && member.CanManageAdminRoles && !slices.Contains(member.AdminRoles, read.AdminRole)
	}, nil
}

// organizationSettingsMembersWindow is a window of the organization's
// members in order, those the read takes and whose name or email holds its
// query where there is one, with how many answer and where the next window
// starts (nil at the end). Each read orders the names of all of them, which
// only the reader's language can, and reads the rest of what the window
// shows for its own members only.
func organizationSettingsMembersWindow(
	app core.App, authorization organizationAuthorization, read organizationSettingsMembersRead,
) ([]organizationSettingsMember, int, *string, error) {
	order := read.Order
	takes, err := read.takes(app, authorization)
	if err != nil {
		return nil, 0, nil, err
	}
	rows := []storedOrganizationSettingsMemberName{}
	if err := app.DB().NewQuery(`SELECT [[membership]].[[id]], [[membership]].[[user]] AS [[user_id]],
			[[user]].[[name]] AS [[display_name]], [[user]].[[email]], [[membership]].[[role]], [[membership]].[[status]]
		FROM {{leafen_organization_memberships}} [[membership]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user]]
		WHERE [[membership]].[[organization]]={:organizationId}
			AND NOT ` + integrationAccountSQL("[[membership]].[[user]]")).Bind(dbx.Params{
		"organizationId": authorization.OrganizationID,
	}).All(&rows); err != nil {
		return nil, 0, nil, err
	}
	wanted := strings.ToLower(strings.TrimSpace(order.Query))
	names := newPeopleNameOrder(order.Locale)
	places := make([]organizationSettingsMemberPlace, 0, len(rows))
	for _, row := range rows {
		if wanted != "" && !strings.Contains(strings.ToLower(row.DisplayName), wanted) &&
			!strings.Contains(strings.ToLower(row.Email), wanted) || !takes(row) {
			continue
		}
		rank, known := organizationSettingsRoleRank[row.Role]
		if !known {
			rank = len(organizationSettingsRoleRank)
		}
		places = append(places, organizationSettingsMemberPlace{
			rank: rank, name: names.key(organizationSettingsMemberLabel(row)), userID: row.UserID, id: row.ID,
		})
	}
	slices.SortFunc(places, order.compare)
	start := 0
	if read.After != nil {
		start, _ = slices.BinarySearchFunc(places, *read.After, order.compare)
		for start < len(places) && order.compare(places[start], *read.After) <= 0 {
			start++
		}
	}
	end := min(start+read.Size, len(places))
	ids := make([]string, 0, end-start)
	for _, place := range places[start:end] {
		ids = append(ids, place.id)
	}
	members, err := loadOrganizationSettingsMembersByIDs(app, authorization, ids)
	if err != nil {
		return nil, 0, nil, err
	}
	var next *string
	if end < len(places) && end > start {
		cursor, err := encodeOrganizationSettingsMembersCursor(order, places[end-1])
		if err != nil {
			return nil, 0, nil, err
		}
		next = &cursor
	}
	return members, len(places), next, nil
}

func encodeOrganizationSettingsMembersCursor(
	order organizationSettingsMemberOrder, place organizationSettingsMemberPlace,
) (string, error) {
	encoded, err := json.Marshal(organizationSettingsMembersCursor{
		Version: organizationSettingsCursorVersion, Sort: order.Sort, Order: order.orderWord(),
		Locale: order.Locale, Query: order.Query, Rank: place.rank, Group: place.name.group,
		Key: base64.RawURLEncoding.EncodeToString(place.name.key), UserID: place.userID,
	})
	if err != nil {
		return "", err
	}
	result := base64.RawURLEncoding.EncodeToString(encoded)
	if len(result) > organizationSettingsCursorBytes {
		return "", errors.New(errorCodeOrganizationSettingsCursorInvalid)
	}
	return result, nil
}

// decodeOrganizationSettingsMembersCursor reads where a window ended; one
// made for another order or other words is refused.
func decodeOrganizationSettingsMembersCursor(
	raw string, order organizationSettingsMemberOrder,
) (*organizationSettingsMemberPlace, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	invalid := errors.New(errorCodeOrganizationSettingsCursorInvalid)
	if len(raw) > organizationSettingsCursorBytes {
		return nil, invalid
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, invalid
	}
	cursor := organizationSettingsMembersCursor{}
	if json.Unmarshal(data, &cursor) != nil || cursor.Version != organizationSettingsCursorVersion ||
		cursor.Sort != order.Sort || cursor.Order != order.orderWord() || cursor.Locale != order.Locale ||
		cursor.Query != order.Query || cursor.UserID == "" || len(cursor.UserID) > 255 {
		return nil, invalid
	}
	key, err := base64.RawURLEncoding.DecodeString(cursor.Key)
	if err != nil {
		return nil, invalid
	}
	return &organizationSettingsMemberPlace{
		rank: cursor.Rank, name: peopleNameKey{group: cursor.Group, key: key}, userID: cursor.UserID,
	}, nil
}

// organizationSettingsMemberOrderOf reads the order and words a request
// asks for: sort (user, the default, or role), order (asc, the default, or
// desc), locale (the reader's language) and q.
func organizationSettingsMemberOrderOf(event *core.RequestEvent) (organizationSettingsMemberOrder, error) {
	values := event.Request.URL.Query()
	order := organizationSettingsMemberOrder{
		Sort: strings.TrimSpace(values.Get("sort")), Locale: strings.TrimSpace(values.Get("locale")),
		Query: strings.TrimSpace(values.Get("q")),
	}
	if order.Sort == "" {
		order.Sort = organizationSettingsMemberSortUser
	}
	if order.Sort != organizationSettingsMemberSortUser && order.Sort != organizationSettingsMemberSortRole {
		return order, organizationSettingsRefused("sort is %s or %s", organizationSettingsMemberSortUser, organizationSettingsMemberSortRole)
	}
	switch strings.TrimSpace(values.Get("order")) {
	case "", organizationSettingsMemberOrderAscending:
	case organizationSettingsMemberOrderDescending:
		order.Descending = true
	default:
		return order, organizationSettingsRefused("order is %s or %s", organizationSettingsMemberOrderAscending, organizationSettingsMemberOrderDescending)
	}
	if len(order.Locale) > organizationSettingsLocaleBytes {
		return order, organizationSettingsRefused("locale is a language tag, such as en or ko")
	}
	if utf8.RuneCountInString(order.Query) > organizationPeopleQueryRunes {
		return order, organizationSettingsRefused("q is at most %d characters", organizationPeopleQueryRunes)
	}
	return order, nil
}

// organizationSettingsMembersLimit is how many members a read of the
// organization's or a group's asks for: a window's unless limit says, up to
// organizationSettingsMembersReadMost. A list scrolled down reads again in
// one request what it had read window after window, as each of those orders
// every member to find its own (2026-12-13: fifty reads, some fourteen
// seconds, before a role changed 3,000 members down showed).
func organizationSettingsMembersLimit(event *core.RequestEvent) (int, error) {
	value := strings.TrimSpace(event.Request.URL.Query().Get("limit"))
	if value == "" {
		return organizationSettingsMemberPageSize, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit < 1 || limit > organizationSettingsMembersReadMost {
		return 0, organizationSettingsRefused("limit is 1–%d", organizationSettingsMembersReadMost)
	}
	return limit, nil
}

// readOrganizationSettingsMembers is a window of the organization's members
// as its settings list them: the settings carry the first, by name, and
// this reads on from its cursor, in another order, or those words find,
// limit at a time; with adminRole, those the role can be given to, less the
// accounts exclude names.
func readOrganizationSettingsMembers(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	order, err := organizationSettingsMemberOrderOf(event)
	if err == nil && (organizationID == "" || utf8.RuneCountInString(organizationID) > organizationIdentifierMaxRunes) {
		err = organizationSettingsRefused("the address names the organization, as its settings do")
	}
	read := organizationSettingsMembersRead{Order: order, AdminRole: strings.TrimSpace(event.Request.URL.Query().Get("adminRole"))}
	if err == nil && read.AdminRole != "" && !validOrganizationAdminRole(read.AdminRole) {
		err = organizationSettingsRefused("adminRole is the admin role to find members for, as the settings name it")
	}
	if err == nil {
		read.Excluded, err = organizationSettingsExcluded(event.Request.URL.Query().Get("exclude"))
	}
	if err == nil {
		read.After, err = decodeOrganizationSettingsMembersCursor(event.Request.URL.Query().Get("cursor"), order)
	}
	if err == nil {
		read.Size, err = organizationSettingsMembersLimit(event)
	}
	if err != nil {
		return organizationSettingsError(event, err, "members-validate")
	}
	response := organizationSettingsMembersResponse{
		OrganizationID: organizationID, Sort: order.Sort, Order: order.orderWord(), Query: order.Query,
	}
	err = runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		authorization, err := authorizeOrganization(txApp, user.Id, organizationID, permissionOrganizationPeopleAdmin)
		if err != nil {
			return err
		}
		response.Members, response.MemberCount, response.NextCursor, err =
			organizationSettingsMembersWindow(txApp, authorization, read)
		response.HasMore = response.NextCursor != nil
		return err
	})
	if err != nil {
		return organizationSettingsError(event, err, "members")
	}
	return event.JSON(http.StatusOK, response)
}
