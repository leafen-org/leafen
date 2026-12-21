package app

import (
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"golang.org/x/text/encoding/korean"

	"leafen.org/leafen/internal/filenames"
)

// A file is never refused, nor its upload failed, over its name, whichever
// road it comes by (an agent on Windows sent a Korean name in the Windows
// code page and its file failed to save, told only "Couldn't save the
// file."). A name is read as UTF-8, kept composed (composed_text.go); bytes
// that aren't UTF-8 are read as Windows' Korean code page (CP949, the bytes a
// Windows command line sends a Korean name in) when they read as that
// throughout. What it keeps of the name is the one rule every service keeps
// file names by (filenames.Kept): what shows stays, in any script, and the
// direction marks and overrides that could make a program's name read as a
// document's go, with the controls and the rest that show nothing. A name
// that reads as neither — or one a JSON reader already read with U+FFFD in
// place of bytes it couldn't (readSentJSONFileName), or one with nothing that
// shows — goes by the name the same file was sent with before, or else by a
// stand-in that keeps its extension ("file.png"), and an agent's answer says
// which name the file was kept under (fileNameUnread). The stored blob keeps
// the name the file is kept under, cut between letters (fileBlobName), and a
// part sent with no file name at all is the file (sentFormFiles); a part's
// name is read from its header as a browser writes it, a control byte in it
// never refusing the body (filenames.ReadableParts, filenames.PartName).

// fileNameStandIn is the name a file goes by when the one it was sent with
// didn't read, before its extension.
const fileNameStandIn = "file"

// fileBlobNameBytes is how much of a file's name its stored blob's metadata
// keeps: the storage keeps 255 bytes of it and refuses a value that isn't
// UTF-8.
const fileBlobNameBytes = 255

// readFileName is a name as sent in bytes — a multipart part's file name, or
// one already read — as text, and whether it read: the name decodedFileName
// reads, as filenames.Kept keeps it. One with nothing that shows didn't read.
func readFileName(sent string) (string, bool) {
	decoded, ok := decodedFileName(sent)
	if !ok {
		return "", false
	}
	kept := filenames.Kept(decoded)
	return kept, kept != ""
}

// decodedFileName is a name as sent in bytes as text, every character it
// holds, and whether it read: UTF-8 composed, else the bytes read as CP949
// when they all do. An empty name didn't read.
func decodedFileName(sent string) (string, bool) {
	sent = strings.TrimSpace(sent)
	if !utf8.ValidString(sent) {
		decoded, err := korean.EUCKR.NewDecoder().String(sent)
		if err != nil || strings.ContainsRune(decoded, utf8.RuneError) {
			return "", false
		}
		sent = strings.TrimSpace(decoded)
	}
	if sent == "" {
		return "", false
	}
	return composedText(sent), true
}

// readSentJSONFileName is a name an agent sent in JSON, as text, and whether
// it read: a JSON reader has already put U+FFFD in place of bytes that
// weren't UTF-8, so a name holding one didn't read.
func readSentJSONFileName(sent string) (string, bool) {
	if strings.ContainsRune(sent, utf8.RuneError) {
		return "", false
	}
	return readFileName(sent)
}

// fileNameStandInFor is the stand-in for a name that didn't read: "file"
// with the sent name's extension when that is plain ASCII letters and
// digits, else the extension of contentType when it names a type, else none.
func fileNameStandInFor(sent, contentType string) string {
	if index := strings.LastIndexByte(sent, '.'); index >= 0 {
		extension := sent[index+1:]
		plain := extension != "" && len(extension) <= 16
		for _, current := range []byte(extension) {
			plain = plain && (current >= 'a' && current <= 'z' || current >= 'A' && current <= 'Z' || current >= '0' && current <= '9')
		}
		if plain {
			return fileNameStandIn + "." + extension
		}
	}
	if mediaType, _, err := mime.ParseMediaType(contentType); err == nil && mediaType != defaultFileContentType {
		if extension := notionFileUploadTypeExtension(mediaType); extension != "" {
			return fileNameStandIn + "." + extension
		}
	}
	return fileNameStandIn
}

// settledFileName is the name a file is kept under: the one it was sent
// with when that reads, else the one the same file was sent with before
// when that reads, else a stand-in; read is whether the one sent read.
func settledFileName(sent, before, contentType string) (name string, read bool) {
	if name, ok := readFileName(sent); ok {
		return name, true
	}
	if name, ok := readFileName(before); ok {
		return name, false
	}
	return fileNameStandInFor(sent, contentType), false
}

// fileBlobName is a stored file's name as its blob's metadata keeps it: cut,
// between letters, to the bytes the storage keeps. The storage cut a longer
// name at its 255th byte, inside a letter of a long Korean name, and then
// refused what was left as not UTF-8: the file failed to save, as one named
// in another code page did.
func fileBlobName(name string) string {
	name = strings.ToValidUTF8(name, "")
	if len(name) <= fileBlobNameBytes {
		return name
	}
	cut := fileBlobNameBytes
	for cut > 0 && !utf8.RuneStart(name[cut]) {
		cut--
	}
	return name[:cut]
}

// fileNameUnread is what an agent's answer says of a name that didn't read,
// before the name the file was kept under.
const fileNameUnread = "isn't readable text (neither UTF-8 nor the Windows Korean code page, or nothing in it shows)"

// sentFormFiles is the files a multipart body sends in field: its file
// parts, or — when it has none — the one part it sends there with no file
// name (as curl -F 'file=<path' sends one), taken as the file it is rather
// than refused for the name it lacks; that one's name is empty. A part's
// header is read whatever control byte its name holds, and its name as its
// header gives it (sentPartName).
func sentFormFiles(event *core.RequestEvent, field string) ([]*filesystem.File, error) {
	if event.Request.MultipartForm == nil && event.Request.Body != nil {
		mediaType, params, err := mime.ParseMediaType(event.Request.Header.Get("Content-Type"))
		if err == nil && mediaType == "multipart/form-data" && params["boundary"] != "" {
			event.Request.Body = readableBody{filenames.ReadableParts(event.Request.Body, params["boundary"]), event.Request.Body}
		}
	}
	files, err := event.FindUploadedFiles(field)
	form := event.Request.MultipartForm
	if err == nil && form != nil && len(form.File[field]) == len(files) {
		for index, header := range form.File[field] {
			files[index].OriginalName = sentPartName(header)
		}
	}
	if err == nil || form == nil || len(form.File[field]) != 0 || len(form.Value[field]) != 1 {
		return files, err
	}
	file, made := filesystem.NewFileFromBytes([]byte(form.Value[field][0]), "")
	if made != nil {
		return nil, err
	}
	return []*filesystem.File{file}, nil
}

// sentPartName is the name a file part's header gives, read as
// filenames.PartName reads it, the same on every system: the multipart
// reader's own name for it keeps what follows the separator of the system the
// server runs on alone, a "\" cutting a name on Windows only.
func sentPartName(header *multipart.FileHeader) string {
	_, params, err := mime.ParseMediaType(header.Header.Get("Content-Disposition"))
	if err != nil || params["filename"] == "" {
		return header.Filename
	}
	return filenames.PartName(params["filename"])
}

// readableBody is a request body read through another reader, closed as it
// was.
type readableBody struct {
	io.Reader
	io.Closer
}
