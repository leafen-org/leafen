package app

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	organizationSettingsGroupAuthorityManual = "manual"
	organizationSettingsGroupAuthoritySCIM   = "scim"
)

type storedOrganizationSettingsGroup struct {
	ID        string `db:"id"`
	Name      string `db:"name"`
	ManagedBy string `db:"managed_by"`
	CreatedAt int64  `db:"created_at"`
	UpdatedAt int64  `db:"updated_at"`
}

type storedOrganizationSettingsGroupMember struct {
	GroupID              string `db:"group_id"`
	ManagedBy            string `db:"managed_by"`
	ID                   string `db:"id"`
	OrganizationMemberID string `db:"organization_member_id"`
	UserID               string `db:"user_id"`
	DisplayName          string `db:"display_name"`
	Email                string `db:"email"`
	Role                 string `db:"role"`
	Status               string `db:"status"`
	// AddedAt is when the person went into the group, which lists them so.
	AddedAt int64 `db:"added_at"`
}

func loadOrganizationSettingsGroups(
	app core.App, organizationID, afterManagedBy, afterID, memberAfter string,
) ([]organizationSettingsGroup, string, string, string, bool, error) {
	// A page carries up to a window of groups, each with its first members;
	// a group with more members than a page holds ends the page and goes on
	// from where its members stopped (2026-11-06: one group a page took a
	// read per group each time the settings opened).
	rows := []storedOrganizationSettingsGroup{}
	condition := `[[managed_by]]>{:afterManagedBy}
		OR ([[managed_by]]={:afterManagedBy} AND [[id]]>{:afterId})`
	if memberAfter != "" {
		condition = `[[managed_by]]>{:afterManagedBy}
			OR ([[managed_by]]={:afterManagedBy} AND [[id]]>={:afterId})`
	}
	err := app.DB().NewQuery(`
		SELECT * FROM (
			SELECT [[id]], [[name]], 'manual' AS [[managed_by]], [[created_at]], [[updated_at]]
			FROM {{leafen_organization_groups}} WHERE [[organization_id]]={:organizationId}
			UNION ALL
			SELECT [[company]].[[id]], [[company]].[[display_name]] AS [[name]], 'scim' AS [[managed_by]],
				[[company]].[[created_at]], [[company]].[[updated_at]]
			FROM {{leafen_company_groups}} [[company]]
			WHERE [[company]].[[deleted_at]]=0 AND ` + organizationCompanyGroupSQL("[[company]].[[id]]", "{:organizationId}") + `
		) WHERE ` + condition + `
		ORDER BY [[managed_by]], [[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"organizationId": organizationID, "afterManagedBy": afterManagedBy,
		"afterId": afterID, "limit": organizationSettingsGroupPageSize + 1,
	}).All(&rows)
	if err != nil {
		return nil, "", "", "", false, err
	}
	// The group whose members were going on is gone: the next one starts fresh.
	if memberAfter != "" && (len(rows) == 0 || rows[0].ManagedBy != afterManagedBy || rows[0].ID != afterID) {
		memberAfter = ""
	}
	groups := make([]organizationSettingsGroup, 0, len(rows))
	for index, row := range rows {
		if index == organizationSettingsGroupPageSize {
			last := rows[index-1]
			return groups, last.ManagedBy, last.ID, "", false, nil
		}
		group, nextMember, membersDone, err := organizationSettingsGroupPage(
			app, organizationID, row, memberAfter,
		)
		if err != nil {
			return nil, "", "", "", false, err
		}
		memberAfter = ""
		groups = append(groups, group)
		if !membersDone {
			return groups, row.ManagedBy, row.ID, nextMember, false, nil
		}
	}
	return groups, "", "", "", true, nil
}

func organizationSettingsGroupPage(
	app core.App, organizationID string, group storedOrganizationSettingsGroup, memberAfter string,
) (organizationSettingsGroup, string, bool, error) {
	// A settings group lists memberships; a company group, the accounts
	// of the organization's members on its list (sso_connections.go).
	from := `FROM {{leafen_organization_group_members}} [[link]]
			JOIN {{leafen_organization_groups}} [[group]] ON [[group]].[[id]]=[[link]].[[group_id]]
			JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[id]]=[[link]].[[organization_member_id]]`
	where := `WHERE [[group]].[[organization_id]]={:organizationId} AND [[group]].[[id]]={:groupId}`
	if group.ManagedBy == organizationSettingsGroupAuthoritySCIM {
		from = `FROM {{leafen_company_group_members}} [[link]]
			JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]]=[[link]].[[group_id]]
				AND [[link]].[[generation]]=[[group]].[[active_generation]] AND [[group]].[[deleted_at]]=0
			JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[organization]]={:organizationId}
				AND [[membership]].[[user]]=[[link]].[[user_id]]`
		where = `WHERE [[group]].[[id]]={:groupId}`
	}
	// Its members in the order they went in, as a workspace group's are
	// (the window puts the reader first); a page goes on from the last one's
	// time and membership (organizationSettingsMemberCursor).
	afterAt, afterID := readOrganizationSettingsMemberCursor(memberAfter)
	rows := []storedOrganizationSettingsGroupMember{}
	query := `SELECT [[link]].[[group_id]], '` + group.ManagedBy + `' AS [[managed_by]],
			[[membership]].[[id]], [[membership]].[[id]] AS [[organization_member_id]],
			[[membership]].[[user]] AS [[user_id]], [[user]].[[name]] AS [[display_name]],
			[[user]].[[email]], [[membership]].[[role]], [[membership]].[[status]], [[link]].[[created_at]] AS [[added_at]]
			` + from + `
			JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user]]
			` + where + `
				AND ([[link]].[[created_at]]>{:afterAt} OR ([[link]].[[created_at]]={:afterAt} AND [[membership]].[[id]]>{:afterId}))
			ORDER BY [[link]].[[created_at]], [[membership]].[[id]] LIMIT {:limit}`
	if err := app.DB().NewQuery(query).Bind(dbx.Params{
		"organizationId": organizationID, "groupId": group.ID,
		"afterAt": afterAt, "afterId": afterID, "limit": organizationSettingsMemberPageSize + 1,
	}).All(&rows); err != nil {
		return organizationSettingsGroup{}, "", false, err
	}
	hasMore := len(rows) > organizationSettingsMemberPageSize
	if hasMore {
		rows = rows[:organizationSettingsMemberPageSize]
	}
	members := make([]organizationSettingsGroupMember, 0, len(rows))
	for _, row := range rows {
		members = append(members, organizationSettingsGroupMember{
			ID: row.ID, OrganizationMemberID: row.OrganizationMemberID,
			UserID: row.UserID, DisplayName: row.DisplayName, Email: row.Email,
			Role: row.Role, Status: row.Status,
		})
	}
	var memberCount int
	countQuery := `SELECT COUNT(*) ` + from + ` ` + where
	if err := app.DB().NewQuery(countQuery).Bind(dbx.Params{
		"organizationId": organizationID, "groupId": group.ID,
	}).Row(&memberCount); err != nil {
		return organizationSettingsGroup{}, "", false, err
	}
	response := organizationSettingsGroup{
		ID: group.ID, Name: group.Name, ManagedBy: group.ManagedBy, Members: members,
		MemberCount: memberCount, MembersHasMore: hasMore,
		CreatedAt: organizationSettingsTime(group.CreatedAt), UpdatedAt: organizationSettingsTime(group.UpdatedAt),
	}
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		return response, organizationSettingsMemberCursor(last.AddedAt, last.ID), false, nil
	}
	return response, "", true, nil
}

// organizationSettingsMemberCursor is where a group's next page of members
// starts: after the one added at that time with that membership.
func organizationSettingsMemberCursor(addedAt int64, membershipID string) string {
	return strconv.FormatInt(addedAt, 10) + ":" + membershipID
}

// readOrganizationSettingsMemberCursor reads organizationSettingsMemberCursor;
// none, or one it can't read, starts from the first member.
func readOrganizationSettingsMemberCursor(cursor string) (int64, string) {
	at, id, found := strings.Cut(cursor, ":")
	addedAt, err := strconv.ParseInt(at, 10, 64)
	if !found || err != nil {
		return -1, ""
	}
	return addedAt, id
}

// A group this organization doesn't have, named by an agent or a stale screen,
// is a request to check, as a missing member or domain is; it answered as a
// server fault before.
var errOrganizationGroupMissing = errors.Join(
	organizationSettingsRefused("targetId names no group of this organization; its settings list the groups"), sql.ErrNoRows)

// organizationSettingsRefused refuses an organization settings change for
// the reason given (request_refusal.go).
func organizationSettingsRefused(format string, args ...any) error {
	return refuse(errOrganizationSettingsInvalid, format, args...)
}

// errOrganizationGroupName is a group's name the change can't give it.
var errOrganizationGroupName = organizationSettingsRefused("value is the group's name, 1–%d characters", organizationSettingsGroupNameRunes)

func mutateManualOrganizationGroup(
	app core.App, organizationID, actorID string, input organizationSettingsMutationInput, now int64,
) (*organizationSettingsGroup, string, error) {
	groupID := strings.TrimSpace(input.TargetID)
	name := strings.TrimSpace(input.Value)
	switch input.Action {
	case organizationSettingsActionGroupCreate:
		if name == "" || len([]rune(name)) > organizationSettingsGroupNameRunes {
			return nil, "", errOrganizationGroupName
		}
		// A name another group of the organization has, a SCIM one too, is refused (organization_group_names.go).
		if taken, err := OrganizationGroupNameTaken(app, organizationID, name, ""); err != nil || taken {
			return nil, "", errors.Join(errors.New(errorCodeOrganizationSettingsGroupConflict), err)
		}
		groupID = core.GenerateDefaultRandomId()
		_, err := app.DB().Insert(organizationGroupsTable, dbx.Params{
			"id": groupID, "organization_id": organizationID, "name": name,
			"normalized_name": strings.ToLower(name), "created_by": actorID,
			"created_at": now, "updated_at": now,
		}).Execute()
		if err != nil {
			return nil, "", errors.Join(errors.New(errorCodeOrganizationSettingsGroupConflict), err)
		}
	case organizationSettingsActionGroupUpdate:
		if groupID == "" {
			return nil, "", organizationSettingsRefused("targetId is empty: it names the group to rename")
		}
		if name == "" || len([]rune(name)) > organizationSettingsGroupNameRunes {
			return nil, "", errOrganizationGroupName
		}
		var current string
		if err := app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_organization_groups}}
			WHERE [[id]]={:id} AND [[organization_id]]={:organizationId}`).Bind(dbx.Params{
			"id": groupID, "organizationId": organizationID,
		}).Row(&current); errors.Is(err, sql.ErrNoRows) {
			return nil, "", errOrganizationGroupMissing
		} else if err != nil {
			return nil, "", err
		}
		// Its own name again is no change (organization_settings_unchanged.go).
		if current != name {
			if taken, err := OrganizationGroupNameTaken(app, organizationID, name, groupID); err != nil || taken {
				return nil, "", errors.Join(errors.New(errorCodeOrganizationSettingsGroupConflict), err)
			}
			if _, err := app.DB().NewQuery(`UPDATE {{leafen_organization_groups}}
				SET [[name]]={:name}, [[normalized_name]]={:normalizedName}, [[updated_at]]={:now}
				WHERE [[id]]={:id} AND [[organization_id]]={:organizationId}`).Bind(dbx.Params{
				"name": name, "normalizedName": strings.ToLower(name), "now": now,
				"id": groupID, "organizationId": organizationID,
			}).Execute(); err != nil {
				return nil, "", errors.Join(errors.New(errorCodeOrganizationSettingsGroupConflict), err)
			}
		}
	case organizationSettingsActionGroupDelete:
		result, err := app.DB().Delete(organizationGroupsTable,
			dbx.HashExp{"id": groupID, "organization_id": organizationID}).Execute()
		if err != nil {
			return nil, "", err
		}
		if changed, _ := result.RowsAffected(); changed != 1 {
			return nil, "", errOrganizationGroupMissing
		}
		// Its people leave an app given to the group with it.
		appsChangedWithPeople(app, organizationID)
		return nil, groupID, nil
	case organizationSettingsActionGroupMemberAdd, organizationSettingsActionGroupMemberRemove:
		memberID := strings.TrimSpace(input.SecondaryTargetID)
		if groupID == "" || memberID == "" {
			return nil, "", organizationSettingsRefused("targetId names the group and secondaryTargetId the organization member")
		}
		var exists int
		if _, err := queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_organization_groups}} [[group]]
			JOIN {{leafen_organization_memberships}} [[membership]]
				ON [[membership]].[[id]]={:memberId} AND [[membership]].[[organization]]=[[group]].[[organization_id]]
			WHERE [[group]].[[id]]={:groupId} AND [[group]].[[organization_id]]={:organizationId}`).Bind(dbx.Params{
			"memberId": memberID, "groupId": groupID, "organizationId": organizationID,
		}), &exists); err != nil {
			return nil, "", err
		} else if exists != 1 {
			return nil, "", organizationSettingsRefused("targetId names no group of this organization, or secondaryTargetId no member of it")
		}
		if input.Action == organizationSettingsActionGroupMemberAdd {
			_, err := app.DB().NewQuery(`INSERT INTO {{leafen_organization_group_members}}
				([[group_id]], [[organization_member_id]], [[created_at]]) VALUES ({:groupId}, {:memberId}, {:now})
				ON CONFLICT ([[group_id]], [[organization_member_id]]) DO NOTHING`).Bind(dbx.Params{
				"groupId": groupID, "memberId": memberID, "now": now,
			}).Execute()
			if err != nil {
				return nil, "", err
			}
		} else if _, err := app.DB().Delete(organizationGroupMembersTable,
			dbx.HashExp{"group_id": groupID, "organization_member_id": memberID}).Execute(); err != nil {
			return nil, "", err
		}
		// An app given to the group follows its people.
		appsChangedWithPeople(app, organizationID)
	default:
		return nil, "", organizationSettingsRefused("action %q isn't a group change", input.Action)
	}
	row := storedOrganizationSettingsGroup{}
	if readErr := app.DB().NewQuery(`SELECT [[id]], [[name]], 'manual' AS [[managed_by]], [[created_at]], [[updated_at]]
		FROM {{leafen_organization_groups}} WHERE [[organization_id]]={:organizationId} AND [[id]]={:id}`).Bind(dbx.Params{
		"organizationId": organizationID, "id": groupID,
	}).One(&row); readErr != nil {
		return nil, "", readErr
	}
	group, _, _, err := organizationSettingsGroupPage(app, organizationID, row, "")
	if err != nil {
		return nil, "", err
	}
	return &group, "", nil
}

func organizationSettingsTime(milliseconds int64) string {
	if milliseconds <= 0 {
		return ""
	}
	return time.UnixMilli(milliseconds).UTC().Format(time.RFC3339Nano)
}
