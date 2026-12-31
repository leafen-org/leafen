package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's archive carries its Teamspaces. Import makes each one again
// through the ordinary Teamspace mutation, owned by the importer: those its
// pages live in before those pages, and a page keeps its Teamspace; the rest,
// a Teamspace without pages among them, once the pages and their contents
// are in (workspace_import_archive_teamspace_items.go). Members, join
// requests and the source's page permissions belong to the source
// workspace's people and are not carried; a workspace moved from another
// server puts its paired people's places in on the Teamspaces made of theirs
// (workspace_move_page_limits.go).

// An archived teamspace. An archive made before teamspaces said whether the
// rest of the workspace has OpenPageRole gave it only in open ones; one made
// before page security has none of it turned off.
type archiveTeamspaceValue struct {
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	Icon                  string `json:"icon"`
	Description           string `json:"description"`
	Access                string `json:"access"`
	MemberPageRole        string `json:"memberPageRole"`
	OpenPageRole          string `json:"openPageRole"`
	OutsideAccess         *bool  `json:"outsideAccess,omitempty"`
	MembersCanInvite      bool   `json:"membersCanInvite"`
	MembersCanEditSidebar bool   `json:"membersCanEditSidebar"`
	DisablePublishing     *bool  `json:"disablePublishing,omitempty"`
	DisableGuests         *bool  `json:"disableGuests,omitempty"`
	DisableExport         *bool  `json:"disableExport,omitempty"`
	// Archived is a Teamspace archived where it was exported; an archive
	// made before it said so has none archived.
	Archived bool `json:"archived,omitempty"`
	// ArchivedOpen is an archived one that lets in the rest of its workspace;
	// one of an archive that doesn't say comes in shut, and is asked about.
	ArchivedOpen bool `json:"archivedOpen,omitempty"`
}

type workspaceImportStagedTeamspace = archiveTeamspaceValue

// workspaceImportArchivePageTeamspace returns the archived Teamspace a root
// page belongs to, or nil when the archive does not carry it.
func workspaceImportArchivePageTeamspace(db *sql.DB, sourceID string) (*workspaceImportStagedTeamspace, error) {
	if sourceID == "" {
		return nil, nil
	}
	var encoded string
	err := db.QueryRow(`SELECT value_json FROM entities WHERE kind = ? AND source_id = ?`,
		workspaceExportItemTeamspace, sourceID).Scan(&encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, workspaceImportStorageError(err)
	}
	return workspaceImportArchiveTeamspaceValue(db, encoded, sourceID)
}

// workspaceImportArchiveTeamspaceValue reads an archived Teamspace, the one
// of sourceID, refusing one an import can't make. Its uploaded icon is the
// imported file's address.
func workspaceImportArchiveTeamspaceValue(db *sql.DB, encoded, sourceID string) (*workspaceImportStagedTeamspace, error) {
	value := archiveTeamspaceValue{}
	if json.Unmarshal([]byte(encoded), &value) != nil || value.ID != sourceID ||
		strings.TrimSpace(value.Name) == "" || utf8.RuneCountInString(value.Name) > maxTeamspaceNameRunes ||
		utf8.RuneCountInString(value.Description) > maxTeamspaceDescriptionRunes ||
		!validTeamspaceAccess(value.Access) || !validTeamspacePageRole(value.MemberPageRole) ||
		!validTeamspaceOutsideRole(value.OpenPageRole) {
		return nil, workspaceImportInputError()
	}
	if strings.HasPrefix(value.Icon, workspaceImportArchiveFileMarkerPrefix) {
		fileID, err := workspaceImportArchiveMarkedFileReference(db, value.Icon)
		if err != nil {
			return nil, err
		}
		value.Icon = productFilePresentationPrefix + fileID
	}
	return &value, nil
}

// ensureWorkspaceArchiveTeamspaces makes the Teamspaces a page chunk's root
// pages live in and returns their imported IDs by archived ID.
func (r *durableJobRunner) ensureWorkspaceArchiveTeamspaces(
	job storedJob, chunk workspaceImportStagedChunk,
) (map[string]string, error) {
	result := map[string]string{}
	for _, item := range chunk.Items {
		if item.Page == nil || item.Page.Teamspace == nil {
			continue
		}
		teamspace := item.Page.Teamspace
		if _, done := result[teamspace.ID]; done {
			continue
		}
		made, err := r.makeWorkspaceArchiveTeamspace(job, *teamspace)
		if err != nil {
			return nil, err
		}
		result[teamspace.ID] = made
	}
	return result, nil
}

// makeWorkspaceArchiveTeamspace makes one archived Teamspace in the import's
// workspace and returns its ID there. A Teamspace that already lives in the
// workspace is used as it is; one the importer may not create, or this
// server doesn't take, is none, and pages that live in it are the importer's
// private ones, which the import says (applyWorkspaceArchiveTeamspaces). Its request is the
// import's for that Teamspace, so making it again — a page chunk's turn
// retried, or the Teamspace turn after a page chunk made it — finds the one
// made first.
func (r *durableJobRunner) makeWorkspaceArchiveTeamspace(
	job storedJob, teamspace workspaceImportStagedTeamspace,
) (string, error) {
	var live int
	if err := r.app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_teamspaces}}
		WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0
	`).Bind(dbx.Params{"id": teamspace.ID, "workspaceId": job.WorkspaceID}).Row(&live); err != nil {
		return "", err
	}
	if live == 1 {
		return teamspace.ID, nil
	}
	canInvite, canEditSidebar := teamspace.MembersCanInvite, teamspace.MembersCanEditSidebar
	outsideRole := teamspace.OpenPageRole
	if outside := teamspace.Access == teamspaceAccessOpen; teamspace.OutsideAccess != nil && !*teamspace.OutsideAccess ||
		teamspace.OutsideAccess == nil && !outside {
		outsideRole = teamspacePageRoleNone
	}
	// A picture this workspace doesn't have is no icon: its letter shows.
	icon := teamspace.Icon
	if !checkHeldIconFile(r.app, job.WorkspaceID, job.Owner, icon) {
		icon = ""
	}
	response, _, err := executeTeamspaceMutation(context.Background(), r.app, r.rooms, job.Owner, job.WorkspaceID,
		teamspaceMutationInput{
			RequestID: workspaceArchiveTeamspaceRequestID(job.ID, teamspace.ID), Action: teamspaceActionCreate,
			Name: teamspace.Name, Icon: icon, Description: teamspace.Description,
			Access: teamspace.Access, MemberPageRole: teamspace.MemberPageRole, OpenPageRole: outsideRole,
			MembersCanInvite: &canInvite, MembersCanEditSidebar: &canEditSidebar,
			DisablePublishing: teamspace.DisablePublishing, DisableGuests: teamspace.DisableGuests,
			DisableExport: teamspace.DisableExport,
		})
	if errors.Is(err, errTeamspaceNotFound) || errors.Is(err, errTeamspaceInvalid) || errors.Is(err, errTeamspaceConflict) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return response.TeamspaceID, nil
}

// workspaceArchiveTeamspaceRequestID is the request that makes an archived
// Teamspace in an import; its receipt is how the import's cleanup and a
// move's places find the Teamspace made of it.
func workspaceArchiveTeamspaceRequestID(jobID, teamspaceID string) string {
	return "workspace-import:" + jobID + ":" + teamspaceID
}

// workspaceImportArchivePageTeamspaceID resolves where an imported root page
// lives: its re-made Teamspace, or a Teamspace of that ID in the workspace.
func workspaceImportArchivePageTeamspaceID(
	app core.App, workspaceID string, definition *workspaceImportStagedPage, teamspaces map[string]string,
) (string, error) {
	if mapped, found := teamspaces[definition.TeamspaceID]; found {
		return mapped, nil
	}
	var available int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_teamspaces}}
		WHERE [[id]]={:teamspaceId} AND [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0
	`).Bind(dbx.Params{"teamspaceId": definition.TeamspaceID, "workspaceId": workspaceID}).Row(&available); err != nil {
		return "", err
	}
	if available == 1 {
		return definition.TeamspaceID, nil
	}
	return "", nil
}

// workspaceImportArchivePagePlace is the teamspace an imported page goes in,
// its parent page's for one under a page, "" for a top page that becomes the
// importer's private one — which a person kept from making private pages
// gets none of (refuseImportPageToClosedPrivatePages).
func workspaceImportArchivePagePlace(
	app core.App, importerID, workspaceID string, place *workspaceImportArchivePlace,
	definition *workspaceImportStagedPage, teamspaces map[string]string,
) (string, error) {
	if definition.ParentID != "" {
		parent, err := app.FindRecordById(pagesCollection, definition.ParentID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if err == nil {
			if parent.GetString("workspace") != workspaceID {
				return "", workspaceImportStateError()
			}
			return parent.GetString("teamspace_id"), nil
		}
		// The template it stood in didn't come in (createWorkspaceArchivePages says so).
		definition.ParentID, definition.Root = "", true
	}
	if place != nil {
		// It waits at the top until it is put in its place (placeWorkspaceArchiveRoots).
		return "", nil
	}
	teamspaceID := ""
	if definition.TeamspaceID != "" {
		var err error
		if teamspaceID, err = workspaceImportArchivePageTeamspaceID(app, workspaceID, definition, teamspaces); err != nil {
			return "", err
		}
	}
	if teamspaceID == "" {
		return "", refuseImportPageToClosedPrivatePages(app, importerID, workspaceID)
	}
	return teamspaceID, nil
}

// deleteWorkspaceArchiveImportTeamspaces removes the Teamspaces a cancelled
// or failed import made, found through the import's mutation receipts.
func deleteWorkspaceArchiveImportTeamspaces(app core.App, jobID, workspaceID string) error {
	created := `
		SELECT json_extract([[response_json]], '$.teamspaceId') FROM {{leafen_teamspace_mutation_receipts}}
		WHERE [[workspace_id]]={:workspaceId} AND substr([[request_id]], 1, length({:prefix}))={:prefix}`
	params := dbx.Params{"workspaceId": workspaceID, "prefix": "workspace-import:" + jobID + ":"}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_teamspace_settings}} SET [[default_teamspace_ids]]=(
			SELECT json_group_array([[listed]].[[value]]) FROM json_each([[default_teamspace_ids]]) [[listed]]
			WHERE [[listed]].[[value]] NOT IN (` + created + `))
		WHERE [[workspace_id]]={:workspaceId} AND EXISTS (
			SELECT 1 FROM json_each([[default_teamspace_ids]]) [[listed]] WHERE [[listed]].[[value]] IN (` + created + `))
	`).Bind(params).Execute(); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_teamspaces}} WHERE [[workspace_id]]={:workspaceId} AND [[id]] IN (` + created + `)
	`).Bind(params).Execute()
	return err
}
