package v3

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/servedfiles"
)

// A file a matter's search found is downloaded as every file of the drive
// is: at an address of its own for a while, which the browser takes straight
// to the disk, with no copy of the whole file in the administrator's page.
// The address is one administrator's, for that file of that matter, and
// lasts as an export's does; each request asks again whether they still
// administer the server and the matter is open.

// VaultFoundPath is where a found file is downloaded, at a signed address.
const VaultFoundPath = VaultRoot + "found/"

func foundSignature(matter, fileID, userID string, until int64) string {
	mac := hmac.New(sha256.New, takeoutKey)
	fmt.Fprintf(mac, "found|%s|%s|%s|%d", matter, fileID, userID, until)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// foundContent is what a matter's search can find of a file, kept or deleted
// for good: its name, type, time and content.
func (api *API) foundContent(ctx context.Context, id string) (name, mimeType, modified, blob string, err error) {
	var drive string
	err = api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(f.drive_id, ''), f.name, f.mime_type, f.modified_time,
			COALESCE((SELECT r.blob FROM revisions r WHERE r.id = f.head_revision_id), '') FROM files f WHERE f.id = ?1
		UNION ALL SELECT COALESCE(f.drive_id, ''), f.name, f.mime_type, f.modified_time,
			COALESCE((SELECT r.blob FROM purged_revisions r WHERE r.id = f.head_revision_id), '') FROM purged_files f WHERE f.id = ?1 LIMIT 1`, id).
		Scan(&drive, &name, &mimeType, &modified, &blob)
	if err == nil && blob == "" {
		err = notFound(id)
	}
	if err == nil {
		// One of an app passed on is no matter's to read until it is taken back.
		without, unread := api.handedPlaces(ctx, api.store.DB(), "")
		if err = unread; err == nil && inHanded(without, drive) {
			err = notFound(id)
		}
	}
	if err != nil {
		return "", "", "", "", err
	}
	return name, mimeType, modified, blob, err
}

// linkFound answers POST matters/{matter}/files/{fileId}/link: the address
// the found file downloads at.
func (api *API) linkFound(response http.ResponseWriter, request *http.Request, person member) {
	ctx, id := request.Context(), request.PathValue("fileId")
	matter, err := api.matterOf(ctx, request.PathValue("matter"), true)
	if err != nil {
		writeFailure(response, err)
		return
	}
	name, _, _, _, err := api.foundContent(ctx, id)
	if err != nil {
		writeFailure(response, notFound(id))
		return
	}
	api.tellLog(ctx, "VIEW_MATTER_FILE", "MATTER_NAME", matter.Name, "FILE_NAME", name)
	until := time.Now().Add(takeoutLife).Unix()
	writeJSON(response, http.StatusOK, written(downloadLinkWire{Expires: time.Unix(until, 0).UTC().Format(timeLayout),
		URL: VaultFoundPath + strings.Join([]string{matter.ID, id, person.UserID, strconv.FormatInt(until, 10),
			foundSignature(matter.ID, id, person.UserID, until)}, ".")}))
}

// foundByKey answers a found file's signed address: its content, downloaded.
func (api *API) foundByKey(response http.ResponseWriter, request *http.Request) {
	fields := strings.Split(request.PathValue("key"), ".")
	if len(fields) != 5 {
		http.NotFound(response, request)
		return
	}
	until, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || time.Now().Unix() > until || !hmac.Equal([]byte(foundSignature(fields[0], fields[1], fields[2], until)), []byte(fields[4])) {
		writeError(response, http.StatusForbidden, "forbidden", "This download address has lapsed; ask for a new one.")
		return
	}
	ctx := request.Context()
	if api.checks.Administrator != nil {
		if administers, err := api.checks.Administrator(ctx, fields[2]); err != nil || !administers {
			writeError(response, http.StatusForbidden, "forbidden", "Not Authorized to access this resource/api")
			return
		}
	}
	if _, err := api.matterOf(ctx, fields[0], true); err != nil {
		writeFailure(response, err)
		return
	}
	name, mimeType, modified, blob, err := api.foundContent(ctx, fields[1])
	if err != nil {
		writeFailure(response, notFound(fields[1]))
		return
	}
	content, ok := api.openKey(response, request, blob)
	if !ok {
		return
	}
	defer content.Close()
	_ = servedfiles.ServeByAddress(response, request, servedFile(name, mimeType, modified), true, content)
}
