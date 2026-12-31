package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a line of the organization's audit log says beside what it touched is
// kept under a few names, so the screen, a person's history and the log's
// files each read any line alike, one of an event added later too:
//
//   - member and memberId, whom it changed the place of, by the name they had;
//   - from and to, what it was before and after;
//   - changes, the settings a save changed, each { setting, from, to };
//   - name, a thing with no name of its own to be read by (a client, a page a
//     read log is of);
//   - workspace, the workspace a person or a group was changed in.
//
// The web's organizationAuditModel.ts says them, and its table of what each
// event says stops a build whose event is in none of them
// (web/scripts/check-audit-lines.mjs).

// organizationAuditNamesWorkspace says a line is about a person, a group, a
// client or a report in a workspace, which none of them names.
func organizationAuditNamesWorkspace(action, targetType, workspaceID string) bool {
	return workspaceID != "" && targetType != "workspace" && (strings.HasPrefix(action, "workspace_") ||
		strings.HasPrefix(action, "workspace.member.") || strings.HasPrefix(action, "workspace.permission_group.") ||
		strings.HasPrefix(action, "organization.mcp_governance.") || strings.HasPrefix(action, "notion_admin.analytics_report."))
}

// keepOrganizationAuditWorkspace keeps the name of the workspace such a line
// is of, as it is called then.
func keepOrganizationAuditWorkspace(app core.App, event organizationAuditEvent) error {
	if _, named := event.Metadata["workspace"]; named || !organizationAuditNamesWorkspace(event.Action, event.TargetType, event.WorkspaceID) {
		return nil
	}
	name := ""
	found, err := queryRow(app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": event.WorkspaceID}), &name)
	if err == nil && found && name != "" {
		event.Metadata["workspace"] = name
	}
	return err
}

// organizationAuditLine is a line as it is read, its metadata to be filled.
type organizationAuditLine struct {
	Action, TargetType, TargetID, WorkspaceID string
	Metadata                                  map[string]any
}

// readOrganizationAuditLines gives each line what it says by name: the people
// it lists or who had before what it handed on, and, of one kept before it
// held them, whose place a teamspace changed and to which role, the
// workspace it is of, the page a read log is of, and whether a setting was
// turned on.
func readOrganizationAuditLines(app core.App, lines []organizationAuditLine) error {
	metadata := make([]map[string]any, 0, len(lines))
	people, workspaces, groups, pages := []string{}, []string{}, []string{}, []string{}
	for _, line := range lines {
		metadata = append(metadata, line.Metadata)
		if previous, _ := line.Metadata["previousOwnerId"].(string); previous != "" {
			people = append(people, previous)
		}
		if kind, id := oldTeamspaceMemberLine(line); kind == "user" {
			people = append(people, id)
		} else if kind != "" {
			groups = append(groups, id)
		}
		if _, named := line.Metadata["workspace"]; !named && organizationAuditNamesWorkspace(line.Action, line.TargetType, line.WorkspaceID) {
			workspaces = append(workspaces, line.WorkspaceID)
		}
		if id := oldReadLogLine(line); id != "" {
			pages = append(pages, id)
		}
		readOldAuditSwitch(line)
	}
	if err := nameOrganizationAuditPeopleLists(app, metadata); err != nil {
		return err
	}
	named, err := AccountsNamed(app, people)
	if err != nil {
		return err
	}
	workspaceNames, err := organizationAuditNamesOf(app, `SELECT [[id]], [[name]] FROM {{leafen_workspaces}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`, workspaces)
	if err != nil {
		return err
	}
	groupNames, err := organizationAuditNamesOf(app, `SELECT [[id]], [[name]] FROM {{leafen_workspace_permission_groups}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		UNION ALL SELECT [[id]], [[display_name]] FROM {{leafen_company_groups}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`, groups)
	if err != nil {
		return err
	}
	pageNames, err := organizationAuditNamesOf(app, `SELECT [[id]], [[title]] AS [[name]] FROM {{leafen_pages}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`, pages)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if previous, _ := line.Metadata["previousOwnerId"].(string); previous != "" {
			line.Metadata["previousOwner"] = named[previous].Name
		}
		if kind, id := oldTeamspaceMemberLine(line); kind == "user" {
			line.Metadata["memberId"] = id
			// A deleted account's name is none, as on any line (organization_audit_gone_people.go).
			if person, kept := named[id]; kept {
				line.Metadata["member"] = person.Name
			}
			readOldTeamspaceRole(line)
		} else if kind != "" {
			line.Metadata["member"] = groupNames[id]
			readOldTeamspaceRole(line)
		}
		if name := workspaceNames[line.WorkspaceID]; name != "" && organizationAuditNamesWorkspace(line.Action, line.TargetType, line.WorkspaceID) {
			if _, kept := line.Metadata["workspace"]; !kept {
				line.Metadata["workspace"] = name
			}
		}
		if id := oldReadLogLine(line); id != "" && pageNames[id] != "" {
			line.Metadata["name"] = pageNames[id]
		}
	}
	return nil
}

func organizationAuditNamesOf(app core.App, query string, ids []string) (map[string]string, error) {
	names := map[string]string{}
	if len(ids) == 0 {
		return names, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	err = queryAll(app.DB().NewQuery(query).Bind(dbx.Params{"ids": string(encoded)}), &rows)
	for _, row := range rows {
		names[row.ID] = row.Name
	}
	return names, err
}

// oldTeamspaceMemberLine is whose place a teamspace's line kept before
// teamspace_member_audit.go changed, a user or a group by ID; "" for another
// line.
func oldTeamspaceMemberLine(line organizationAuditLine) (kind, id string) {
	if _, said := line.Metadata["from"]; said || !strings.HasPrefix(line.Action, "teamspace.") {
		return "", ""
	}
	kind, _ = line.Metadata["principalType"].(string)
	id, _ = line.Metadata["principalId"].(string)
	if id == "" {
		return "", ""
	}
	return kind, id
}

// readOldTeamspaceRole reads the role such a line gave; the one before it was
// kept nowhere. Removed, they have none.
func readOldTeamspaceRole(line organizationAuditLine) {
	role, _ := line.Metadata["memberRole"].(string)
	line.Metadata["to"] = role
}

// oldReadLogLine is the page a read log's line kept before it named it.
func oldReadLogLine(line organizationAuditLine) string {
	if name, _ := line.Metadata["name"].(string); name != "" || !strings.HasPrefix(line.Action, "content.read_log.") {
		return ""
	}
	kind, id, _ := strings.Cut(line.TargetID, ":")
	if kind != "page" {
		return ""
	}
	return id
}

// readOldAuditSwitch reads whether a requirement was turned on from the
// target such a line kept, "〈what〉:on".
func readOldAuditSwitch(line organizationAuditLine) {
	if line.Action != "organization.guest_mfa.update" && line.Action != "organization.sign_in_policy.update" {
		return
	}
	what, state, old := strings.Cut(line.TargetID, ":")
	if !old {
		return
	}
	if line.Action == "organization.guest_mfa.update" {
		line.Metadata["from"], line.Metadata["to"] = state != "on", state == "on"
		return
	}
	line.Metadata["changes"] = []map[string]any{{"setting": what, "from": state != "on", "to": state == "on"}}
}
