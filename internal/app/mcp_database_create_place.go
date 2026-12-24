package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where notion-create-database makes a database: under a page, at the top of
// a teamspace, as notion-create-pages puts a page there, or, with no parent,
// a private one at the top of the workspace. An agent asked to put one beside
// a team's others had to make it private and move it (2026-12-22).

// notionMCPCreateDatabaseParent is Notion's parent, its kind named or not
// (seen 2026-11-13: {"page_id": …, "type": "page_id"} taken), as
// create-pages' and move-pages' parents take it, and Leafen's teamspace.
type notionMCPCreateDatabaseParent struct {
	Type        string `json:"type,omitempty" jsonschema:"page_id, teamspace_id or workspace, or left out"`
	PageID      string `json:"page_id,omitempty" jsonschema:"The page's ID or address"`
	TeamspaceID string `json:"teamspace_id,omitempty" jsonschema:"A team from notion-get-teams: the database goes at its top"`
}

// mcpDatabasePlace is where a new database goes: under ParentID, or at the
// top of TeamspaceID, or, with neither, of its maker's private pages.
type mcpDatabasePlace struct {
	Workspace             workspaceAuthorization
	ParentID, TeamspaceID string
}

// named is the place as a request is told apart by it.
func (place mcpDatabasePlace) named() string {
	if place.TeamspaceID != "" {
		return "teamspace:" + place.TeamspaceID
	}
	return place.ParentID
}

// mcpDatabaseCreatePlace reads a new database's parent, in a workspace the
// connection may write.
func mcpDatabaseCreatePlace(app core.App, authority mcpAuthority, parent notionMCPCreateDatabaseParent) (mcpDatabasePlace, error) {
	kind, teamspaceID := strings.TrimSpace(parent.Type), strings.TrimSpace(parent.TeamspaceID)
	place := mcpDatabasePlace{ParentID: mcpLocalID(app, parent.PageID)}
	fits := len(place.ParentID) <= maxWorkspacePermissionIdentifierLength && len(teamspaceID) <= maxWorkspacePermissionIdentifierLength
	switch kind {
	case "":
		fits = fits && (place.ParentID == "" || teamspaceID == "")
	case "page_id":
		fits = fits && place.ParentID != "" && teamspaceID == ""
	case "teamspace_id":
		fits = fits && place.ParentID == "" && teamspaceID != ""
	case "workspace":
		fits = fits && place.ParentID == "" && teamspaceID == ""
	default:
		fits = false
	}
	if !fits {
		return mcpDatabasePlace{}, mcpInvalid("parent names one place: page_id, the page the database goes under, or teamspace_id, " +
			"the teamspace it goes at the top of; without a parent, the database is a private one at the top")
	}
	var err error
	if place.ParentID == "" {
		place.Workspace, err = selectMCPWorkspace(app, authority,
			mcpWorkspaceInput{TeamspaceID: teamspaceID, AllowImplicit: teamspaceID == ""}, permissionWorkspaceWrite)
		if errors.Is(err, errMCPWorkspaceRequired) {
			return mcpDatabasePlace{}, mcpWorkspaceNeeded(authority, " or a parent page in one")
		}
		// A workspace given as the team is its private top.
		if err == nil && teamspaceID != place.Workspace.WorkspaceID {
			place.TeamspaceID = teamspaceID
		}
		return place, err
	}
	page, err := authorizePageBody(app, authority.PrincipalID, place.ParentID, permissionWorkspaceRead)
	if err != nil {
		return mcpDatabasePlace{}, mcpDatabaseCreateError(err)
	}
	place.Workspace, err = selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true,
		WorkspaceID: page.Workspace.WorkspaceID,
	}, permissionWorkspaceWrite)
	if err != nil || place.Workspace.WorkspaceID != page.Workspace.WorkspaceID {
		return mcpDatabasePlace{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
	}
	return place, nil
}
