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
// Each is answered by its drives.* handler and its answer renamed.

const teamDrivesRoot = Root + "teamdrives"

func (api *API) teamDriveRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle("GET "+teamDrivesRoot, api.asTeamDrive(api.listDrives, true))
	handle("POST "+teamDrivesRoot, api.asTeamDrive(api.createDrive, false))
	handle("GET "+teamDrivesRoot+"/{driveId}", api.asTeamDrive(api.getDrive, false))
	handle("PATCH "+teamDrivesRoot+"/{driveId}", api.asTeamDrive(api.updateDrive, false))
	handle("DELETE "+teamDrivesRoot+"/{driveId}", api.asTeamDrive(api.deleteDrive, false))
}

// teamWords are a drive's words and their team drive names, in either
// direction as a resource's keys.
var teamWords = map[string]string{
	"driveMembersOnly":                     "teamMembersOnly",
	"canRenameDrive":                       "canRenameTeamDrive",
	"canChangeDriveBackground":             "canChangeTeamDriveBackground",
	"canDeleteDrive":                       "canDeleteTeamDrive",
	"canChangeDriveMembersOnlyRestriction": "canChangeTeamMembersOnlyRestriction",
	"canResetDriveRestrictions":            "canResetTeamDriveRestrictions",
}

// notTeam are a drive's keys a team drive hasn't.
var notTeam = map[string]bool{"hidden": true, "downloadRestriction": true, "canChangeDownloadRestriction": true}

// asTeamDrive answers a teamdrives.* request by the drives.* handler: what it
// is sent is renamed to the drive's words, what it answers to the team
// drive's, and the fields asked for are picked from that.
func (api *API) asTeamDrive(handler func(http.ResponseWriter, *http.Request, member), list bool) func(http.ResponseWriter, *http.Request, member) {
	return func(response http.ResponseWriter, request *http.Request, person member) {
		inner := request.Clone(request.Context())
		inner.SetPathValue("driveId", request.PathValue("driveId"))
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
				sent, _ = json.Marshal(renamed(body, true))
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
		var out map[string]any
		if err := json.Unmarshal(answered.Body.Bytes(), &out); err != nil || answered.Code >= 300 {
			if answered.Code >= 300 && out != nil {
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
		out = renamed(out, false)
		if list {
			out["kind"] = "drive#teamDriveList"
			if drives, ok := out["drives"]; ok {
				out["teamDrives"] = drives
				delete(out, "drives")
			}
			for _, each := range asList(out["teamDrives"]) {
				if one, _ := each.(map[string]any); one != nil {
					one["kind"] = "drive#teamDrive"
				}
			}
			if fields == "" {
				fields = "kind,nextPageToken,teamDrives(kind,id,name,themeId,colorRgb)"
			}
		} else {
			out["kind"] = "drive#teamDrive"
			if fields == "" {
				fields = "kind,id,name,themeId,colorRgb"
			}
		}
		writeFields(response, fields, out)
	}
}

// renamed is a resource with its keys in the drive's words (toDrive) or the
// team drive's, those a team drive hasn't left out.
func renamed(value map[string]any, toDrive bool) map[string]any {
	words := map[string]string{}
	for drive, team := range teamWords {
		if toDrive {
			words[team] = drive
		} else {
			words[drive] = team
		}
	}
	out := make(map[string]any, len(value))
	for key, each := range value {
		if !toDrive && notTeam[key] {
			continue
		}
		if word, ok := words[key]; ok {
			key = word
		}
		switch inner := each.(type) {
		case map[string]any:
			out[key] = renamed(inner, toDrive)
		case []any:
			list := make([]any, len(inner))
			for at, one := range inner {
				if object, ok := one.(map[string]any); ok {
					list[at] = renamed(object, toDrive)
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
