package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// organizationSettingsAuditSubject is what an organization settings change's
// audit line names, read before the change (2026-11-12: a group's update,
// deletion and member lines named only who did them, and a deleted group's
// line had nothing left to name it by): the group or member it touched, the
// member a group took or lost, and the member's role before — a member by
// account too, so their name goes from the line with their account
// (organization_audit_gone_people.go).
type organizationSettingsAuditSubject struct {
	name, member, role string
	userID, memberID   string
	// people are the members a group took or lost together
	// (secondaryTargetIds), each with a line of their own.
	people []organizationSettingsAuditPerson
}

// organizationSettingsAuditPerson is one of several members a group change
// named: their membership, their name and their account.
type organizationSettingsAuditPerson struct {
	membershipID, name, userID string
}

func readOrganizationSettingsAuditSubject(
	app core.App, organizationID string, input organizationSettingsMutationInput,
) (organizationSettingsAuditSubject, error) {
	subject := organizationSettingsAuditSubject{}
	var err error
	switch input.Action {
	case organizationSettingsActionGroupUpdate, organizationSettingsActionGroupDelete:
		subject.name, err = organizationSettingsAuditGroupName(app, organizationID, input.TargetID)
	case organizationSettingsActionGroupMemberAdd, organizationSettingsActionGroupMemberRemove:
		if subject.name, err = organizationSettingsAuditGroupName(app, organizationID, input.TargetID); err != nil {
			break
		}
		if len(input.SecondaryTargetIDs) == 0 {
			subject.member, _, subject.memberID, err = organizationSettingsAuditMember(app, organizationID, input.SecondaryTargetID)
			break
		}
		// Only those the change moves get a line: one already in the group isn't added again.
		var inGroup map[string]bool
		if inGroup, err = organizationSettingsAuditGroupHolds(app, input.TargetID, input.SecondaryTargetIDs); err != nil {
			break
		}
		for _, membershipID := range input.SecondaryTargetIDs {
			if inGroup[membershipID] == (input.Action == organizationSettingsActionGroupMemberAdd) {
				continue
			}
			person := organizationSettingsAuditPerson{membershipID: membershipID}
			if person.name, _, person.userID, err = organizationSettingsAuditMember(app, organizationID, membershipID); err != nil {
				break
			}
			subject.people = append(subject.people, person)
		}
	case organizationSettingsActionMemberDeactivate, organizationSettingsActionMemberReactivate,
		organizationSettingsActionMemberRemove, organizationSettingsActionMemberRole,
		organizationSettingsActionOwnerTransfer, organizationSettingsActionAdminRoleAdd,
		organizationSettingsActionAdminRoleRemove:
		subject.name, subject.role, subject.userID, err = organizationSettingsAuditMember(app, organizationID, input.TargetID)
	case organizationSettingsActionAdminGroupAdd, organizationSettingsActionAdminGroupRemove:
		subject.name, err = organizationAdminGroupName(app, organizationID, input.TargetID)
	case organizationSettingsActionRename:
		subject.name, err = organizationNameNow(app, organizationID)
	}
	return subject, err
}

func organizationSettingsAuditGroupName(app core.App, organizationID, groupID string) (string, error) {
	name := ""
	err := app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_organization_groups}}
		WHERE [[id]]={:id} AND [[organization_id]]={:organizationId}`).Bind(dbx.Params{
		"id": strings.TrimSpace(groupID), "organizationId": organizationID,
	}).Row(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// organizationSettingsAuditGroupHolds are those of the memberships named the
// group has now.
func organizationSettingsAuditGroupHolds(app core.App, groupID string, membershipIDs []string) (map[string]bool, error) {
	named, err := json.Marshal(membershipIDs)
	if err != nil {
		return nil, err
	}
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[organization_member_id]] FROM {{leafen_organization_group_members}}
		WHERE [[group_id]]={:groupId} AND [[organization_member_id]] IN (SELECT [[value]] FROM json_each({:named}))`).Bind(dbx.Params{
		"groupId": strings.TrimSpace(groupID), "named": string(named),
	}).Column(&held); err != nil {
		return nil, err
	}
	holds := make(map[string]bool, len(held))
	for _, id := range held {
		holds[id] = true
	}
	return holds, nil
}

// organizationSettingsAuditMember is a membership's person by name, as the
// organization's members list names them, their role and their account.
func organizationSettingsAuditMember(app core.App, organizationID, membershipID string) (string, string, string, error) {
	row := struct {
		Name string `db:"name"`
		Role string `db:"role"`
		User string `db:"user"`
	}{}
	err := app.DB().NewQuery(`SELECT ` + accountNameOrEmailSQL("account") + ` AS [[name]], [[membership]].[[role]] AS [[role]],
		[[account]].[[id]] AS [[user]]
		FROM {{leafen_organization_memberships}} [[membership]]
		JOIN {{users}} [[account]] ON [[account]].[[id]] = [[membership]].[[user]]
		WHERE [[membership]].[[id]]={:id} AND [[membership]].[[organization]]={:organizationId}`).Bind(dbx.Params{
		"id": strings.TrimSpace(membershipID), "organizationId": organizationID,
	}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", nil
	}
	return row.Name, row.Role, row.User, err
}

// organizationSettingsAuditLine is one audit line a change leaves: what
// its ID is told apart by among the change's lines, its target and what it
// keeps.
type organizationSettingsAuditLine struct {
	part     string
	target   string
	metadata map[string]any
}

// lines are the change's audit lines: a line of its own for each of several
// members a group took or lost together, as when they were added one by one;
// else the one line.
func (subject organizationSettingsAuditSubject) lines(
	input organizationSettingsMutationInput, response organizationSettingsMutationResponse,
) []organizationSettingsAuditLine {
	if len(subject.people) == 0 {
		target, metadata := subject.line(input, response)
		return []organizationSettingsAuditLine{{target: target, metadata: metadata}}
	}
	lines := make([]organizationSettingsAuditLine, 0, len(subject.people))
	for _, person := range subject.people {
		one := subject
		one.people, one.member, one.memberID = nil, person.name, person.userID
		target, metadata := one.line(input, response)
		lines = append(lines, organizationSettingsAuditLine{part: "\x00" + person.membershipID, target: target, metadata: metadata})
	}
	return lines
}

// line is the target the change's audit line names and what it keeps of
// it: the name it had then, which the log and its CSV show once it is gone
// (organizationAuditTargetNameSQL), and what changed — a group's old and new
// name, the member a group took or lost, a role before and after; a person
// with their account (userId, a group's memberId).
func (subject organizationSettingsAuditSubject) line(
	input organizationSettingsMutationInput, response organizationSettingsMutationResponse,
) (string, map[string]any) {
	target := organizationSettingsMutationTarget(input)
	metadata := map[string]any{}
	switch input.Action {
	case organizationSettingsActionGroupCreate:
		if response.Group != nil {
			target, metadata["name"] = response.Group.ID, response.Group.Name
		}
	case organizationSettingsActionGroupUpdate, organizationSettingsActionRename:
		metadata["name"] = input.Value
		if subject.name != input.Value {
			metadata["from"], metadata["to"] = subject.name, input.Value
		}
	case organizationSettingsActionGroupMemberAdd, organizationSettingsActionGroupMemberRemove:
		metadata["name"], metadata["member"] = subject.name, subject.member
	case organizationSettingsActionMemberRole:
		metadata["name"], metadata["from"], metadata["to"] = subject.name, subject.role, strings.ToLower(input.Value)
	case organizationSettingsActionAdminRoleAdd, organizationSettingsActionAdminGroupAdd:
		metadata["name"], metadata["to"] = subject.name, input.Value
	case organizationSettingsActionAdminRoleRemove, organizationSettingsActionAdminGroupRemove:
		metadata["name"], metadata["from"] = subject.name, input.Value
	case organizationSettingsActionWorkspaceCreationPolicy, organizationSettingsActionFeedRetention,
		organizationSettingsActionAnalyticsRetention:
		metadata["name"] = input.Value
	default:
		metadata["name"] = subject.name
	}
	if name, _ := metadata["name"].(string); name == "" {
		delete(metadata, "name")
	}
	if subject.userID != "" {
		metadata["userId"] = subject.userID
	}
	if subject.memberID != "" {
		metadata["memberId"] = subject.memberID
	}
	return target, metadata
}
