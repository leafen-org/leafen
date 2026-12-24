package v3

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/filetext"
	"leafen.org/leafen/internal/servedfiles"
)

// Words written as a file's content. An agent's tools make and write files
// with what it can say, which is text and never a file's bytes, and their
// uploads say so (leafenWords=true). A Word, Hangul or PDF file, a picture or
// an archive with words in its place no longer opens, though the drive took
// them as it takes any bytes: so such an upload goes only where text goes, and
// another is refused before anything is written, with what can be done
// instead. An upload that doesn't say so is a program's, which sends whatever
// bytes a file has, and nothing here holds for it.

// textStart is how much of a file is read to tell whether it is text.
const textStart = 64 << 10

// wordsMade refuses making a file of words that its name's ending or its type
// says is no text.
func wordsMade(name, mimeType string) error {
	kind := kindOfNoText(mimeType, "")
	if kind == "" {
		kind = kindOfNoText("", name)
	}
	if kind == "" {
		return nil
	}
	stem := strings.TrimSuffix(name, path.Ext(name))
	return forbidden("fileNotText", "“"+name+"” would be "+kind+", and this writes text alone: one made of text doesn't open. Nothing was made. "+
		"Make a text file instead, such as “"+stem+".md” or “"+stem+".txt” with no mimeType but a text one; or make the file with a program for its kind "+
		"and upload its bytes: POST "+UploadRoot+"files?uploadType=multipart.")
}

// wordsWritten refuses writing words in place of an item's content where it
// is no text, whatever type is asked for with them, and writing them as a type
// that is none.
func (api *API) wordsWritten(ctx context.Context, q querier, item *file, mimeType string) error {
	if item.isFolder() || item.isShortcut() {
		return nil
	}
	kind, unreadable := kindOfDocument(item.MimeType, ""), ""
	switch {
	case kind == "" && item.HeadRevision.Valid && item.Size.Int64 > 0:
		start, err := api.startOf(ctx, q, item)
		if err != nil {
			return err
		}
		if !startsAsText(start, item.MimeType) {
			if kind = kindOfNoText(item.MimeType, item.Name); kind == "" {
				kind = "a file whose content isn't text"
			}
		}
	case kind == "":
		// Nothing in it yet to tell by.
		if kind = kindOfNoText(item.MimeType, ""); kind == "" {
			kind = kindOfNoText("", item.Name)
		}
	case item.HeadRevision.Valid && item.Size.Int64 > 0:
		if start, err := api.startOf(ctx, q, item); err == nil && startsAsText(start, "") {
			unreadable = "Its content is text already, which doesn't open as one: if text was written over it, drive-list-versions and drive-restore-version bring back the version before. "
		}
	}
	if kind != "" {
		instead := ""
		if kindOfDocument(item.MimeType, item.Name) != "" && unreadable == "" {
			instead = "Read what it says with drive-read-file (asText true), and say what to change in a comment on it with drive-add-comment. "
		}
		return forbidden("fileNotText", "“"+item.Name+"” is "+kind+", and this writes text alone: with text for its content it wouldn't open. Nothing was changed. "+
			unreadable+instead+"Put new text in a file of its own with drive-create-file, such as “"+strings.TrimSuffix(item.Name, path.Ext(item.Name))+".md”. "+
			"To change the file itself, download it, edit it with a program for its kind and upload its bytes: PATCH "+UploadRoot+"files/"+item.ID+"?uploadType=media.")
	}
	if kind = kindOfNoText(mimeType, ""); kind != "" {
		return forbidden("fileNotText", "mimeType "+mimeType+" is that of "+kind+", and this writes text alone. Nothing was changed. "+
			"Leave mimeType out to keep the file's own type, or give a text one, such as text/markdown.")
	}
	return nil
}

// startOf is the start of an item's content.
func (api *API) startOf(ctx context.Context, q querier, item *file) ([]byte, error) {
	var key string
	if err := q.QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, item.HeadRevision.String).Scan(&key); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	content, err := api.openContent(ctx, key)
	if err != nil {
		return nil, err
	}
	defer content.Close()
	start, err := io.ReadAll(io.LimitReader(content, textStart))
	return start, err
}

// startsAsText says whether the start of a file's content is text's. What the
// file is called and its type don't tell: a computer's table has TypeScript's
// .ts as a film. Text has no zero byte but in UTF-16, which says so first;
// where neither its type nor its letters say it is text, it holds no other
// byte text doesn't use either, as one written in an older encoding.
func startsAsText(start []byte, mimeType string) bool {
	switch {
	case bytes.HasPrefix(start, []byte{0xff, 0xfe}), bytes.HasPrefix(start, []byte{0xfe, 0xff}):
		return true
	case bytes.HasPrefix(start, []byte("%PDF-")), bytes.IndexByte(start, 0) >= 0:
		return false
	case plainText(mimeType), utf8.Valid(wholeCharacters(start)):
		return true
	}
	return !bytes.ContainsFunc(start, func(letter rune) bool {
		return letter < ' ' && !strings.ContainsRune("\t\n\v\f\r\x1a\x1b", letter)
	})
}

// kindOfNoText names what kind of file a type is, or a name's ending where
// there is no type, if a file of it is known to be no text; "" for text and
// for what isn't known.
func kindOfNoText(mimeType, name string) string {
	if kind := kindOfDocument(mimeType, name); kind != "" {
		return kind
	}
	known := servedfiles.NoText(mimeType, name)
	switch family, _, _ := strings.Cut(known, "/"); {
	case known == "":
		return ""
	case strings.HasSuffix(known, "/zip"), strings.HasSuffix(known, "gzip"), strings.HasSuffix(known, "-compressed"),
		strings.HasSuffix(known, "rar"), strings.HasSuffix(known, "x-tar"), strings.HasSuffix(known, "x-bzip2"):
		return "an archive"
	case family == "image":
		return "a picture"
	case family == "video":
		return "a video"
	case family == "audio":
		return "a sound file"
	}
	return "a file of the type " + known
}

// kindOfDocument names the kind of a document whose words the drive reads,
// "" for another file.
func kindOfDocument(mimeType, name string) string {
	switch filetext.KindOf(mimeType, name) {
	case "docx", "doc":
		return "a Word file"
	case "xlsx", "xls":
		return "an Excel file"
	case "pptx", "ppt":
		return "a PowerPoint file"
	case "hwp", "hwpx":
		return "a Hangul file"
	case "pdf":
		return "a PDF"
	case "odt", "ods", "odp":
		return "an OpenDocument file"
	}
	return ""
}
