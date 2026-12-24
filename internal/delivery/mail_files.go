package delivery

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"html"
	"mime"
	"path"
	"strings"
)

// Files that go with a mail, and words of someone else's in its column.

// MailFile is a file that goes with a mail.
type MailFile struct {
	Name string
	// Type is its media type, "" for a file of any kind.
	Type string
	Data []byte
}

// openMailFiles begins the part of a mail that holds its words and page, with
// its files after them: what it answers writes the files and ends the mail.
// With no files the words and the page are the whole of it.
func openMailFiles(out *bytes.Buffer, files []MailFile) (end func()) {
	if len(files) == 0 {
		return func() {}
	}
	size := 0
	for _, file := range files {
		size += len(file.Data)/3*4 + len(file.Data)/57*2 + 1024
	}
	out.Grow(size + 64<<10)
	marker := make([]byte, 12)
	_, _ = rand.Read(marker)
	boundary := "leafen-files-" + hex.EncodeToString(marker)
	out.WriteString(`Content-Type: multipart/mixed; boundary="` + boundary + `"` + "\r\n\r\n--" + boundary + "\r\n")
	return func() {
		for _, file := range files {
			kind := file.Type
			if _, _, err := mime.ParseMediaType(kind); err != nil || strings.ContainsAny(kind, "\r\n") {
				kind = "application/octet-stream"
			}
			// A name of any letters, as RFC 2231 writes one; none that can't be written.
			disposition := mime.FormatMediaType("attachment", map[string]string{"filename": mailFileName(file.Name)})
			if disposition == "" {
				disposition = "attachment"
			}
			out.WriteString("--" + boundary + "\r\nContent-Type: " + kind + "\r\nContent-Disposition: " + disposition +
				"\r\nContent-Transfer-Encoding: base64\r\n\r\n")
			writeMailBase64(out, file.Data)
		}
		out.WriteString("--" + boundary + "--\r\n")
	}
}

// mailFileName is a file's name on one line, with no folder in it.
func mailFileName(name string) string {
	name = strings.Map(func(letter rune) rune {
		if letter < ' ' || letter == 0x7f || letter == '/' || letter == '\\' {
			return '_'
		}
		return letter
	}, strings.ToValidUTF8(name, "_"))
	if strings.Trim(name, ". ") == "" {
		return "file"
	}
	// A header's line holds so many letters, each of a name's up to nine of them.
	if letters, ending := []rune(name), []rune(path.Ext(name)); len(letters) > maxMailFileName {
		if len(ending) > maxMailFileName/4 {
			ending = nil
		}
		name = string(letters[:maxMailFileName-len(ending)]) + string(ending)
	}
	return name
}

const maxMailFileName = 80

// writeMailBase64 writes bytes as a mail carries them, 76 letters a line.
func writeMailBase64(out *bytes.Buffer, data []byte) {
	const line = 57
	written := make([]byte, base64.StdEncoding.EncodedLen(line)+2)
	for len(data) > 0 {
		part := data[:min(line, len(data))]
		data = data[len(part):]
		length := base64.StdEncoding.EncodedLen(len(part))
		base64.StdEncoding.Encode(written, part)
		copy(written[length:], "\r\n")
		out.Write(written[:length+2])
	}
}

const mailNoteStyle = "margin:0 0 8px;font-size:13px;line-height:20px;color:" + MailMuted

// mailNote is a mail's Note under its button.
func mailNote(note string) string {
	return `<div style="margin-top:32px">` + mailWords(note, mailNoteStyle) + `</div>`
}

// MailWords is words someone else wrote — an app's — as a column's own: a
// paragraph for each run of lines, every letter of it a letter, and nothing
// in it a link of Leafen's.
func MailWords(words string) string { return mailWords(words, "margin:0 0 16px") }

func mailWords(words, style string) string {
	words = strings.ReplaceAll(strings.ReplaceAll(words, "\r\n", "\n"), "\r", "\n")
	var out strings.Builder
	for _, block := range strings.Split(strings.Trim(words, "\n"), "\n\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		lines := strings.Split(strings.Trim(block, "\n"), "\n")
		for index, line := range lines {
			lines[index] = html.EscapeString(strings.TrimRight(line, " \t"))
		}
		// Each paragraph runs the way its own letters do.
		out.WriteString(`<p dir="auto" style="` + style + `">` + strings.Join(lines, "<br>") + `</p>`)
	}
	return out.String()
}
