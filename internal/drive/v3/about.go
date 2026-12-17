package v3

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
)

// about answers about.get. As Google's, it asks for the fields wanted.
func (api *API) about(response http.ResponseWriter, request *http.Request, person member) {
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		writeError(response, http.StatusBadRequest, "required", "The 'fields' parameter is required for this method.")
		return
	}
	usage, err := usedBy(request.Context(), api.store.DB(), "", person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	administers, err := api.administers(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	var trashed int64
	if err := api.store.DB().QueryRowContext(request.Context(), `SELECT COALESCE((SELECT trashed_bytes FROM usage WHERE owner_id = ? AND drive_id = ''), 0)`,
		person.UserID).Scan(&trashed); err != nil {
		writeBackendError(response)
		return
	}
	quota := map[string]any{"usage": strconv.FormatInt(usage, 10), "usageInDrive": strconv.FormatInt(usage, 10),
		"usageInDriveTrash": strconv.FormatInt(trashed, 10)}
	if limit, _, limited, err := api.limitFor(request.Context(), api.store.DB(), "", person.UserID); err != nil {
		writeBackendError(response)
		return
	} else if limited {
		quota["limit"] = strconv.FormatInt(limit, 10)
	}
	canCreate, err := api.mayCreateDrives(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	canAsk, err := api.signaturesAllowed(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	sharing, err := api.domainSharingPolicy(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	// The server's name, in the person's language (directory.OrganizationName).
	organizationName, err := api.directory.OrganizationName(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	outside, err := api.isOutside(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	writeFields(response, fields, map[string]any{
		"kind": "drive#about",
		// What the drive's organization is called — the server's name, one
		// for every screen —, whether the person administers it, and whether
		// the person is outside it, a guest, whom nothing of it is shown as theirs.
		"leafenOrganization":  map[string]any{"name": organizationName, "administrator": administers, "outside": outside},
		"domainSharingPolicy": sharing,
		"user": map[string]any{
			"kind": "drive#user", "displayName": person.Name, "emailAddress": person.Email,
			"me": true, "permissionId": person.UserID,
		},
		"storageQuota":    quota,
		"canCreateDrives": canCreate,
		// Leafen's: whether the person may ask for signatures on PDFs.
		"leafenCanRequestSignatures": canAsk,
		"rootFolderId":               person.rootFolderID,
		// The colors a folder may take; another given is kept as the nearest of them.
		"folderColorPalette": folderColors,
		"appInstalled":       true,
		"maxUploadSize":      strconv.FormatInt(UploadMost, 10),
		"exportFormats":      exportFormats(),
		// Files keep their own formats: nothing is turned into another on its way in.
		"importFormats": map[string]any{}, "maxImportSizes": map[string]any{},
		"driveThemes": themes(),
	})
}

// exportedTypes are the types of office files whose text files.export gives,
// beside every text type.
var exportedTypes = []string{
	"application/msword", "application/pdf", "application/vnd.ms-excel", "application/vnd.ms-powerpoint", "application/x-hwp",
	"application/vnd.hancom.hwpx", "application/vnd.oasis.opendocument.presentation", "application/vnd.oasis.opendocument.spreadsheet",
	"application/vnd.oasis.opendocument.text", "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
}

// exports says whether files.export gives a file's text.
func exports(mimeType, name string) bool {
	return plainText(mimeType) || ReadsText != nil && ExtractText != nil && ReadsText(mimeType, name)
}

// exportFormats are what files.export turns each type into.
func exportFormats() map[string]any {
	formats := map[string]any{}
	for _, mimeType := range exportedTypes {
		if exports(mimeType, "") {
			formats[mimeType] = []any{"text/plain"}
		}
	}
	return formats
}

// themes are the looks a shared drive may take.
func themes() []any {
	list := []any{}
	for _, id := range slices.Sorted(maps.Keys(driveThemes)) {
		list = append(list, map[string]any{"id": id, "colorRgb": driveThemes[id]})
	}
	return list
}
