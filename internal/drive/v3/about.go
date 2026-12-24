package v3

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
)

// about answers about.get with its contract's record
// (contracts/drive-about-wire.json). As in the Drive API, it asks for the fields
// wanted.
func (api *API) about(response http.ResponseWriter, request *http.Request, person member) {
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		writeError(response, http.StatusBadRequest, "required", "The 'fields' parameter is required for this method.")
		return
	}
	usage, err := usedBy(request.Context(), api.store.DB(), "", person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	administers, err := api.administers(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	var trashed int64
	if err := api.store.DB().QueryRowContext(request.Context(), `SELECT COALESCE((SELECT trashed_bytes FROM usage WHERE owner_id = ? AND drive_id = ''), 0)`,
		person.UserID).Scan(&trashed); err != nil {
		writeBackendError(response, err)
		return
	}
	quota := storageQuotaWire{Usage: strconv.FormatInt(usage, 10), UsageInDrive: strconv.FormatInt(usage, 10),
		UsageInDriveTrash: strconv.FormatInt(trashed, 10)}
	if limit, _, limited, err := api.limitFor(request.Context(), api.store.DB(), "", person.UserID); err != nil {
		writeBackendError(response, err)
		return
	} else if limited {
		quota.Limit = strconv.FormatInt(limit, 10)
	}
	canCreate, err := api.mayCreateDrives(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	canAsk, err := api.signaturesAllowed(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	canTakeOut, err := api.takeoutAllowed(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	sharing, err := api.domainSharingPolicy(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	// The server's name, in the person's language (directory.OrganizationName).
	organizationName, err := api.directory.OrganizationName(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	outside, err := api.isOutside(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, fields, aboutWire{
		Kind:                       "drive#about",
		LeafenOrganization:         leafenOrganizationWire{Name: organizationName, Administrator: administers, Outside: outside},
		DomainSharingPolicy:        sharing,
		User:                       user(person.UserID, person.Name, person.Email, person),
		StorageQuota:               quota,
		CanCreateDrives:            canCreate,
		LeafenCanRequestSignatures: canAsk,
		// Whether the organization lets them export all of theirs (takeout.go).
		LeafenCanTakeOut:   canTakeOut,
		RootFolderID:       person.rootFolderID,
		FolderColorPalette: folderColors,
		AppInstalled:       true,
		MaxUploadSize:      strconv.FormatInt(UploadMost, 10),
		ExportFormats:      exportFormats(),
		// Files keep their own formats: nothing is turned into another on its way in.
		ImportFormats: map[string][]string{}, MaxImportSizes: map[string]string{},
		DriveThemes: themes(),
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
func exportFormats() map[string][]string {
	formats := map[string][]string{}
	for _, mimeType := range exportedTypes {
		if exports(mimeType, "") {
			formats[mimeType] = []string{"text/plain"}
		}
	}
	return formats
}

// themes are the looks a shared drive may take.
func themes() []driveThemeWire {
	list := make([]driveThemeWire, 0, len(driveThemes))
	for _, id := range slices.Sorted(maps.Keys(driveThemes)) {
		list = append(list, driveThemeWire{ID: id, ColorRgb: driveThemes[id]})
	}
	return list
}
