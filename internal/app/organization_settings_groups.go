package app

import (
	"database/sql"
	"encoding/json"
	"errors"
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
	app core.App, organizationID, readerID, afterManagedBy, afterID string,
) ([]organizationSettingsGroup, string, string, bool, error) {
	// A page carries up to a window of groups, each with how many members it
	// has and its first window of them, as the settings draw a group's row and
	// the start of its window; the rest of a group's members are read a window
	// at a time as its window scrolls (organization_settings_group_members.go),
	// not page after page here — the settings with a group of 10,000 took over
	// thirty seconds of pages each time they opened (2026-12-12).
	rows := []storedOrganizationSettingsGroup{}
	err := app.DB().NewQuery(`
		SELECT * FROM (
			SELECT [[id]], [[name]], 'manual' AS [[managed_by]], [[created_at]], [[updated_at]]
			FROM {{leafen_organization_groups}} WHERE [[organization_id]]={:organizationId}
			UNION ALL
			SELECT [[company]].[[id]], ` + companyGroupCalledInOrganizationSQL("[[company]]", "{:organizationId}") + ` AS [[name]], 'scim' AS [[managed_by]],
				[[company]].[[created_at]], [[company]].[[updated_at]]
			FROM {{leafen_company_groups}} [[company]]
			WHERE [[company]].[[deleted_at]]=0 AND ` + organizationCompanyGroupSQL("[[company]].[[id]]", "{:organizationId}") + `
		) WHERE [[managed_by]]>{:afterManagedBy}
			OR ([[managed_by]]={:afterManagedBy} AND [[id]]>{:afterId})
		ORDER BY [[managed_by]], [[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"organizationId": organizationID, "afterManagedBy": afterManagedBy,
		"afterId": afterID, "limit": organizationSettingsGroupPageSize + 1,
	}).All(&rows)
	if err != nil {
		return nil, "", "", false, err
	}
	groups := make([]organizationSettingsGroup, 0, len(rows))
	for index, row := range rows {
		if index == organizationSettingsGroupPageSize {
			last := rows[index-1]
			return groups, last.ManagedBy, last.ID, false, nil
		}
		group, err := organizationSettingsGroupPage(app, organizationID, readerID, row)
		if err != nil {
			return nil, "", "", false, err
		}
		groups = append(groups, group)
	}
	return groups, "", "", true, nil
}

// organizationSettingsGroupPage is a group as the settings list it: how
// many members it has and their first window, the reader first
// (organizationSettingsGroupWindow).
func organizationSettingsGroupPage(
	app core.App, organizationID, readerID string, group storedOrganizationSettingsGroup,
) (organizationSettingsGroup, error) {
	source, err := organizationSettingsGroupMembersOf(app, organizationID, group)
	if err != nil {
		return organizationSettingsGroup{}, err
	}
	members, next, err := source.window(readerID, "", "", organizationSettingsMemberPageSize)
	if err != nil {
		return organizationSettingsGroup{}, err
	}
	memberCount, err := source.count()
	if err != nil {
		return organizationSettingsGroup{}, err
	}
	return organizationSettingsGroup{
		ID: group.ID, Name: group.Name, ManagedBy: group.ManagedBy, Members: members,
		MemberCount: memberCount, MembersHasMore: next != nil, MembersNextCursor: next,
		CreatedAt: organizationSettingsTime(group.CreatedAt), UpdatedAt: organizationSettingsTime(group.UpdatedAt),
	}, nil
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
		// The people picked together go in, or out, in one change: one by one,
		// sixty took some thirty-five seconds, each change waiting for the
		// settings read again after the one before.
		memberIDs := organizationSettingsGroupMemberIDs(input)
		if groupID == "" || len(memberIDs) == 0 {
			return nil, "", organizationSettingsRefused("targetId names the group and secondaryTargetId the organization member (or secondaryTargetIds several)")
		}
		members, err := json.Marshal(memberIDs)
		if err != nil {
			return nil, "", err
		}
		var exists int
		if _, err := queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_organization_groups}} [[group]]
			JOIN {{leafen_organization_memberships}} [[membership]]
				ON [[membership]].[[organization]]=[[group]].[[organization_id]]
				AND [[membership]].[[id]] IN (SELECT [[value]] FROM json_each({:members}))
			WHERE [[group]].[[id]]={:groupId} AND [[group]].[[organization_id]]={:organizationId}`).Bind(dbx.Params{
			"members": string(members), "groupId": groupID, "organizationId": organizationID,
		}), &exists); err != nil {
			return nil, "", err
		} else if exists != len(memberIDs) {
			return nil, "", organizationSettingsRefused("targetId names no group of this organization, or secondaryTargetId (or one of secondaryTargetIds) no member of it")
		}
		if input.Action == organizationSettingsActionGroupMemberAdd {
			// In the order named, each a millisecond after the one before, as the group lists them by when they went in.
			_, err := app.DB().NewQuery(`INSERT INTO {{leafen_organization_group_members}}
				([[group_id]], [[organization_member_id]], [[created_at]])
				SELECT {:groupId}, [[value]], {:now} + [[key]] FROM json_each({:members}) WHERE true
				ON CONFLICT ([[group_id]], [[organization_member_id]]) DO NOTHING`).Bind(dbx.Params{
				"groupId": groupID, "members": string(members), "now": now,
			}).Execute()
			if err != nil {
				return nil, "", err
			}
		} else if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_organization_group_members}}
			WHERE [[group_id]]={:groupId} AND [[organization_member_id]] IN (SELECT [[value]] FROM json_each({:members}))`).Bind(dbx.Params{
			"groupId": groupID, "members": string(members),
		}).Execute(); err != nil {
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
	group, err := organizationSettingsGroupPage(app, organizationID, actorID, row)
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
