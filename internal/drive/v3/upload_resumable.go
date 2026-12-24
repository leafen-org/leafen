package v3

// The Drive API's resumable upload (upload.go): a session opened with the
// file's resource, its content then sent in one request or many, each piece
// kept as it arrives until the content is whole; a session a week old goes.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/storedfiles"
)

// uploadKept is how long a resumable upload's session lasts, as the Drive API's
// does: a week, after which its pieces go.
const uploadKept = 7 * 24 * time.Hour

// uploadPartMost is the most of a resumable upload's content kept as one part.
const uploadPartMost = 64 << 20

// startResumable opens a resumable upload session and answers its address.
func (api *API) startResumable(response http.ResponseWriter, request *http.Request, person member) {
	var wanted metadata
	raw, err := io.ReadAll(io.LimitReader(request.Body, bodyMost+1))
	if err == nil {
		err = readJSON(bytes.NewReader(raw), &wanted)
	}
	if err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	var length any
	declared := int64(-1)
	if text := request.Header.Get("X-Upload-Content-Length"); text != "" {
		parsed, err := strconv.ParseInt(text, 10, 64)
		if err != nil || parsed < 0 {
			writeInvalid(response, "Invalid X-Upload-Content-Length.")
			return
		}
		length, declared = parsed, parsed
	}
	if err := api.roomBeforeUpload(request.Context(), person, id, wanted.Parents, declared); err != nil {
		writeFailure(response, err)
		return
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}")
	}
	session := NewID()
	if _, err := api.store.DB().ExecContext(request.Context(), `INSERT INTO uploads (id, user_id, file_id, metadata,
		content_type, content_length, created_time) VALUES (?, ?, ?, ?, ?, ?, ?)`, session, person.UserID,
		nullIfEmpty(id), string(raw), mediaType(request.Header.Get("X-Upload-Content-Type")), length, Now()); err != nil {
		writeBackendError(response, err)
		return
	}
	address := *request.URL
	values := address.Query()
	values.Set("uploadType", "resumable")
	values.Set("upload_id", session)
	address.RawQuery = values.Encode()
	// The session's address in full, as the Drive API gives it: clients take it as it
	// comes.
	response.Header().Set("Location", person.origin+address.RequestURI())
	response.Header().Set("X-GUploader-UploadID", session)
	response.WriteHeader(http.StatusOK)
}

// resumeUpload takes a resumable upload's next bytes, or says how many it
// has: 308 until the content is whole, then the item's resource.
func (api *API) resumeUpload(response http.ResponseWriter, request *http.Request, person member, session string) {
	ctx := request.Context()
	var owner, raw, contentType string
	var fileID sql.NullString
	var length sql.NullInt64
	var received int64
	err := api.store.DB().QueryRowContext(ctx, `SELECT user_id, file_id, metadata, content_type, content_length, received
		FROM uploads WHERE id = ?`, session).Scan(&owner, &fileID, &raw, &contentType, &length, &received)
	if errors.Is(err, sql.ErrNoRows) || err == nil && owner != person.UserID {
		writeError(response, http.StatusNotFound, "notFound", "No upload session "+session+".")
		return
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if whole, in := api.takePart(response, request, session, received, length); in {
		api.wholeUpload(response, request, person, session, fileID.String, raw, contentType, whole)
	}
}

// wholeUpload makes the item of a session whose content is all in.
func (api *API) wholeUpload(response http.ResponseWriter, request *http.Request, person member, session, fileID, raw, contentType string, length int64) {
	ctx := request.Context()
	var wanted metadata
	if err := json.Unmarshal([]byte(raw), &wanted); err != nil {
		writeBackendError(response, err)
		return
	}
	parts, err := api.uploadParts(ctx, session)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	in := &partsReader{ctx: ctx, api: api, parts: parts}
	defer in.Close()
	head, err := in.head(512)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	name := ""
	if wanted.Name != nil {
		name = *wanted.Name
	}
	mimeType := contentType
	if wanted.MimeType != nil && *wanted.MimeType != "" {
		mimeType = *wanted.MimeType
	}
	guessed := mimeType == "" || mimeType == "application/octet-stream"
	if guessed {
		mimeType = typeFor(name, head)
	}
	body, err := api.putContent(request, in, length, mimeType, name)
	if err != nil {
		writeFailure(response, err)
		return
	}
	body.guessed = guessed
	api.dropUpload(context.WithoutCancel(ctx), session, parts)
	api.finishUpload(response, request, person, fileID, wanted, body)
}

// takePart keeps the next bytes of a session that has received bytes of a
// content length long (if it is known), and answers the content's length
// once all of it is in. Otherwise it has written the request's answer: 308
// with what the session has, or why the bytes weren't taken.
func (api *API) takePart(response http.ResponseWriter, request *http.Request, session string, received int64, length sql.NullInt64) (int64, bool) {
	ctx := request.Context()
	start, end, total, err := contentRange(request.Header.Get("Content-Range"), request.ContentLength)
	if err != nil {
		writeInvalid(response, "Invalid Content-Range.")
		return 0, false
	}
	if total >= 0 {
		length = sql.NullInt64{Int64: total, Valid: true}
	}
	// Bytes past the content's length are no part of it: the session ends,
	// as what it holds can't be made the content it named.
	if length.Valid && (received > length.Int64 || start >= 0 && end >= length.Int64) {
		if parts, err := api.uploadParts(ctx, session); err == nil {
			api.dropUpload(context.WithoutCancel(ctx), session, parts)
		}
		writeInvalid(response, "The content is longer than its given length.")
		return 0, false
	}
	if start >= 0 {
		if start != received {
			incomplete(response, request, received)
			return 0, false
		}
		if api.files == nil {
			writeFailure(response, &apiError{status: http.StatusServiceUnavailable, reason: "backendError", message: "Backend Error"})
			return 0, false
		}
		// Kept uploadPartMost at a time, each part whole or not at all: a content
		// sent in one request and cut short goes on from its last whole part.
		for left := end - start + 1; left > 0; {
			size := min(left, uploadPartMost)
			stored, err := api.files.Put(ctx, io.LimitReader(request.Body, size), size)
			var tooLong *http.MaxBytesError
			switch {
			case errors.As(err, &tooLong):
				writeError(response, http.StatusRequestEntityTooLarge, "uploadTooLarge", "The upload is larger than this server takes.")
				return 0, false
			case errors.Is(err, storedfiles.ErrNoRoom):
				writeFailure(response, forbidden("storageQuotaExceeded", "The server's storage is full."))
				return 0, false
			case errors.Is(err, storedfiles.ErrSize):
				incomplete(response, request, received)
				return 0, false
			case err != nil:
				writeBackendError(response, err)
				return 0, false
			}
			_, err = api.store.DB().ExecContext(ctx, `INSERT INTO upload_parts (upload_id, offset, key, size) VALUES (?, ?, ?, ?)`,
				session, received, stored.Key, size)
			if err == nil {
				_, err = api.store.DB().ExecContext(ctx, `UPDATE uploads SET received = ?, content_length = ? WHERE id = ?`,
					received+size, nullLength(length), session)
			}
			if err != nil {
				_ = api.files.Delete(context.WithoutCancel(ctx), stored.Key)
				writeBackendError(response, err)
				return 0, false
			}
			received, left = received+size, left-size
		}
	}
	if !length.Valid || received < length.Int64 {
		incomplete(response, request, received)
		return 0, false
	}
	return length.Int64, true
}

func nullLength(length sql.NullInt64) any {
	if length.Valid {
		return length.Int64
	}
	return nil
}

// incomplete answers 308 with the bytes the session has, or, to a client
// that says it takes no 308 (the Drive API's for Go, as 308 came to mean a
// redirect), 200 with the 308 in a header, as the API does.
func incomplete(response http.ResponseWriter, request *http.Request, received int64) {
	if received > 0 {
		response.Header().Set("Range", fmt.Sprintf("bytes=0-%d", received-1))
	}
	response.Header().Set("Content-Length", "0")
	if strings.EqualFold(request.Header.Get("X-GUploader-No-308"), "yes") {
		response.Header().Set("X-Http-Status-Code-Override", "308")
		response.WriteHeader(http.StatusOK)
		return
	}
	response.WriteHeader(http.StatusPermanentRedirect)
}

// contentRange reads Content-Range: "bytes a-b/total", "bytes a-b/*",
// "bytes */total" or "bytes */*" (start -1 when no bytes come), or no
// header, the whole content in one request. total is -1 when unknown.
func contentRange(header string, length int64) (start, end, total int64, err error) {
	if header == "" {
		if length < 0 {
			return 0, 0, 0, errors.New("no length")
		}
		if length == 0 {
			return -1, -1, 0, nil
		}
		return 0, length - 1, length, nil
	}
	spec, ok := strings.CutPrefix(header, "bytes ")
	if !ok {
		return 0, 0, 0, errors.New("not bytes")
	}
	span, size, ok := strings.Cut(spec, "/")
	if !ok {
		return 0, 0, 0, errors.New("no total")
	}
	total = -1
	if size != "*" {
		if total, err = strconv.ParseInt(size, 10, 64); err != nil || total < 0 {
			return 0, 0, 0, errors.New("bad total")
		}
	}
	if span == "*" {
		return -1, -1, total, nil
	}
	from, to, ok := strings.Cut(span, "-")
	if !ok {
		return 0, 0, 0, errors.New("bad span")
	}
	if start, err = strconv.ParseInt(from, 10, 64); err != nil {
		return 0, 0, 0, err
	}
	if end, err = strconv.ParseInt(to, 10, 64); err != nil || end < start || total >= 0 && end >= total {
		return 0, 0, 0, errors.New("bad span")
	}
	return start, end, total, nil
}

type uploadPart struct {
	key  string
	size int64
}

// uploadParts are a session's pieces in order.
func (api *API) uploadParts(ctx context.Context, session string) ([]uploadPart, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT key, size FROM upload_parts WHERE upload_id = ? ORDER BY offset`, session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var parts []uploadPart
	for rows.Next() {
		var part uploadPart
		if err := rows.Scan(&part.key, &part.size); err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	return parts, rows.Err()
}

// dropUpload forgets a session and lets its pieces go.
func (api *API) dropUpload(ctx context.Context, session string, parts []uploadPart) {
	if _, err := api.store.DB().ExecContext(ctx, `DELETE FROM uploads WHERE id = ?`, session); err != nil {
		return
	}
	for _, part := range parts {
		_ = api.files.Delete(ctx, part.key)
	}
}

// dropOldUploads lets go of the sessions a week old, unfinished.
func (api *API) dropOldUploads(ctx context.Context, now time.Time) error {
	// An import's archives go with the import (forgetImports).
	return api.dropUploads(ctx, `created_time < ? AND NOT EXISTS (SELECT 1 FROM import_archives a WHERE a.upload_id = uploads.id)`,
		now.Add(-uploadKept).UTC().Format(timeLayout))
}

// dropUploads lets go of the sessions a condition names, with their pieces.
func (api *API) dropUploads(ctx context.Context, condition string, args ...any) error {
	old, err := idsOf(ctx, api.store.DB(), `SELECT id FROM uploads WHERE `+condition, args...)
	if err != nil {
		return err
	}
	for _, session := range old {
		parts, err := api.uploadParts(ctx, session)
		if err != nil {
			return err
		}
		api.dropUpload(ctx, session, parts)
	}
	return nil
}

// partsReader reads a session's pieces one after another, as one content.
type partsReader struct {
	ctx   context.Context
	api   *API
	parts []uploadPart
	open  storedfiles.Reader
	ahead []byte
}

// head is the content's first bytes, which it still reads after.
func (reader *partsReader) head(size int) ([]byte, error) {
	buffer := make([]byte, size)
	n, err := io.ReadFull(reader, buffer)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	reader.ahead = buffer[:n]
	return append([]byte(nil), buffer[:n]...), nil
}

func (reader *partsReader) Read(buffer []byte) (int, error) {
	if len(reader.ahead) > 0 {
		n := copy(buffer, reader.ahead)
		reader.ahead = reader.ahead[n:]
		return n, nil
	}
	for {
		if reader.open == nil {
			if len(reader.parts) == 0 {
				return 0, io.EOF
			}
			open, err := reader.api.files.Open(reader.ctx, reader.parts[0].key)
			if err != nil {
				return 0, err
			}
			reader.open, reader.parts = open, reader.parts[1:]
		}
		n, err := reader.open.Read(buffer)
		if errors.Is(err, io.EOF) {
			reader.open.Close()
			reader.open = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (reader *partsReader) Close() error {
	if reader.open != nil {
		return reader.open.Close()
	}
	return nil
}
