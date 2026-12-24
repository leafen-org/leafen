package v3

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"leafen.org/leafen/internal/drive/store"
	"leafen.org/leafen/internal/filenames"
	"leafen.org/leafen/internal/servedfiles"
	"leafen.org/leafen/internal/storedfiles"
)

// serveContent answers alt=media: an item's content, a range of it when
// asked, as the Drive API answers it.
func (api *API) serveContent(response http.ResponseWriter, request *http.Request, item *file, role string) {
	if item.isFolder() || item.isShortcut() {
		writeForbidden(response, "fileNotDownloadable",
			"Only files with binary content can be downloaded: a folder or a shortcut has none of its own.")
		return
	}
	if !mayTakeContent(item, role) {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return
	}
	served := servedFile(item.Name, item.MimeType, item.Modified)
	if !item.HeadRevision.Valid {
		servedfiles.ServeSignedIn(response, request, served, strings.NewReader(""))
		return
	}
	// Tagged with its version: the same address has another file's bytes
	// once the file is edited, and a browser asks again each time.
	served.Version = item.HeadRevision.String
	var key string
	if err := api.store.DB().QueryRowContext(request.Context(), `SELECT blob FROM revisions WHERE id = ?`,
		item.HeadRevision.String).Scan(&key); err != nil {
		writeBackendError(response, err)
		return
	}
	if content, ok := api.openKey(response, request, key); ok {
		defer content.Close()
		servedfiles.ServeSignedIn(response, request, served, content)
	}
}

// servedFile is a file, or a version of one, as servedfiles hands its bytes
// out: under its name as every file name is kept (filenames.Kept), one kept
// before that rule too, so a download's name never reads turned around.
func servedFile(name, mimeType, when string) servedfiles.File {
	modified, _ := time.Parse(timeLayout, when)
	return servedfiles.File{Name: filenames.Kept(name), Type: mimeType, Modified: modified}
}

// openKey opens stored bytes to answer, or answers that they can't be.
func (api *API) openKey(response http.ResponseWriter, request *http.Request, key string) (io.ReadSeekCloser, bool) {
	if api.files == nil {
		writeBackendError(response, errNoStoredFiles)
		return nil, false
	}
	reader, err := api.openContent(request.Context(), key)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, storedfiles.ErrKey) {
			writeError(response, http.StatusNotFound, "notFound", "The file's content is missing.")
			return nil, false
		}
		noteFailure(err)
		writeError(response, http.StatusServiceUnavailable, "backendError", "Backend Error")
		return nil, false
	}
	return reader, true
}

// putContent writes content into the drive's area of the stored files,
// with its MD5, which the API gives of a file.
func (api *API) putContent(request *http.Request, body io.Reader, size int64, mimeType, name string) (*content, error) {
	if api.files == nil {
		return nil, &apiError{status: http.StatusServiceUnavailable, reason: "backendError", message: "Backend Error"}
	}
	stored, err := api.putPieces(request.Context(), body, size)
	var tooLong *http.MaxBytesError
	switch {
	case errors.As(err, &tooLong):
		// Past the most its route takes (the server's body limits).
		return nil, &apiError{status: http.StatusRequestEntityTooLarge, reason: "uploadTooLarge", message: "The upload is larger than this server takes."}
	case errors.Is(err, storedfiles.ErrNoRoom):
		return nil, forbidden("storageQuotaExceeded", "The server's storage is full.")
	case errors.Is(err, storedfiles.ErrSize):
		return nil, invalid("The content's length isn't the length given.")
	case errors.Is(err, storedfiles.ErrNotServing):
		return nil, &apiError{status: http.StatusServiceUnavailable, reason: "backendError", message: "Backend Error"}
	case err != nil:
		return nil, err
	}
	if !stored.sentWhole(request.Header) {
		api.dropPieces(request.Context(), stored.pieces)
		return nil, invalid("The content isn't the one its X-Goog-Hash says: send it again.")
	}
	stored.mimeType, stored.originalName = mimeType, name
	return stored, nil
}

// sentWhole says whether a content is the one its client reckoned a checksum
// of, where it sent one, as the Drive API's clients do (X-Goog-Hash: crc32c=…
// or md5=…, in base64).
func (body *content) sentWhole(header http.Header) bool {
	for _, value := range header.Values("X-Goog-Hash") {
		for each := range strings.SplitSeq(value, ",") {
			kind, sum, _ := strings.Cut(strings.TrimSpace(each), "=")
			sent, err := base64.StdEncoding.DecodeString(sum)
			if err != nil {
				continue
			}
			if kind == "crc32c" && (len(sent) != 4 || binary.BigEndian.Uint32(sent) != body.crc32c) || kind == "md5" && hex.EncodeToString(sent) != body.md5 {
				return false
			}
		}
	}
	return true
}

// letGo lets go of bytes put in for a record that wasn't written.
func (api *API) letGo(request *http.Request, body *content) {
	if body != nil && api.files != nil {
		api.dropPieces(request.Context(), body.pieces)
	}
}

// Holds says whether the drive's records still point to bytes of its area
// of the stored files: the clean-up asks before letting them go. A piece is
// held while its record is, and a version written before the pieces holds
// its bytes whole; a copy's version holds the same; a resumable upload holds
// the pieces it has taken while it lasts, and so does one in one request; a
// file's small picture, and the copy a page on the web is drawn from, are held
// while the drive keeps one of its content.
func Holds(ctx context.Context, db *store.DB, key string) (bool, error) {
	if holding(key) {
		return true, nil
	}
	var held bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM revisions WHERE blob = ?)
		OR EXISTS (SELECT 1 FROM purged_revisions WHERE blob = ?)
		OR EXISTS (SELECT 1 FROM vault_revisions WHERE blob = ?)
		OR EXISTS (SELECT 1 FROM vault_export_files WHERE blob = ? AND blob <> '')
		OR EXISTS (SELECT 1 FROM chunks WHERE key = ?)
		OR EXISTS (SELECT 1 FROM upload_parts WHERE key = ?)
		OR EXISTS (SELECT 1 FROM thumbnails WHERE key = ?)
		OR EXISTS (SELECT 1 FROM seen_pages WHERE key = ?)
		OR EXISTS (SELECT 1 FROM published_copies WHERE key = ?)`, key, key, key, key, key, key, key, key, key).Scan(&held)
	return held, err
}

// StoredKeysQuery reads some of the keys Holds says are held, its one argument
// how many: contents' pieces, and the contents kept whole.
const StoredKeysQuery = `SELECT key FROM (SELECT key FROM chunks
	UNION ALL SELECT blob FROM revisions WHERE blob <> '' AND blob NOT LIKE '` + chunkedOf + `%') LIMIT ?`

// KeptQuery reads all of them, each with its size and its content's SHA-256:
// a piece is named by it, and a version kept whole knows it.
const KeptQuery = `SELECT key, size, hash FROM chunks
	UNION ALL SELECT blob, size, COALESCE(sha256_checksum, '') FROM revisions WHERE blob <> '' AND blob NOT LIKE '` + chunkedOf + `%'`

// CalledQuery is the name of a file a key's bytes are of, both its arguments
// the key.
const CalledQuery = `SELECT f.name FROM files f JOIN revisions r ON r.file_id = f.id WHERE r.blob = ? OR r.blob IN (
	SELECT '` + chunkedOf + `' || p.content_id FROM content_chunks p JOIN chunks c ON c.hash = p.hash WHERE c.key = ?) LIMIT 1`

// typeFor is the MIME type of content given none: by the name's extension,
// with the office formats the drive opens named whatever the system knows,
// and by its first bytes otherwise — the type alone, without the charset the
// system's table and the sniffing add to text ("text/plain", not "text/plain;
// charset=utf-8").
func typeFor(name string, head []byte) string {
	extension := strings.ToLower(path.Ext(name))
	if known, ok := officeTypes[extension]; ok {
		return known
	}
	if byName := mediaType(mime.TypeByExtension(extension)); byName != "" {
		return byName
	}
	if sniffed := mediaType(http.DetectContentType(head)); len(head) > 0 && sniffed != "" {
		return sniffed
	}
	return "application/octet-stream"
}

var officeTypes = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".doc":  "application/msword",
	".xls":  "application/vnd.ms-excel",
	".ppt":  "application/vnd.ms-powerpoint",
	".hwp":  "application/x-hwp",
	".hwpx": "application/hwp+zip",
	".pdf":  "application/pdf",
	".md":   "text/markdown",
	".csv":  "text/csv",
}
