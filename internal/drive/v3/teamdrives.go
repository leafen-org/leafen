package v3

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
)

// teamdrives.* — the Drive API's first names for shared drives, which v3
// still answers for clients made before drives.* (Google calls them
// deprecated, not gone): the same shared drives, as teamDrive resources —
// the words "team drive" where drives.* says "drive", teamMembersOnly for
// driveMembersOnly, and no hidden or download restriction, which came after.
// Each is answered by its drives.* handler, its answer read as that drive's
// record and written as the team drive's (contracts/drive-teamdrives-wire.json).

func (api *API) teamDriveRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(teamDrivesListHTTPMethod+" "+teamDrivesListPath, api.asTeamDrive(api.listDrives, true))
	handle(teamDrivesCreateHTTPMethod+" "+teamDrivesCreatePath, api.asTeamDrive(api.createDrive, false))
	handle(teamDrivesGetHTTPMethod+" "+teamDrivesGetPath, api.asTeamDrive(api.getDrive, false))
	handle(teamDrivesUpdateHTTPMethod+" "+teamDrivesUpdatePath, api.asTeamDrive(api.updateDrive, false))
	handle(teamDrivesDeleteHTTPMethod+" "+teamDrivesDeletePath, api.asTeamDrive(api.deleteDrive, false))
}

// teamWords are a drive's words and their team drive names, as what a team
// drive is sent names them.
var teamWords = map[string]string{
	"driveMembersOnly":                     "teamMembersOnly",
	"canRenameDrive":                       "canRenameTeamDrive",
	"canChangeDriveBackground":             "canChangeTeamDriveBackground",
	"canDeleteDrive":                       "canDeleteTeamDrive",
	"canChangeDriveMembersOnlyRestriction": "canChangeTeamMembersOnlyRestriction",
	"canResetDriveRestrictions":            "canResetTeamDriveRestrictions",
}

// asTeamDrive answers a teamdrives.* request by the drives.* handler: what it
// is sent is renamed to the drive's words, what it answers is written as the
// team drive's record, and the fields asked for are picked from that.
func (api *API) asTeamDrive(handler func(http.ResponseWriter, *http.Request, member), list bool) func(http.ResponseWriter, *http.Request, member) {
	return func(response http.ResponseWriter, request *http.Request, person member) {
		inner := request.Clone(request.Context())
		inner.SetPathValue("driveId", request.PathValue("teamDriveId"))
		values := inner.URL.Query()
		fields := values.Get("fields")
		values.Set("fields", "*")
		inner.URL.RawQuery = values.Encode()
		if request.Body != nil && (request.Method == http.MethodPost || request.Method == http.MethodPatch) {
			sent, err := io.ReadAll(io.LimitReader(request.Body, bodyMost+1))
			if err == nil && len(sent) > bodyMost {
				err = errBodyTooLarge
			}
			if err != nil {
				writeUnreadJSON(response, err)
				return
			}
			var body map[string]any
			if len(bytes.TrimSpace(sent)) > 0 {
				if err := json.Unmarshal(sent, &body); err != nil {
					writeInvalid(response, "Invalid JSON payload received.")
					return
				}
				sent, _ = json.Marshal(renamed(body))
			}
			inner.Body = io.NopCloser(bytes.NewReader(sent))
			inner.ContentLength = int64(len(sent))
		}
		answered := httptest.NewRecorder()
		handler(answered, inner, person)
		if answered.Code == http.StatusNoContent || answered.Body.Len() == 0 {
			copyHeaders(response, answered)
			response.WriteHeader(answered.Code)
			return
		}
		if answered.Code >= 300 {
			var out map[string]any
			if json.Unmarshal(answered.Body.Bytes(), &out) == nil && out != nil {
				teamError(out)
				copyHeaders(response, answered)
				response.WriteHeader(answered.Code)
				_ = json.NewEncoder(response).Encode(out)
				return
			}
			copyHeaders(response, answered)
			response.WriteHeader(answered.Code)
			_, _ = response.Write(answered.Body.Bytes())
			return
		}
		var out any
		if list {
			var drives driveListWire
			if err := json.Unmarshal(answered.Body.Bytes(), &drives); err != nil {
				writeBackendError(response)
				return
			}
			team := teamDriveListWire{Kind: "drive#teamDriveList", NextPageToken: drives.NextPageToken}
			if drives.Drives != nil {
				team.TeamDrives = make([]teamDriveWire, len(drives.Drives))
				for at, drive := range drives.Drives {
					team.TeamDrives[at] = teamDriveOf(drive)
				}
			}
			out = team
			if fields == "" {
				fields = "kind,nextPageToken,teamDrives(kind,id,name,themeId,colorRgb)"
			}
		} else {
			var drive driveWire
			if err := json.Unmarshal(answered.Body.Bytes(), &drive); err != nil {
				writeBackendError(response)
				return
			}
			out = teamDriveOf(&drive)
			if fields == "" {
				fields = "kind,id,name,themeId,colorRgb"
			}
		}
		writeFields(response, fields, out)
	}
}

// drivePathID is the shared drive a request's path names, as drives.* or teamdrives.* name it.
func drivePathID(request *http.Request) string {
	if id := request.PathValue("driveId"); id != "" {
		return id
	}
	return request.PathValue("teamDriveId")
}

// teamDriveOf is a shared drive as a team drive.
func teamDriveOf(drive *driveWire) teamDriveWire {
	if drive == nil {
		return teamDriveWire{Kind: "drive#teamDrive"}
	}
	limits, can := drive.Restrictions, drive.Capabilities
	return teamDriveWire{Kind: "drive#teamDrive", ID: drive.ID, Name: drive.Name, CreatedTime: drive.CreatedTime,
		Restrictions: teamDriveRestrictionsWire{AdminManagedRestrictions: limits.AdminManagedRestrictions,
			CopyRequiresWriterPermission: limits.CopyRequiresWriterPermission, DomainUsersOnly: limits.DomainUsersOnly,
			TeamMembersOnly: limits.DriveMembersOnly, SharingFoldersRequiresOrganizerPermission: limits.SharingFoldersRequiresOrganizerPermission},
		Capabilities: teamDriveCapabilitiesWire{CanAddChildren: can.CanAddChildren,
			CanChangeCopyRequiresWriterPermissionRestriction:              can.CanChangeCopyRequiresWriterPermissionRestriction,
			CanChangeDomainUsersOnlyRestriction:                           can.CanChangeDomainUsersOnlyRestriction,
			CanChangeSharingFoldersRequiresOrganizerPermissionRestriction: can.CanChangeSharingFoldersRequiresOrganizerPermissionRestriction,
			CanChangeTeamDriveBackground:                                  can.CanChangeDriveBackground,
			CanChangeTeamMembersOnlyRestriction:                           can.CanChangeDriveMembersOnlyRestriction,
			CanComment:                                                    can.CanComment, CanCopy: can.CanCopy, CanDeleteChildren: can.CanDeleteChildren,
			CanDeleteTeamDrive: can.CanDeleteDrive, CanDownload: can.CanDownload, CanEdit: can.CanEdit, CanListChildren: can.CanListChildren,
			CanManageMembers: can.CanManageMembers, CanReadRevisions: can.CanReadRevisions, CanRename: can.CanRename,
			CanRenameTeamDrive: can.CanRenameDrive, CanResetTeamDriveRestrictions: can.CanResetDriveRestrictions, CanShare: can.CanShare,
			CanTrashChildren: can.CanTrashChildren},
		BackgroundImageLink: drive.BackgroundImageLink, ThemeID: drive.ThemeID, ColorRgb: drive.ColorRgb, MemberCount: drive.MemberCount,
		LeafenStorageUsed: drive.LeafenStorageUsed, LeafenItemCount: drive.LeafenItemCount, LeafenCreator: drive.LeafenCreator,
		LeafenLimits: drive.LeafenLimits}
}

// renamed is what a team drive is sent, with its keys in the drive's words.
func renamed(value map[string]any) map[string]any {
	out := make(map[string]any, len(value))
	for key, each := range value {
		if word, ok := driveWords[key]; ok {
			key = word
		}
		switch inner := each.(type) {
		case map[string]any:
			out[key] = renamed(inner)
		case []any:
			list := make([]any, len(inner))
			for at, one := range inner {
				if object, ok := one.(map[string]any); ok {
					list[at] = renamed(object)
				} else {
					list[at] = one
				}
			}
			out[key] = list
		default:
			out[key] = each
		}
	}
	return out
}

// driveWords are a team drive's words and the drive's they stand for.
var driveWords = func() map[string]string {
	words := map[string]string{}
	for drive, team := range teamWords {
		words[team] = drive
	}
	return words
}()

// teamError words a drive's not-found as a team drive's, as v3 does for these.
func teamError(out map[string]any) {
	failure, _ := out["error"].(map[string]any)
	if failure == nil {
		return
	}
	if message, _ := failure["message"].(string); strings.HasPrefix(message, "Shared drive not found: ") {
		failure["message"] = "Team Drive not found: " + strings.TrimPrefix(message, "Shared drive not found: ")
		for _, each := range asList(failure["errors"]) {
			if one, _ := each.(map[string]any); one != nil {
				one["reason"], one["message"] = "teamDriveNotFound", failure["message"]
			}
		}
	}
}

func asList(value any) []any { list, _ := value.([]any); return list }

func copyHeaders(response http.ResponseWriter, answered *httptest.ResponseRecorder) {
	for name, values := range answered.Header() {
		if strings.EqualFold(name, "Content-Length") {
			continue
		}
		response.Header()[name] = values
	}
}
