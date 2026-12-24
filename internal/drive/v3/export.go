package v3

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/filetext"
)

// ReadsText says whether ExtractText reads a kind of file: nil until the
// server hands its reader over, as ExtractText is.
var ReadsText func(mimeType, name string) bool

// SearchesText is ReadsText for a search, which finds a ZIP too by what it
// holds, though that is no text of its own to give.
var SearchesText func(mimeType, name string) bool

// CutNote ends an exported text that stops short of the file's, when the
// asker wants it said where it reads (leafenCutNote=true) — an agent's tool,
// whose answer carries no header.
const CutNote = "\n\n[Leafen: this is the first two million characters of the file's text, and there is more. Download the file for the rest.]\n"

// exportFile answers files.export (GET files/{fileId}/export?mimeType=…).
// The method is there to turn an editor's own format into others; Leafen keeps
// every file in its own format, so the one export it makes is text/plain: a
// file's words as the drive reads them for search — Word, Excel, PowerPoint,
// Hangul and PDF files — or a text file as it is, which is what a program or an
// agent reads of a document without opening it. Words past what the drive reads
// (two million characters) are left off, as the answer's X-Leafen-Text-Cut
// header says; a file past the 64 MiB the drive reads is refused as too large
// to export, and one no reader can read — damaged, or protected with a password
// — as one that can't be exported, which trying again doesn't change; and so is
// a Hangul file whose maker, saving it for distribution, held back its being
// copied from (filetext.HeldBack), whose words only search reads.
//
// Leafen's leafenRevisionId exports an earlier version's words in place of
// the file's, for whoever may have that version's bytes: its editors.
func (api *API) exportFile(response http.ResponseWriter, request *http.Request, person member) {
	wanted := request.URL.Query().Get("mimeType")
	if wanted == "" {
		writeError(response, http.StatusBadRequest, "required", "Required parameter: mimeType")
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	item, role, err := api.find(ctx, api.store.DB(), person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	if kind, _, _ := mime.ParseMediaType(wanted); kind != "text/plain" {
		writeError(response, http.StatusBadRequest, "badRequest", "The requested conversion is not supported.")
		return
	}
	if item.isFolder() || item.isShortcut() {
		writeForbidden(response, "fileNotExportable", "Export only supports files with content.")
		return
	}
	mimeType, size, version := item.MimeType, item.Size.Int64, (*revisionRow)(nil)
	if request.URL.Query().Get("leafenRevisionId") != "" {
		var ok bool
		if version, ok = api.exportedVersion(response, request, item, role); !ok {
			return
		}
		mimeType, size = version.mimeType, version.size
	}
	switch {
	case !plainText(mimeType) && (ReadsText == nil || ExtractText == nil || !ReadsText(mimeType, item.Name)):
		writeError(response, http.StatusBadRequest, "badRequest", "The requested conversion is not supported.")
		return
	case !mayTakeContent(item, role):
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return
	case size > textMost:
		writeForbidden(response, "exportSizeLimitExceeded", "This file is too large to be exported.")
		return
	}
	key := item.HeadRevision.String
	if version != nil {
		key = version.id
	}
	if held, err := api.heldBack(ctx, item, key, mimeType); err != nil {
		noteFailure(err)
		writeError(response, http.StatusServiceUnavailable, "backendError", "The file's content couldn't be read. Try again later.")
		return
	} else if held.Copying {
		writeForbidden(response, "fileNotExportable", "Whoever made this file for distribution keeps it from being copied from, so its text isn't given. "+
			"Download it to have it as it is.")
		return
	}
	text, cut := "", false
	if version != nil || item.HeadRevision.Valid {
		if version != nil && version.id != item.HeadRevision.String {
			// Read for who asks, and not kept: the search reads the file as it is now.
			var read filetext.Reading
			read, err = api.readText(ctx, version.key, mimeType, item.Name)
			text, cut = read.Text, read.Cut
		} else {
			text, cut, err = api.textOf(ctx, item)
		}
		// The words of one a password keeps shut read as none at all.
		shut := false
		if err == nil && text == "" && !plainText(mimeType) {
			revision := item.HeadRevision.String
			if version != nil {
				revision = version.id
			}
			shut, err = api.versionShut(ctx, item.ID, revision)
		}
		var bad *unreadable
		if shut || errors.As(err, &bad) {
			writeForbidden(response, "fileNotExportable", "This file's text can't be read: it is damaged, protected with a password, "+
				"or not the kind of file its name says. Download it to have it as it is.")
			return
		}
		if err != nil {
			noteFailure(err)
			writeError(response, http.StatusServiceUnavailable, "backendError", "The file's content couldn't be read. Try again later.")
			return
		}
	}
	api.read(person, item)
	response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if cut {
		response.Header().Set("X-Leafen-Text-Cut", "true")
		if request.URL.Query().Get("leafenCutNote") == "true" {
			text += CutNote
		}
	}
	_, _ = io.WriteString(response, text)
}

// exportedVersion is the version an export names, for one who may have its
// bytes (mayTakeVersion); it answers for one who may not, or no such version.
func (api *API) exportedVersion(response http.ResponseWriter, request *http.Request, item *file, role string) (*revisionRow, bool) {
	id := request.URL.Query().Get("leafenRevisionId")
	if !atLeast(role, "writer") {
		writeForbidden(response, "insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
		return nil, false
	}
	if !mayTakeVersion(item, role, id) {
		writeForbidden(response, "cannotDownloadFile", "The user doesn't have permission to download this file.")
		return nil, false
	}
	version, err := versionOf(request.Context(), api.store.DB(), item, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Revision not found: "+id+".")
		return nil, false
	}
	if err != nil {
		writeBackendError(response, err)
		return nil, false
	}
	return version, true
}

// plainText says whether a type is text as it is: text/*, JSON, XML and the
// like, which export gives back whole rather than read.
func plainText(mimeType string) bool {
	kind, _, _ := mime.ParseMediaType(mimeType)
	return strings.HasPrefix(kind, "text/") || kind == "application/json" || kind == "application/xml" ||
		strings.HasSuffix(kind, "+json") || strings.HasSuffix(kind, "+xml")
}

// readPlain reads a text file's content as text, at most the drive's
// two million characters of it, and whether it stopped short.
func (api *API) readPlain(ctx context.Context, key string) (string, bool, error) {
	reader, err := api.openContent(ctx, key)
	if err != nil {
		return "", false, err
	}
	defer reader.Close()
	content, err := io.ReadAll(io.LimitReader(reader, textMost))
	if err != nil {
		return "", false, err
	}
	if len(content) == textMost {
		content = wholeCharacters(content)
	}
	// As its writer saved it — UTF-8, UTF-16 by its mark or CP949 — by the
	// server's one rule of what a text file says (internal/filetext).
	text, _, told := filetext.ReadText(content)
	if !told {
		text = strings.ToValidUTF8(string(content), "�")
	}
	if utf8.RuneCountInString(text) <= plainMost {
		return text, false, nil
	}
	runes := 0
	for at := range text {
		if runes == plainMost {
			return text[:at], true, nil
		}
		runes++
	}
	return text, false, nil
}

// plainMost is the most characters of a text file export gives, as many as
// the drive reads of an office file's words.
const plainMost = 2_000_000

// wholeCharacters is a text cut at a length without the part of a character
// the cut left at its end: an odd byte of UTF-16, the start of a UTF-8
// character or of a two-byte CP949 one.
func wholeCharacters(content []byte) []byte {
	if bytes.HasPrefix(content, []byte{0xff, 0xfe}) || bytes.HasPrefix(content, []byte{0xfe, 0xff}) {
		return content[:len(content)&^1]
	}
	for cut := 0; cut < utf8.UTFMax && cut < len(content); cut++ {
		if utf8.Valid(content[:len(content)-cut]) {
			return content[:len(content)-cut]
		}
	}
	// Not UTF-8: the first byte of a two-byte character may end it.
	if _, _, told := filetext.ReadText(content); !told && len(content) > 0 {
		return content[:len(content)-1]
	}
	return content
}
