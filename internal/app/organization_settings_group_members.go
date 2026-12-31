package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// organizationSettingsGroupSearchRows is how many of a group's members a
// search reads at a time while it gathers a window of those it keeps.
const organizationSettingsGroupSearchRows = 200

// organizationSettingsGroupSource is where a group's members are read from:
// a settings group lists memberships; a company group, the accounts of the
// organization's members on the list it has in use (sso_connections.go).
type organizationSettingsGroupSource struct {
	app    core.App
	group  storedOrganizationSettingsGroup
	params dbx.Params
	from   string
	where  string
	// tie orders the members who went in at the same time: by membership,
	// which a settings group's link names itself.
	tie string
	// reader finds the reader's own link by its key.
	reader string
}

func organizationSettingsGroupMembersOf(
	app core.App, organizationID string, group storedOrganizationSettingsGroup,
) (organizationSettingsGroupSource, error) {
	source := organizationSettingsGroupSource{
		app: app, group: group, params: dbx.Params{"organizationId": organizationID, "groupId": group.ID},
		from: `FROM {{leafen_organization_group_members}} [[link]]
			JOIN {{leafen_organization_groups}} [[group]] ON [[group]].[[id]]=[[link]].[[group_id]]
				AND [[group]].[[organization_id]]={:organizationId}
			JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[id]]=[[link]].[[organization_member_id]]`,
		where: `WHERE [[link]].[[group_id]]={:groupId}`,
		tie:   `[[link]].[[organization_member_id]]`,
		reader: `[[link]].[[organization_member_id]] IN (SELECT [[id]] FROM {{leafen_organization_memberships}}
			WHERE [[organization]]={:organizationId} AND [[user]]={:reader})`,
	}
	if group.ManagedBy != organizationSettingsGroupAuthoritySCIM {
		return source, nil
	}
	generation := -1
	if err := app.DB().NewQuery(`SELECT [[active_generation]] FROM {{leafen_company_groups}}
		WHERE [[id]]={:groupId} AND [[deleted_at]]=0`).Bind(source.params).Row(&generation); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return organizationSettingsGroupSource{}, err
	}
	source.params["generation"] = generation
	source.from = `FROM {{leafen_company_group_members}} [[link]]
			JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[organization]]={:organizationId}
				AND [[membership]].[[user]]=[[link]].[[user_id]]`
	source.where = `WHERE [[link]].[[group_id]]={:groupId} AND [[link]].[[generation]]={:generation} AND ` + companyGroupMemberKeptSQL("[[link]]")
	source.tie = `[[membership]].[[id]]`
	source.reader = `[[link]].[[user_id]]={:reader}`
	return source, nil
}

func (source organizationSettingsGroupSource) with(more dbx.Params) dbx.Params {
	params := dbx.Params{}
	for key, value := range source.params {
		params[key] = value
	}
	for key, value := range more {
		params[key] = value
	}
	return params
}

func (source organizationSettingsGroupSource) count() (int, error) {
	count := 0
	err := source.app.DB().NewQuery(`SELECT COUNT(*) ` + source.from + ` ` + source.where).Bind(source.with(nil)).Row(&count)
	return count, err
}

// rows reads up to limit of its members that meet condition, in the order
// they went in. The links are read in that order from their index (963), so
// a read stops at its limit.
func (source organizationSettingsGroupSource) rows(
	condition string, params dbx.Params, limit int,
) ([]storedOrganizationSettingsGroupMember, error) {
	rows := []storedOrganizationSettingsGroupMember{}
	err := source.app.DB().NewQuery(`SELECT [[link]].[[group_id]], '` + source.group.ManagedBy + `' AS [[managed_by]],
			[[membership]].[[id]], [[membership]].[[id]] AS [[organization_member_id]],
			[[membership]].[[user]] AS [[user_id]], [[user]].[[name]] AS [[display_name]],
			[[user]].[[email]], [[membership]].[[role]], [[membership]].[[status]], [[link]].[[created_at]] AS [[added_at]]
			` + source.from + `
			JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user]]
			` + source.where + ` AND ` + condition + `
			ORDER BY [[link]].[[created_at]], ` + source.tie + ` LIMIT {:limit}`).
		Bind(source.with(dbx.Params{"limit": limit})).Bind(params).All(&rows)
	return rows, err
}

// window is a window of size of the group's members in the order they went in, as a
// workspace group's are, with the reader first on the first one; a window
// goes on from the last one's time and membership (after,
// organizationSettingsMemberCursor) and says where the next starts (nil
// at the end). With a query it keeps those whose name or email holds it,
// reading on until it has a window of them or the group ends.
func (source organizationSettingsGroupSource) window(
	readerID, after, query string, size int,
) ([]organizationSettingsGroupMember, *string, error) {
	wanted := strings.ToLower(strings.TrimSpace(query))
	holds := func(row storedOrganizationSettingsGroupMember) bool {
		return wanted == "" || strings.Contains(strings.ToLower(row.DisplayName+" "+row.Email), wanted)
	}
	kept := []storedOrganizationSettingsGroupMember{}
	params := dbx.Params{"reader": readerID}
	others := `1=1`
	if readerID != "" {
		others = `[[membership]].[[user]]<>{:reader}`
		if after == "" {
			reader, err := source.rows(source.reader, params, 1)
			if err != nil {
				return nil, nil, err
			}
			for _, row := range reader {
				if holds(row) {
					kept = append(kept, row)
				}
			}
		}
	}
	first, read := len(kept), size+1
	if wanted != "" {
		read = max(read, organizationSettingsGroupSearchRows)
	}
	params["afterAt"], params["afterId"] = readOrganizationSettingsMemberCursor(after)
	for {
		rows, err := source.rows(others+` AND [[link]].[[created_at]]>={:afterAt}
			AND ([[link]].[[created_at]]>{:afterAt} OR `+source.tie+`>{:afterId})`, params, read)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			if len(kept)-first > size {
				break
			}
			if holds(row) {
				kept = append(kept, row)
			}
		}
		if len(kept)-first > size || len(rows) < read {
			break
		}
		last := rows[len(rows)-1]
		params["afterAt"], params["afterId"] = last.AddedAt, last.ID
	}
	var next *string
	if len(kept)-first > size {
		kept = kept[:first+size]
		last := kept[len(kept)-1]
		cursor := organizationSettingsMemberCursor(last.AddedAt, last.ID)
		next = &cursor
	}
	return organizationSettingsGroupMembersFrom(kept), next, nil
}

func organizationSettingsGroupMembersFrom(rows []storedOrganizationSettingsGroupMember) []organizationSettingsGroupMember {
	members := make([]organizationSettingsGroupMember, 0, len(rows))
	for _, row := range rows {
		members = append(members, organizationSettingsGroupMember{
			ID: row.ID, OrganizationMemberID: row.OrganizationMemberID,
			UserID: row.UserID, DisplayName: row.DisplayName, Email: row.Email,
			Role: row.Role, Status: row.Status,
		})
	}
	return members
}

// organizationSettingsMemberCursor is where a group's next window of members
// starts: after the one added at that time with that membership.
func organizationSettingsMemberCursor(addedAt int64, membershipID string) string {
	return strconv.FormatInt(addedAt, 10) + ":" + membershipID
}

// readOrganizationSettingsMemberCursor reads organizationSettingsMemberCursor;
// none starts from the first member.
func readOrganizationSettingsMemberCursor(cursor string) (int64, string) {
	addedAt, id, ok := parseOrganizationSettingsMemberCursor(cursor)
	if !ok {
		return -1, ""
	}
	return addedAt, id
}

func parseOrganizationSettingsMemberCursor(cursor string) (int64, string, bool) {
	at, id, found := strings.Cut(cursor, ":")
	addedAt, err := strconv.ParseInt(at, 10, 64)
	if !found || err != nil || addedAt < 0 || id == "" || len(id) > 255 {
		return 0, "", false
	}
	return addedAt, id, true
}

var errOrganizationSettingsGroupUnknown = errors.Join(
	organizationSettingsRefused("groupId names no group of this organization; its settings list the groups"), sql.ErrNoRows)

// readOrganizationSettingsGroup is a group of the organization as its
// settings list it: a settings group, else a company group one of its
// members is on.
func readOrganizationSettingsGroup(app core.App, organizationID, groupID string) (storedOrganizationSettingsGroup, error) {
	row := storedOrganizationSettingsGroup{}
	err := app.DB().NewQuery(`
		SELECT * FROM (
			SELECT [[id]], [[name]], 'manual' AS [[managed_by]], [[created_at]], [[updated_at]]
			FROM {{leafen_organization_groups}} WHERE [[organization_id]]={:organizationId} AND [[id]]={:groupId}
			UNION ALL
			SELECT [[company]].[[id]], ` + companyGroupCalledInOrganizationSQL("[[company]]", "{:organizationId}") + ` AS [[name]], 'scim' AS [[managed_by]],
				[[company]].[[created_at]], [[company]].[[updated_at]]
			FROM {{leafen_company_groups}} [[company]]
			WHERE [[company]].[[id]]={:groupId} AND [[company]].[[deleted_at]]=0
				AND ` + organizationCompanyGroupSQL("[[company]].[[id]]", "{:organizationId}") + `
		) ORDER BY [[managed_by]] LIMIT 1`).Bind(dbx.Params{
		"organizationId": organizationID, "groupId": groupID,
	}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return row, errOrganizationSettingsGroupUnknown
	}
	return row, err
}

// organizationSettingsGroupRequest is what a read of one group names: the
// organization, the group and the words a member's name or email holds.
func organizationSettingsGroupRequest(event *core.RequestEvent) (string, string, string, error) {
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	groupID := strings.TrimSpace(event.Request.PathValue("groupId"))
	query := strings.TrimSpace(event.Request.URL.Query().Get("q"))
	if organizationID == "" || utf8.RuneCountInString(organizationID) > organizationIdentifierMaxRunes ||
		groupID == "" || utf8.RuneCountInString(groupID) > organizationIdentifierMaxRunes {
		return "", "", "", organizationSettingsRefused("the address names the organization and one of its groups, as its settings list them")
	}
	if utf8.RuneCountInString(query) > organizationPeopleQueryRunes {
		return "", "", "", organizationSettingsRefused("q is at most %d characters", organizationPeopleQueryRunes)
	}
	return organizationID, groupID, query, nil
}

// readOrganizationSettingsGroupMembers is a window of a group's members, as
// its window in the settings scrolls or searches: the settings carry each
// group's first window, and this reads on from its nextCursor, limit at a time.
func readOrganizationSettingsGroupMembers(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID, groupID, query, err := organizationSettingsGroupRequest(event)
	after := strings.TrimSpace(event.Request.URL.Query().Get("cursor"))
	if err == nil && after != "" {
		if _, _, valid := parseOrganizationSettingsMemberCursor(after); !valid {
			err = errors.New(errorCodeOrganizationSettingsCursorInvalid)
		}
	}
	limit := 0
	if err == nil {
		limit, err = organizationSettingsMembersLimit(event)
	}
	if err != nil {
		return organizationSettingsError(event, err, "group-members-validate")
	}
	response := organizationSettingsGroupMembersResponse{
		OrganizationID: organizationID, GroupID: groupID, Query: query,
	}
	err = runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		if _, err := authorizeOrganization(txApp, user.Id, organizationID, permissionOrganizationPeopleAdmin); err != nil {
			return err
		}
		group, err := readOrganizationSettingsGroup(txApp, organizationID, groupID)
		if err != nil {
			return err
		}
		source, err := organizationSettingsGroupMembersOf(txApp, organizationID, group)
		if err != nil {
			return err
		}
		response.ManagedBy = group.ManagedBy
		response.Members, response.NextCursor, err = source.window(user.Id, after, query, limit)
		response.HasMore = response.NextCursor != nil
		return err
	})
	if err != nil {
		return organizationSettingsError(event, err, "group-members")
	}
	return event.JSON(http.StatusOK, response)
}

// readOrganizationSettingsGroupCandidates finds the organization's members a
// settings group doesn't have whose name or email holds q, in the order its
// settings list them (by account, organization_settings_snapshot.go) — whom
// its "멤버 추가" offers, the group's members being read a window at a time.
// The accounts exclude names (by commas) are left out: those already picked
// in the window, so however many are picked, limit more are offered.
func readOrganizationSettingsGroupCandidates(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID, groupID, query, err := organizationSettingsGroupRequest(event)
	limit := 0
	if err == nil {
		if limit, err = organizationPeopleLimit(event.Request.URL.Query().Get("limit")); err != nil {
			err = organizationSettingsRefused("limit is 1–%d", organizationPeopleMaxResults)
		}
	}
	var excluded map[string]bool
	if err == nil {
		excluded, err = organizationSettingsExcluded(event.Request.URL.Query().Get("exclude"))
	}
	if err != nil {
		return organizationSettingsError(event, err, "group-candidates-validate")
	}
	response := organizationSettingsGroupCandidatesResponse{
		OrganizationID: organizationID, GroupID: groupID, Query: query, Limit: limit,
	}
	err = runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		if _, err := authorizeOrganization(txApp, user.Id, organizationID, permissionOrganizationPeopleAdmin); err != nil {
			return err
		}
		group, err := readOrganizationSettingsGroup(txApp, organizationID, groupID)
		if err != nil {
			return err
		}
		if group.ManagedBy != organizationSettingsGroupAuthorityManual {
			return organizationSettingsRefused("the identity provider keeps this group's members; a group made in the settings takes members here")
		}
		response.People, err = organizationSettingsGroupCandidates(txApp, organizationID, groupID, query, limit, excluded)
		return err
	})
	if err != nil {
		return organizationSettingsError(event, err, "group-candidates")
	}
	return event.JSON(http.StatusOK, response)
}

// organizationSettingsExcluded reads exclude: account ids by commas, as
// many as a window that adds members picks at most.
func organizationSettingsExcluded(value string) (map[string]bool, error) {
	excluded := map[string]bool{}
	if strings.TrimSpace(value) == "" {
		return excluded, nil
	}
	ids := strings.Split(value, ",")
	if len(ids) > organizationSettingsGroupCandidatesExcludeMost {
		return nil, organizationSettingsRefused("exclude names at most %d accounts", organizationSettingsGroupCandidatesExcludeMost)
	}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || utf8.RuneCountInString(id) > organizationIdentifierMaxRunes {
			return nil, organizationSettingsRefused("exclude names accounts by their ids, with commas between them")
		}
		excluded[id] = true
	}
	return excluded, nil
}

func organizationSettingsGroupCandidates(
	app core.App, organizationID, groupID, query string, limit int, excluded map[string]bool,
) ([]organizationSettingsGroupMember, error) {
	wanted := strings.ToLower(strings.TrimSpace(query))
	kept := []storedOrganizationSettingsGroupMember{}
	after := ""
	for {
		rows := []storedOrganizationSettingsGroupMember{}
		err := app.DB().NewQuery(`SELECT [[membership]].[[id]], [[membership]].[[id]] AS [[organization_member_id]],
				[[membership]].[[user]] AS [[user_id]], [[user]].[[name]] AS [[display_name]], [[user]].[[email]],
				[[membership]].[[role]], [[membership]].[[status]]
			FROM {{leafen_organization_memberships}} [[membership]]
			JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user]]
			WHERE [[membership]].[[organization]]={:organizationId} AND [[membership]].[[user]]>{:afterUser}
				AND NOT ` + integrationAccountSQL("[[membership]].[[user]]") + `
				AND NOT EXISTS (SELECT 1 FROM {{leafen_organization_group_members}} [[link]]
					WHERE [[link]].[[group_id]]={:groupId} AND [[link]].[[organization_member_id]]=[[membership]].[[id]])
			ORDER BY [[membership]].[[user]] LIMIT {:limit}`).Bind(dbx.Params{
			"organizationId": organizationID, "groupId": groupID, "afterUser": after,
			"limit": organizationSettingsGroupSearchRows,
		}).All(&rows)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if len(kept) < limit && !excluded[row.UserID] && (wanted == "" ||
				strings.Contains(strings.ToLower(row.DisplayName+" "+row.Email), wanted)) {
				kept = append(kept, row)
			}
		}
		if len(kept) >= limit || len(rows) < organizationSettingsGroupSearchRows {
			return organizationSettingsGroupMembersFrom(kept), nil
		}
		after = rows[len(rows)-1].UserID
	}
}
