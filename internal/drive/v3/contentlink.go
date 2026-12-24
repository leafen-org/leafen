package v3

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/servedfiles"
)

// A file's content at an address of its own for a while, which a browser
// opens with no sign-in of its own: a picture, a PDF, a film or a sound
// shown as it arrives (and a film sought in by ranges), and a download
// that goes straight to the person's disk, with no copy of the whole file
// kept in the page first. The address is the person's for the file (and
// one of its versions, or its current one) and lasts an hour; each request
// asks again whether the person may still take its content.

// ContentPath is where content addresses answer, under the drive's own path.
const ContentPath = "/drive/content/"

// contentKey signs content addresses; a new one each time the server starts.
var contentKey = func() []byte {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return key
}()

const contentLife = time.Hour

// contentSignature signs an address with what it was asked through (through),
// so that the log tells an agent's reading from its person's.
func contentSignature(userID, fileID, revisionID, caller string, until int64) string {
	mac := hmac.New(sha256.New, contentKey)
	fmt.Fprintf(mac, "content|%s|%s|%s|%s|%d", userID, fileID, revisionID, caller, until)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

// contentLink answers POST files/{fileId}/contentLink (Leafen's): the
// file's content address — of a version when revisionId names one — for
// someone who may take its content.
func (api *API) contentLink(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	item, role, err := api.find(request.Context(), api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	if item.isFolder() || item.isShortcut() {
		writeForbidden(response, "fileNotDownloadable", "Only files with binary content can be downloaded.")
		return
	}
	revision := request.URL.Query().Get("revisionId")
	if !mayTakeVersion(item, role, revision) {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return
	}
	if revision != "" {
		var found bool
		if err := api.store.DB().QueryRowContext(request.Context(), `SELECT EXISTS (SELECT 1 FROM revisions WHERE id = ? AND file_id = ?)`,
			revision, item.ID).Scan(&found); err != nil || !found {
			writeError(response, http.StatusNotFound, "notFound", "Revision not found: "+revision+".")
			return
		}
	}
	now := time.Now()
	writeJSON(response, http.StatusOK, written(contentLinkWire{URL: contentAddress(person, item.ID, revision, now),
		ExpiresTime: now.Add(contentLife).UTC().Truncate(time.Second).Format(timeLayout)}))
}

// contentAddress is a person's address for a file's content, or a version's.
func contentAddress(person member, fileID, revision string, now time.Time) string {
	until := now.Add(contentLife).Unix()
	caller := person.askedThrough()
	return ContentPath + strings.Join([]string{person.UserID, fileID, revision, base64.RawURLEncoding.EncodeToString([]byte(caller)), strconv.FormatInt(until, 10),
		contentSignature(person.UserID, fileID, revision, caller, until)}, ".")
}

// contentByKey answers a content address: the bytes, with ranges, shown in
// place where nothing in them could run (servedfiles), or downloaded
// under the file's name, as they always are with ?download=1.
func (api *API) contentByKey(response http.ResponseWriter, request *http.Request) {
	fields := strings.Split(request.PathValue("key"), ".")
	if len(fields) != 6 {
		http.NotFound(response, request)
		return
	}
	userID, fileID, revision := fields[0], fields[1], fields[2]
	asked, err := base64.RawURLEncoding.DecodeString(fields[3])
	until, errUntil := strconv.ParseInt(fields[4], 10, 64)
	if errors.Join(err, errUntil) != nil || time.Now().Unix() > until ||
		!hmac.Equal([]byte(contentSignature(userID, fileID, revision, string(asked), until)), []byte(fields[5])) {
		writeError(response, http.StatusForbidden, "forbidden", "This address has lapsed; open the file again.")
		return
	}
	ctx := request.Context()
	caller, door := doorBy(string(asked))
	item, role, ok := api.addressed(response, request, userID, fileID, door)
	if !ok {
		return
	}
	played := revision == playedOnly
	if played && (!plays(item.MimeType) || !byPlayer(request)) || !played && !mayTakeVersion(item, role, revision) {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return
	}
	name, mimeType, when := item.Name, item.MimeType, item.Modified
	if revision == "" || played {
		revision = item.HeadRevision.String
	}
	var key string
	var original sql.NullString
	if err := api.store.DB().QueryRowContext(ctx, `SELECT blob, mime_type, modified_time, original_filename FROM revisions WHERE id = ? AND file_id = ?`,
		revision, item.ID).Scan(&key, &mimeType, &when, &original); err != nil {
		writeError(response, http.StatusNotFound, "notFound", "The file's content is missing.")
		return
	}
	if original.Valid && original.String != "" && revision != item.HeadRevision.String {
		name = original.String
	}
	content, ok := api.openKey(response, request, key)
	if !ok {
		return
	}
	defer content.Close()
	api.sawByAddress(userID, caller, item, request.URL.Query().Get("download") == "1")
	response.Header().Set("Cache-Control", "private, no-store")
	if err := servedfiles.ServeByAddress(response, request, servedFile(name, mimeType, when), !played && request.URL.Query().Get("download") == "1", content); err != nil {
		writeBackendError(response, err)
	}
}

// addressed is the file a signed address names, for whom it was made for
// (addressee) and the role they hold on it now, answering for itself where
// they may no longer act or see it; door is what of apps' places the request
// that gave the address showed, nil for none (place.go).
func (api *API) addressed(response http.ResponseWriter, request *http.Request, userID, fileID string, door *appDoor) (*file, string, bool) {
	person, ok := api.addressee(response, request, userID)
	if !ok {
		return nil, "", false
	}
	person.apps = door
	item, role, err := api.find(request.Context(), api.store.DB(), person, fileID, "reader")
	return item, role, api.answerFind(response, fileID, err)
}
