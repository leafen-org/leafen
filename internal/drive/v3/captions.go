package v3

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/filetext"
	"leafen.org/leafen/internal/servedfiles"
)

// A film's caption tracks, as the original's "Manage caption tracks": files
// of timed words, SubRip or WebVTT, its editors attach to it, each in a
// language and with a title if they give one, which the player of whoever
// may see the film shows while it is on. Leafen's resource beside Google's (Google Drive
// has them, its API doesn't); kept beside the film, not in it, as its
// comments are, and gone with it.

// captionLimit is the most a track's file may hold.
const captionLimit = 1 << 20

// captionTitleLimit is the longest a track's title may be, as the original's box allows.
const captionTitleLimit = 100

func (api *API) captionRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle("POST "+Root+"files/{fileId}/captions", api.createCaption)
	handle("PATCH "+Root+"files/{fileId}/captions/{captionId}", api.updateCaption)
	handle("DELETE "+Root+"files/{fileId}/captions/{captionId}", api.deleteCaption)
}

type captionInput struct {
	Language *string `json:"language"`
	Name     *string `json:"name"`
	// Whether viewers' players show it, as the original's "Enabled".
	Enabled *bool `json:"enabled"`
	// The track's file: one in the drive the person may take, or its text with its name.
	SourceFileID string  `json:"sourceFileId"`
	Content      *string `json:"content"`
	FileName     string  `json:"fileName"`
}

// captionSelect reads tracks (c) with whose they are, in one read.
const captionSelect = `SELECT c.id, c.language, c.name, c.file_name, c.format, c.enabled, c.author_id, c.created_time, c.modified_time,
	COALESCE(m.display_name, ''), COALESCE(m.email_address, '') FROM caption_tracks c LEFT JOIN members m ON m.user_id = c.author_id`

func captionResource(person member, row scanner) (map[string]any, error) {
	var id, language, name, fileName, format, author, created, modified, authorName, authorEmail string
	var enabled bool
	if err := row.Scan(&id, &language, &name, &fileName, &format, &enabled, &author, &created, &modified, &authorName, &authorEmail); err != nil {
		return nil, err
	}
	return map[string]any{"kind": "drive#caption", "id": id, "language": language, "name": name, "fileName": fileName,
		"format": format, "enabled": enabled, "author": authorNamed(person, author, authorName, authorEmail), "createdTime": created, "modifiedTime": modified}, nil
}

// film finds a film for a person who may do what wanted asks with it.
func (api *API) film(response http.ResponseWriter, request *http.Request, person member, wanted string) (*file, bool) {
	item, ok := api.commentable(response, request, person, wanted)
	if ok && !strings.HasPrefix(item.MimeType, "video/") {
		writeInvalid(response, "Only a video has caption tracks.")
		return nil, false
	}
	return item, ok
}

func (api *API) listCaptions(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.film(response, request, person, "reader")
	if !ok {
		return
	}
	ctx := request.Context()
	rows, err := api.store.DB().QueryContext(ctx, captionSelect+` WHERE c.file_id = ? ORDER BY c.created_time, c.id`, item.ID)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer rows.Close()
	list := []any{}
	for rows.Next() {
		caption, err := captionResource(person, rows)
		if err != nil {
			writeBackendError(response)
			return
		}
		list = append(list, caption)
	}
	if rows.Err() != nil {
		writeBackendError(response)
		return
	}
	writeFields(response, fieldsOr(request, "*"), map[string]any{"kind": "drive#captionList", "captions": list})
}

// getCaption answers a track, or with alt=media its file: as it was given, or
// as WebVTT for a player with tfmt=vtt.
func (api *API) getCaption(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.film(response, request, person, "reader")
	if !ok {
		return
	}
	id := request.PathValue("captionId")
	if request.URL.Query().Get("alt") != "media" {
		api.answerCaption(response, request, person, item.ID, id)
		return
	}
	var fileName, format, content string
	err := api.store.DB().QueryRowContext(request.Context(), `SELECT file_name, format, content FROM caption_tracks WHERE id = ? AND file_id = ?`,
		id, item.ID).Scan(&fileName, &format, &content)
	if !captionFound(response, id, err) {
		return
	}
	mimeType := "application/x-subrip"
	if request.URL.Query().Get("tfmt") == "vtt" || format == "vtt" {
		content, mimeType = webVTT(content), "text/vtt"
	}
	servedfiles.ServeSignedIn(response, request, servedfiles.File{Name: fileName, Type: mimeType + "; charset=utf-8"}, strings.NewReader(content))
}

func captionFound(response http.ResponseWriter, id string, err error) bool {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Caption track not found: "+id+".")
		return false
	}
	if err != nil {
		writeBackendError(response)
		return false
	}
	return true
}

func (api *API) answerCaption(response http.ResponseWriter, request *http.Request, person member, fileID, id string) {
	caption, err := captionResource(person, api.store.DB().QueryRowContext(request.Context(), captionSelect+` WHERE c.id = ? AND c.file_id = ?`, id, fileID))
	if captionFound(response, id, err) {
		writeFields(response, fieldsOr(request, "*"), caption)
	}
}

func (api *API) createCaption(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.film(response, request, person, "writer")
	if !ok {
		return
	}
	var wanted captionInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Language == nil {
		writeInvalid(response, "A caption track needs a language.")
		return
	}
	language, name, ok := captionWords(response, wanted, "", "")
	if !ok {
		return
	}
	fileName, format, content, ok := api.captionFile(response, request, person, wanted)
	if !ok {
		return
	}
	if format == "" {
		writeInvalid(response, "A caption track needs its file: a sourceFileId or its content.")
		return
	}
	id, now := NewID(), Now()
	if _, err := api.store.DB().ExecContext(request.Context(), `INSERT INTO caption_tracks (id, file_id, language, name, file_name, format,
		content, enabled, author_id, created_time, modified_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, item.ID, language, name, fileName, format, content, wanted.Enabled == nil || *wanted.Enabled, person.UserID, now, now); err != nil {
		writeBackendError(response)
		return
	}
	api.answerCaption(response, request, person, item.ID, id)
}

func (api *API) updateCaption(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.film(response, request, person, "writer")
	if !ok {
		return
	}
	id := request.PathValue("captionId")
	ctx := request.Context()
	var language, name string
	if !captionFound(response, id, api.store.DB().QueryRowContext(ctx, `SELECT language, name FROM caption_tracks WHERE id = ? AND file_id = ?`,
		id, item.ID).Scan(&language, &name)) {
		return
	}
	var wanted captionInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	language, name, ok = captionWords(response, wanted, language, name)
	if !ok {
		return
	}
	fileName, format, content, ok := api.captionFile(response, request, person, wanted)
	if !ok {
		return
	}
	set, args := `language = ?, name = ?, modified_time = ?`, []any{language, name, Now()}
	if format != "" {
		set, args = set+`, file_name = ?, format = ?, content = ?`, append(args, fileName, format, content)
	}
	if wanted.Enabled != nil {
		set, args = set+`, enabled = ?`, append(args, *wanted.Enabled)
	}
	if _, err := api.store.DB().ExecContext(ctx, `UPDATE caption_tracks SET `+set+` WHERE id = ? AND file_id = ?`, append(args, id, item.ID)...); err != nil {
		writeBackendError(response)
		return
	}
	api.answerCaption(response, request, person, item.ID, id)
}

func (api *API) deleteCaption(response http.ResponseWriter, request *http.Request, person member) {
	item, ok := api.film(response, request, person, "writer")
	if !ok {
		return
	}
	id := request.PathValue("captionId")
	result, err := api.store.DB().ExecContext(request.Context(), `DELETE FROM caption_tracks WHERE id = ? AND file_id = ?`, id, item.ID)
	if err != nil {
		writeBackendError(response)
		return
	}
	if gone, _ := result.RowsAffected(); gone == 0 {
		captionFound(response, id, sql.ErrNoRows)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// A language as BCP 47 names it: "ko", "en-US", "zh-Hant", "es-419".
var captionLanguage = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// captionWords reads a track's language and title over what it had, or answers what is wrong with them.
func captionWords(response http.ResponseWriter, wanted captionInput, language, name string) (string, string, bool) {
	if wanted.Language != nil {
		language = strings.TrimSpace(*wanted.Language)
		if !captionLanguage.MatchString(language) {
			writeInvalid(response, "A caption track's language is a BCP 47 tag, such as ko or en-US.")
			return "", "", false
		}
	}
	if wanted.Name != nil {
		name = strings.TrimSpace(*wanted.Name)
		if utf8.RuneCountInString(name) > captionTitleLimit {
			writeInvalid(response, "A caption track's name is at most 100 characters.")
			return "", "", false
		}
	}
	return language, name, true
}

// captionFile reads the track's file the person gave, if they gave one: its
// name, its format and its text; or answers why it can't be one.
func (api *API) captionFile(response http.ResponseWriter, request *http.Request, person member, wanted captionInput) (string, string, string, bool) {
	text, fileName := "", wanted.FileName
	switch {
	case wanted.SourceFileID != "" && wanted.Content != nil:
		writeInvalid(response, "A caption track's file is a sourceFileId or its content, not both.")
		return "", "", "", false
	case wanted.Content != nil:
		if len(*wanted.Content) > captionLimit {
			writeError(response, http.StatusRequestEntityTooLarge, "captionTooLarge", "A caption track's file is at most 1 MB.")
			return "", "", "", false
		}
		text = *wanted.Content
	case wanted.SourceFileID != "":
		read, name, ok := api.readCaptionSource(response, request, person, wanted.SourceFileID)
		if !ok {
			return "", "", "", false
		}
		text, fileName = read, name
	default:
		return "", "", "", true
	}
	format, cleaned := captionFormat(text)
	if format == "" {
		writeError(response, http.StatusBadRequest, "captionUnreadable", "A caption track's file is SubRip (.srt) or WebVTT (.vtt), with at least one timed line.")
		return "", "", "", false
	}
	return fileName, format, cleaned, true
}

// readCaptionSource reads the text of a file in the drive the person may take, for a track.
func (api *API) readCaptionSource(response http.ResponseWriter, request *http.Request, person member, id string) (string, string, bool) {
	ctx := request.Context()
	source, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return "", "", false
	}
	if source.isFolder() || source.isShortcut() || !source.HeadRevision.Valid || !mayTakeContent(source, role) {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return "", "", false
	}
	if source.Size.Valid && source.Size.Int64 > captionLimit {
		writeError(response, http.StatusRequestEntityTooLarge, "captionTooLarge", "A caption track's file is at most 1 MB.")
		return "", "", false
	}
	var key string
	if err := api.store.DB().QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, source.HeadRevision.String).Scan(&key); err != nil {
		writeBackendError(response)
		return "", "", false
	}
	content, ok := api.openKey(response, request, key)
	if !ok {
		return "", "", false
	}
	defer content.Close()
	read, err := io.ReadAll(io.LimitReader(content, captionLimit+1))
	if err != nil {
		writeBackendError(response)
		return "", "", false
	}
	// Read as its writer saved it, as the screens read one from the computer (readText.ts).
	text, _, told := filetext.ReadText(read)
	if !told {
		writeError(response, http.StatusBadRequest, "captionLettersUnknown", "How the file's letters are written can't be told: save it as UTF-8.")
		return "", "", false
	}
	return text, source.Name, true
}
