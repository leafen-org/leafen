package v3

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// TakeoutPath answers a person's whole drive as one zip to download, as
// Google Takeout exports Drive: what they own in My Drive, out of the trash,
// in its folders, each file's current content, under "Takeout/Drive". Where the
// organization keeps its people from exporting (takeoutAllowed), neither the
// zip nor an address for it is given, nor one given before it did.
const TakeoutPath = "/drive/takeout/v1/archive"

func (api *API) takeout(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	if !api.mayTakeOut(response, request, person) {
		return
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT f.id, COALESCE(f.parent_id, ''), f.name, f.mime_type, COALESCE(r.blob, ''), f.modified_time
		FROM files f LEFT JOIN revisions r ON r.id = f.head_revision_id
		WHERE f.owner_id = ? AND f.drive_id IS NULL AND f.trashed = 0 AND f.id <> ?`, person.UserID, person.rootFolderID)
	if err != nil {
		writeBackendError(response)
		return
	}
	var entries []*zipEntry
	for rows.Next() {
		entry := &zipEntry{}
		if err := rows.Scan(&entry.id, &entry.parent, &entry.name, &entry.mimeType, &entry.blob, &entry.modified); err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		entries = append(entries, entry)
	}
	rows.Close()
	api.saw(person, nil, eventTakeout, map[string]any{"files": len(entries)})
	top, missed := "Takeout/Drive/", "Files not exported.txt"
	if strings.HasPrefix(api.languageOf(ctx, person.UserID), "ko") {
		top, missed = "Takeout/드라이브/", "내보내지 못한 파일.txt"
	}
	api.zipOut(ctx, response, entries, "takeout-"+archiveStamp()+".zip", top, missed)
}

// mayTakeOut answers for a person the organization keeps from exporting.
func (api *API) mayTakeOut(response http.ResponseWriter, request *http.Request, person member) bool {
	allowed, err := api.takeoutAllowed(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return false
	}
	if !allowed {
		writeForbidden(response, "domainPolicy", "The domain administrators don't let you export your data.")
	}
	return allowed
}

// takeoutKey signs the addresses an export downloads from; a new one each
// time the server starts.
var takeoutKey = func() []byte {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return key
}()

const takeoutLife = 10 * time.Minute

func takeoutSignature(userID string, until int64) string {
	mac := hmac.New(sha256.New, takeoutKey)
	fmt.Fprintf(mac, "takeout|%s|%d", userID, until)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// prepareTakeout gives the signed-in person an address to download their
// export from for ten minutes, which a browser opens with no sign-in of its
// own, so the archive goes straight to the person's disk.
func (api *API) prepareTakeout(response http.ResponseWriter, request *http.Request, person member) {
	if !api.mayTakeOut(response, request, person) {
		return
	}
	until := time.Now().Add(takeoutLife).Unix()
	key := person.UserID + "." + strconv.FormatInt(until, 10) + "." + takeoutSignature(person.UserID, until)
	writeJSON(response, http.StatusOK, map[string]any{"downloadUrl": TakeoutPath + "/" + key, "expiresTime": time.Unix(until, 0).UTC().Format(timeLayout)})
}

// takeoutByKey answers an export's signed address.
func (api *API) takeoutByKey(response http.ResponseWriter, request *http.Request) {
	fields := strings.Split(request.PathValue("key"), ".")
	if len(fields) != 3 {
		http.NotFound(response, request)
		return
	}
	until, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || time.Now().Unix() > until || !hmac.Equal([]byte(takeoutSignature(fields[0], until)), []byte(fields[2])) {
		writeError(response, http.StatusForbidden, "forbidden", "This download address has lapsed; ask for a new one.")
		return
	}
	ctx := request.Context()
	if api.checks.MayAct != nil {
		if may, err := api.checks.MayAct(ctx, fields[0]); err != nil || !may {
			writeError(response, http.StatusForbidden, "forbidden", "The user does not have access to the drive.")
			return
		}
	}
	person := member{}
	person.UserID = fields[0]
	if err := api.store.DB().QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, person.UserID).Scan(
		&person.organizationID, &person.rootFolderID); err != nil {
		http.NotFound(response, request)
		return
	}
	api.takeout(response, request, person)
}
