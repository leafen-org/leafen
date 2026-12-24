package v3

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// files.download as the Drive API has it: an operation whose answer is the
// address the content downloads from. The API lets one go on turning a document
// into another type after it answers; the drive keeps files as they are, so its
// operations are done when they are given. An operation's name holds what it is
// of — the file, the version, the type and when it ends — and asking for it
// again looks again whether the asker may take the content.

const operationLife = 24 * time.Hour

// downloadFile answers files.download: the content of a file, or of its
// version revisionId, as it is or (mimeType text/plain) its text, as
// files.export gives it.
func (api *API) downloadFile(response http.ResponseWriter, request *http.Request, person member) {
	values := request.URL.Query()
	until := time.Now().Add(operationLife).Unix()
	api.answerOperation(response, request, person, request.PathValue("fileId"), values.Get("revisionId"), values.Get("mimeType"), until)
}

// getOperation answers operations.get.
func (api *API) getOperation(response http.ResponseWriter, request *http.Request, person member) {
	name := strings.TrimPrefix(request.PathValue("name"), "operations/")
	held, err := base64.RawURLEncoding.DecodeString(name)
	parts := strings.Split(string(held), "\n")
	if err != nil || len(parts) != 4 {
		writeError(response, http.StatusNotFound, "notFound", "Operation not found: "+name+".")
		return
	}
	until, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil || time.Now().Unix() > until {
		writeError(response, http.StatusNotFound, "notFound", "Operation not found: "+name+".")
		return
	}
	api.answerOperation(response, request, person, parts[0], parts[1], parts[2], until)
}

func (api *API) answerOperation(response http.ResponseWriter, request *http.Request, person member, id, revision, mimeType string, until int64) {
	ctx := request.Context()
	item, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	if item.isFolder() || item.isShortcut() || !item.HeadRevision.Valid {
		writeForbidden(response, "fileNotDownloadable", "Only files with binary content can be downloaded.")
		return
	}
	if !mayTakeVersion(item, role, revision) {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return
	}
	address := ""
	if mimeType == "" || mimeType == item.MimeType {
		if revision != "" {
			if _, err := scanRevision(api.store.DB().QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, item.ID, revision)); err != nil {
				writeError(response, http.StatusNotFound, "notFound", "Revision not found: "+revision+".")
				return
			}
		}
		address = person.origin + contentAddress(person, item.ID, revision, time.Now()) + "?download=1"
	} else if mimeType == "text/plain" && revision == "" && exports(item.MimeType, item.Name) {
		address = person.origin + Root + "files/" + url.PathEscape(item.ID) + "/export?mimeType=text/plain"
	} else {
		writeError(response, http.StatusBadRequest, "badRequest", "The requested conversion is not supported.")
		return
	}
	name := base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{item.ID, revision, mimeType, strconv.FormatInt(until, 10)}, "\n")))
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, operationWire{Name: name, Done: true,
		Metadata: operationTypeWire{Type: "type.googleapis.com/google.apps.drive.v3.DownloadFileMetadata"},
		Response: downloadFileResponseWire{Type: "type.googleapis.com/google.apps.drive.v3.DownloadFileResponse", DownloadURI: address,
			PartialDownloadAllowed: mimeType != "text/plain" || mimeType == item.MimeType}})
}
