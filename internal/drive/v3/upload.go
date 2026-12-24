package v3

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
)

// upload answers files.create and files.update with content, by the Drive API's
// three ways (uploadType): media, the content alone; multipart, the resource
// and the content in one request; resumable, a session the content arrives in,
// in one request or many.
func (api *API) upload(response http.ResponseWriter, request *http.Request, person member) {
	values := request.URL.Query()
	if values.Get("upload_id") != "" {
		api.resumeUpload(response, request, person, values.Get("upload_id"))
		return
	}
	switch values.Get("uploadType") {
	case "media":
		api.uploadMedia(response, request, person)
	case "multipart":
		api.uploadMultipart(response, request, person)
	case "resumable":
		api.startResumable(response, request, person)
	default:
		writeInvalid(response, "Invalid uploadType value.")
	}
}

// mediaType is a Content-Type without its parameters.
func mediaType(header string) string {
	parsed, _, err := mime.ParseMediaType(header)
	if err != nil {
		return ""
	}
	return parsed
}

// uploadMedia takes the content alone, of its given length or, sent in
// chunks as the Drive API also takes it, of all the request holds.
func (api *API) uploadMedia(response http.ResponseWriter, request *http.Request, person member) {
	if err := api.roomBeforeUpload(request.Context(), person, request.PathValue("fileId"), nil, request.ContentLength); err != nil {
		writeFailure(response, err)
		return
	}
	reader := bufio.NewReader(request.Body)
	head, _ := reader.Peek(512)
	mimeType := mediaType(request.Header.Get("Content-Type"))
	guessed := mimeType == "" || mimeType == "application/octet-stream"
	if guessed {
		mimeType = typeFor("", head)
	}
	body, err := api.putContent(request, reader, request.ContentLength, mimeType, "")
	if err != nil {
		writeFailure(response, err)
		return
	}
	body.guessed = guessed
	api.finishUpload(response, request, person, request.PathValue("fileId"), metadata{}, body)
}

func (api *API) uploadMultipart(response http.ResponseWriter, request *http.Request, person member) {
	kind, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(kind, "multipart/") || params["boundary"] == "" {
		writeInvalid(response, "A multipart upload needs a multipart/related body.")
		return
	}
	read := &counted{Reader: request.Body}
	parts := multipart.NewReader(read, params["boundary"])
	first, err := parts.NextPart()
	if err != nil {
		writeInvalid(response, "The multipart body has no parts.")
		return
	}
	var wanted metadata
	if err := readJSON(first, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	media, err := parts.NextPart()
	if err != nil {
		writeInvalid(response, "The multipart body has no media part.")
		return
	}
	declared := int64(-1)
	if request.ContentLength >= 0 {
		declared = max(0, request.ContentLength-read.read)
	}
	if err := api.roomBeforeUpload(request.Context(), person, request.PathValue("fileId"), wanted.Parents, declared); err != nil {
		writeFailure(response, err)
		return
	}
	// The content's length isn't given in a part: it goes in as it arrives.
	reader := bufio.NewReader(media)
	head, _ := reader.Peek(512)
	name := ""
	if wanted.Name != nil {
		name = *wanted.Name
	}
	mimeType := mediaType(media.Header.Get("Content-Type"))
	if wanted.MimeType != nil && *wanted.MimeType != "" {
		mimeType = *wanted.MimeType
	}
	guessed := mimeType == "" || mimeType == "application/octet-stream"
	if guessed {
		mimeType = typeFor(name, head)
	}
	body, err := api.putContent(request, reader, -1, mimeType, name)
	if err != nil {
		writeFailure(response, err)
		return
	}
	body.guessed = guessed
	api.finishUpload(response, request, person, request.PathValue("fileId"), wanted, body)
}

// finishUpload writes the record of content put in — a new item, or a new
// version of an item — and answers its resource; when the record can't be
// written, the bytes are let go of.
func (api *API) finishUpload(response http.ResponseWriter, request *http.Request, person member, id string, wanted metadata, body *content) {
	ctx := request.Context()
	values := request.URL.Query()
	wanted.ask(values)
	// New content and a move between folders go together, as Google's
	// files.update takes them on its upload path too.
	written, err := api.writeUpload(ctx, person, id, wanted, body, values.Get("addParents"), values.Get("removeParents"))
	if err != nil {
		api.letGo(request, body)
		writeFailure(response, err)
		return
	}
	api.answerUpdated(response, request, person, written, wanted)
}

func (api *API) writeUpload(ctx context.Context, person member, id string, wanted metadata, body *content, addParents, removeParents string) (string, error) {
	return api.writeUploadAfter(ctx, person, id, wanted, body, addParents, removeParents, nil)
}

// writeUploadAfter is writeUpload with what else is done, in the same write, of
// an item that had content before, told it as it was (after, nil for nothing).
func (api *API) writeUploadAfter(ctx context.Context, person member, id string, wanted metadata, body *content, addParents, removeParents string,
	after func(ctx context.Context, tx *sql.Tx, person member, was *file) error) (string, error) {
	if err := api.takeThumbnail(ctx, &wanted, id, body); err != nil {
		return "", err
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	added := body.size
	if wanted.words && body.guessed {
		body.mimeType = "text/plain"
	}
	// What the content was called where it came from is its version's name,
	// and no name for the file itself.
	if wanted.OriginalFilename != nil && *wanted.OriginalFilename != "" {
		if id == "" && wanted.Name == nil {
			wanted.Name = new(nameOr("", body.mimeType))
		}
		body.originalName = *wanted.OriginalFilename
	}
	if id == "" {
		if wanted.words && wanted.Name != nil {
			if err := wordsMade(*wanted.Name, body.mimeType); err != nil {
				return "", err
			}
		}
		if body.originalName == "" && wanted.Name != nil {
			body.originalName = *wanted.Name
		}
		if id, err = api.insertFile(ctx, tx, person, wanted, body); err != nil {
			return "", err
		}
	} else {
		item, role, err := api.find(ctx, tx, person, id, "reader")
		switch {
		case errors.Is(err, errNotFound):
			return "", notFound(id)
		case errors.Is(err, errInsufficient):
			return "", forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
		case err != nil:
			return "", err
		}
		if wanted.words && atLeast(role, "writer") {
			given := body.mimeType
			if body.guessed {
				given = ""
			}
			if err := api.wordsWritten(ctx, tx, item, given); err != nil {
				return "", err
			}
		}
		// New content whose type the request didn't give keeps the file's
		// own: a Markdown file written again as bytes stays Markdown.
		if body.guessed && item.MimeType != "" && item.MimeType != "application/octet-stream" {
			body.mimeType = item.MimeType
		}
		if wanted.MimeType == nil && body.mimeType != "" && body.mimeType != item.MimeType && body.mimeType != "application/octet-stream" {
			wanted.MimeType = &body.mimeType
		}
		if item.Size.Valid {
			added -= item.Size.Int64
		}
		// Content that says no name of its own came under the one the file has
		// now, whatever the file is called later.
		if body.originalName == "" {
			body.originalName = item.Name
		}
		if err := api.applyUpdate(ctx, tx, person, item, role, wanted, addParents, removeParents, body); err != nil {
			return "", err
		}
		if after != nil {
			if err := after(ctx, tx, person, item); err != nil {
				return "", err
			}
		}
	}
	if err := api.roomFor(ctx, tx, id, added); err != nil {
		return "", err
	}
	return id, tx.Commit()
}
