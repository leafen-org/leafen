package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/agenttools"
	"leafen.org/leafen/internal/directory"
)

// adminTools are the drive's admin console as tools, each a request to the
// console's routes (Google's Admin SDK and Data Transfer shapes), which
// answer the server's administrators alone: people and their org units, the
// drive's settings for each unit and group, giving a person's files to
// another, bringing deleted items back, and shared drives across the
// organization. What only reads is adminReads' (tools_admin_reads.go), and
// whom files are shared with and people find is directoryTools', a group of
// its own.
func adminTools() []agenttools.Tool {
	// unitPath is a unit's path under the top, as the directory's routes take it.
	unitPath := func(path string) (string, error) {
		path = strings.Trim(path, "/")
		if path == "" {
			return "", errors.New("give orgUnitPath, such as /Sales/East (the top unit can't be changed here)")
		}
		return path, nil
	}
	return append(adminReads(), []agenttools.Tool{
		{
			Name: "drive-admin-move-user", Title: "Move a person to an org unit", RouteAsks: true,
			Description: "Moves a person (email address or id) to another org unit in Leafen Drive's admin console, so its " +
				"settings hold for them. For the server's administrators.",
			Input: schema(map[string]any{"userKey": text("The person's email address or id."), "orgUnitPath": text("The unit, such as /Sales or /.")}, "userKey", "orgUnitPath"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ UserKey, OrgUnitPath string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.UserKey == "" || in.OrgUnitPath == "" {
					return nil, errors.New("give userKey and orgUnitPath")
				}
				return toolRequest(ctx, usersPatchHTTPMethod, routed(usersPatchPath, in.UserKey), url.Values{},
					inOrder{userChangeWire{OrgUnitPath: &in.OrgUnitPath}}, "")
			},
		},
		{
			Name: "drive-admin-create-org-unit", Title: "Make an org unit",
			Description: "Makes an org unit of Drive and Office's organization in Leafen Drive's admin console, under parentOrgUnitPath (/ for the top). For the " +
				"server's administrators.",
			Input: schema(map[string]any{"name": text("The unit's name, without a slash."), "parentOrgUnitPath": text("The unit above it; / by default."),
				"description": text("What it's for.")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Name, ParentOrgUnitPath, Description string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.ParentOrgUnitPath == "" {
					in.ParentOrgUnitPath = "/"
				}
				return toolRequest(ctx, orgunitsInsertHTTPMethod, routed(orgunitsInsertPath, "my_customer"), url.Values{},
					inOrder{orgUnitChangeWire{Name: &in.Name, ParentOrgUnitPath: &in.ParentOrgUnitPath, Description: given(in.Description)}}, "")
			},
		},
		{
			Name: "drive-admin-update-org-unit", Title: "Rename or move an org unit",
			Description: "Renames an org unit in Leafen Drive's admin console, changes its description, or moves it under another " +
				"(parentOrgUnitPath). Give only what changes. For the server's administrators.",
			Input: schema(map[string]any{"orgUnitPath": text("The unit, such as /Sales/East."), "name": text("Its new name."),
				"description": text("Its new description."), "parentOrgUnitPath": text("The unit to move it under.")}, "orgUnitPath"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ OrgUnitPath, Name, Description, ParentOrgUnitPath string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				path, err := unitPath(in.OrgUnitPath)
				if err != nil {
					return nil, err
				}
				change := orgUnitChangeWire{Name: given(in.Name), Description: given(in.Description), ParentOrgUnitPath: given(in.ParentOrgUnitPath)}
				if change == (orgUnitChangeWire{}) {
					return nil, errors.New("give what changes: name, description or parentOrgUnitPath")
				}
				return toolRequest(ctx, orgunitsPatchHTTPMethod, routed(orgunitsPatchPath, "my_customer", path), url.Values{}, inOrder{change}, "")
			},
		},
		{
			Name: "drive-admin-delete-org-unit", Title: "Delete an org unit", RouteAsks: true,
			Description: "Deletes an empty org unit in Leafen Drive's admin console — one with no people, units or shared drives " +
				"in it. For the server's administrators.",
			Input: schema(map[string]any{"orgUnitPath": text("The unit, such as /Sales/East.")}, "orgUnitPath"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ OrgUnitPath string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				path, err := unitPath(in.OrgUnitPath)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, orgunitsDeleteHTTPMethod, routed(orgunitsDeletePath, "my_customer", path), url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-admin-set-setting", Title: "Set a drive setting for an org unit or a group", RouteAsks: true,
			Description: "Sets one of Leafen Drive's settings for an org unit, or for a company group, in the admin console, as Google's policy API takes it: " +
				"orgUnitId (from drive-admin-list-org-units) or groupId (from drive-admin-list-groups), the setting's type (as " +
				"drive-admin-list-settings names it) and its value object. A group's setting wins over its people's org units; a service's " +
				"status can only be turned on for a group. For the server's administrators.",
			Input: schema(map[string]any{"orgUnitId": text("The unit's id."), "groupId": text("A company group's id, instead of a unit's."),
				"type":  text("The setting's type, such as settings/drive_and_docs.external_sharing."),
				"value": map[string]any{"type": "object", "description": "The setting's value, its fields as the setting names them."}}, "type", "value"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				in, err := settingAsked(arguments)
				if err != nil {
					return nil, err
				}
				body := policyChangeWire{PolicyQuery: policyChangeQueryWire{OrgUnit: in.OrgUnit, Group: in.Group}, Setting: policySettingWire{Type: in.Type, Value: in.Value}}
				return toolRequest(ctx, policiesSetHTTPMethod, policiesSetPath, url.Values{}, inOrder{body}, "")
			},
		},
		{
			Name: "drive-admin-order-setting-groups", Title: "Put the groups a drive setting is set on in order", RouteAsks: true,
			Description: "Puts the company groups one of Leafen Drive's settings is set on in an order, in the admin console: someone in several " +
				"goes by the first of theirs. Name every group drive-admin-list-settings shows it on, the one that wins first. For the " +
				"server's administrators.",
			Input: schema(map[string]any{"type": text("The setting's type, such as settings/drive_and_docs.external_sharing."),
				"groupIds": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "The groups' ids, the one that wins first."}}, "type", "groupIds"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					Type     string
					GroupIDs []string
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.Type == "" || len(in.GroupIDs) == 0 {
					return nil, errors.New("give type and groupIds")
				}
				return toolRequest(ctx, groupPrioritiesPutHTTPMethod, groupPrioritiesPutPath, url.Values{}, inOrder{groupPrioritiesWire{Groups: in.GroupIDs, Type: in.Type}}, "")
			},
		},
		{
			Name: "drive-admin-reset-setting", Title: "Reset a drive setting to the unit above", RouteAsks: true,
			Description: "Takes away one of Leafen Drive's settings an org unit or a group holds in the admin console, so the unit above's (or " +
				"the default), or the group's people's own units', holds again: the policy's name from drive-admin-list-settings. For the server's administrators.",
			Input: schema(map[string]any{"name": text("The policy's name, as drive-admin-list-settings gives it.")}, "name"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ Name string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.Name == "" {
					return nil, errors.New("give name, the policy's name")
				}
				return toolRequest(ctx, policiesDeleteHTTPMethod, routed(policiesDeletePath, in.Name), url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-admin-transfer-files", Title: "Give a person's files to another", RouteAsks: true,
			Description: "Gives everything a person owns in My Drive to another person of Drive and Office's organization, as the admin console's " +
				"ownership transfer does: their top items go into a folder named with their email address, and they keep " +
				"editing. For the server's administrators.",
			Input: schema(map[string]any{"oldOwnerUserId": text("The person whose files go."), "newOwnerUserId": text("The person they go to.")}, "oldOwnerUserId", "newOwnerUserId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ OldOwnerUserID, NewOwnerUserID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.OldOwnerUserID == "" || in.NewOwnerUserID == "" {
					return nil, errors.New("give oldOwnerUserId and newOwnerUserId")
				}
				return toolRequest(ctx, transfersInsertHTTPMethod, transfersInsertPath, url.Values{},
					inOrder{dataTransferInsertWire{OldOwnerUserID: in.OldOwnerUserID, NewOwnerUserID: in.NewOwnerUserID}}, "")
			},
		},
		{
			Name: "drive-admin-restore-user-files", Title: "Bring back a person's deleted files",
			Description: "Brings back what a person deleted for good from My Drive in a span (from, to — RFC 3339 times; the last 25 " +
				"days by default), as the admin console's data restore does: everything deleted for good in it, not one file. " +
				"For one, find when it went (drive-list-activity on its folder, inFolder, actions DELETE) and keep the span to " +
				"the minutes around it. For the server's administrators.",
			Input: schema(map[string]any{"userKey": text("The person's email address or id."), "from": text("The span's start."), "to": text("The span's end.")}, "userKey"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ UserKey, From, To string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.UserKey == "" {
					return nil, errors.New("give userKey, the person's email address or id")
				}
				return toolRequest(ctx, usersRestoreDataHTTPMethod, routed(usersRestoreDataPath, in.UserKey), url.Values{}, span(in.From, in.To), "")
			},
		},
		{
			Name: "drive-admin-restore-shared-drive", Title: "Bring back a deleted shared drive or its files",
			Description: "Brings back, in Leafen Drive's admin console, a deleted shared drive still kept, or with files true what " +
				"was deleted for good from a shared drive in a span (from, to — RFC 3339 times). For the server's administrators.",
			Input: schema(map[string]any{"driveId": text("The shared drive's id."), "files": boolean("Bring back its deleted files, not the drive."),
				"from": text("With files: the span's start."), "to": text("With files: the span's end.")}, "driveId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct {
					DriveID, From, To string
					Files             bool
				}
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.DriveID == "" {
					return nil, errors.New("give driveId, the shared drive's id")
				}
				if in.Files {
					return toolRequest(ctx, sharedDrivesRestoreDataHTTPMethod, routed(sharedDrivesRestoreDataPath, in.DriveID), url.Values{}, span(in.From, in.To), "")
				}
				// Bringing a drive back takes nothing, as an empty object.
				return toolRequest(ctx, adminDrivesRestoreHTTPMethod, routed(adminDrivesRestorePath, in.DriveID), url.Values{}, struct{}{}, "")
			},
		},
		{
			Name: "drive-admin-move-shared-drive", Title: "Move a shared drive to an org unit", RouteAsks: true,
			Description: "Moves a shared drive to another org unit in Leafen Drive's admin console, so that unit's settings hold " +
				"for it. For the server's administrators.",
			Input: schema(map[string]any{"driveId": text("The shared drive's id."), "orgUnitId": text("The unit's id, from drive-admin-list-org-units.")}, "driveId", "orgUnitId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ DriveID, OrgUnitID string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.DriveID == "" || in.OrgUnitID == "" {
					return nil, errors.New("give driveId and orgUnitId")
				}
				unit := unitID(in.OrgUnitID)
				// The membership is the drive's, its id written after shared_drive; as it is.
				at := strings.NewReplacer("{unit}", url.PathEscape(unit), "{membership}", "shared_drive;"+url.PathEscape(in.DriveID)).Replace(orgUnitsMembershipsMovePath)
				return toolRequest(ctx, orgUnitsMembershipsMoveHTTPMethod, at, url.Values{}, inOrder{membershipMoveWire{DestinationOrgUnit: "orgUnits/" + unit}}, "")
			},
		},
	}...)
}

// settingAsked is the setting drive-admin-set-setting names, its unit or
// group as the policies name one.
func settingAsked(arguments json.RawMessage) (asked struct {
	OrgUnitID, GroupID, Type string
	OrgUnit, Group           string
	Value                    directory.Values
}, err error) {
	if err := decode(arguments, &asked); err != nil {
		return asked, err
	}
	if (asked.OrgUnitID == "") == (asked.GroupID == "") || asked.Type == "" || asked.Value == nil {
		return asked, errors.New("give orgUnitId or groupId, type and value")
	}
	asked.OrgUnit, asked.Group = "", ""
	if asked.GroupID != "" {
		asked.Group = "groups/" + strings.TrimPrefix(asked.GroupID, "groups/")
	} else {
		asked.OrgUnit = "orgUnits/" + unitID(asked.OrgUnitID)
	}
	return asked, nil
}

// unitID is an org unit's bare ID from any way Google's APIs write one: the
// Directory API's "id:…", as the list of units gives it, or the Cloud
// Identity API's "orgUnits/…".
func unitID(given string) string {
	return strings.TrimPrefix(strings.TrimPrefix(given, "orgUnits/"), "id:")
}

// given is a field a tool's caller gave, nil for one left out.
func given(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// span is a restore's span, its times as given ("" for the drive's own).
func span(from, to string) inOrder {
	return inOrder{restoreSpan{From: from, To: to}}
}
