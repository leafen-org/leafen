package v3

import (
	"context"
	"database/sql"
	"strings"
)

// The WebDAV drive app's old address, whose place the drive took: its
// "Files" part leads to the same folders in the drive's WebDAV door — "My
// files" to My Drive, "Shared files" to the shared drive its files went to
// — in the language the old path was in; "Pages" and the rest are gone.

var (
	webdavAppFiles  = []string{"Files", "파일"}
	webdavAppMine   = []string{"My files", "내 파일"}
	webdavAppShared = []string{"Shared files", "공유 파일"}
)

// MovedAddress is where a path below the app's old address goes now, or
// gone. The person the request named, "" for none, is led into the shared
// drive their organization's shared folder became when it is the one such
// drive they are a member of; anyone else to the list of shared drives. A
// nil API, while the drive's file is under maintenance, leads there too.
func (api *API) MovedAddress(ctx context.Context, userID string, path []string) (string, bool) {
	if len(path) == 0 {
		return DavRoot, false
	}
	if !named(webdavAppFiles, path[0]) {
		return "", true
	}
	if len(path) == 1 {
		return DavRoot, false
	}
	// The old names say the language: Korean ones lead to the Korean names.
	language := 0
	if strings.EqualFold(path[1], webdavAppMine[1]) || strings.EqualFold(path[1], webdavAppShared[1]) ||
		!named(webdavAppMine, path[1]) && !named(webdavAppShared, path[1]) && strings.EqualFold(path[0], webdavAppFiles[1]) {
		language = 1
	}
	rest := path[2:]
	switch {
	case named(webdavAppMine, path[1]):
		return davHref(append([]string{myDriveNames[language]}, rest...), len(rest) == 0), false
	case named(webdavAppShared, path[1]):
		if name, ok := api.carriedDriveName(ctx, userID); ok {
			return davHref(append([]string{drivesNames[language], name}, rest...), len(rest) == 0), false
		}
		return davHref([]string{drivesNames[language]}, true), false
	}
	return DavRoot, false
}

// carriedDriveName is the name the person sees of the one shared drive a
// shared folder of the app became among those they are a member of.
func (api *API) carriedDriveName(ctx context.Context, userID string) (string, bool) {
	if api == nil || userID == "" {
		return "", false
	}
	db := api.store.DB()
	person := member{}
	person.UserID = userID
	if err := db.QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, userID).
		Scan(&person.organizationID, &person.rootFolderID); err != nil {
		return "", false
	}
	drives, err := api.davDrives(ctx, db, person)
	if err != nil {
		return "", false
	}
	found := ""
	for _, drive := range drives {
		var carried bool
		err := db.QueryRowContext(ctx, `SELECT COALESCE(origin_source, '') = ? FROM files WHERE id = ?`, carriedFromWebDAVApp, drive.item.ID).Scan(&carried)
		if err != nil && err != sql.ErrNoRows {
			return "", false
		}
		if carried {
			if found != "" {
				return "", false
			}
			found = drive.name
		}
	}
	return found, found != ""
}
