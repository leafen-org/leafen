//go:build !leafen_noapps

package app

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"

	"leafen.org/leafen/internal/filetext"
)

// A document put in a page, a channel or a folder is listed with its size, what
// it is by its own bytes, and the words read of it, and taken out as it is. An
// office document's own parts are read too (share_check_office.go).

// shareCopyMost is a document taken out whole, to be opened by whoever reviews it.
const shareCopyMost = 25 << 20

func (looks *shareLook) document(name, kind string, packed bool, data *io.SectionReader) error {
	head := make([]byte, 512)
	n, _ := data.ReadAt(head, 0)
	line := shareListed{What: shareListedDocument, Where: name, Text: fmt.Sprintf("%d bytes, %s", data.Size(), http.DetectContentType(head[:n]))}
	if data.Size() > shareCopyMost {
		looks.found(shareFoundUnlisted, name, fmt.Sprintf("a file over %d MB isn't looked through", shareCopyMost>>20))
		return nil
	}
	raw, err := io.ReadAll(io.NewSectionReader(data, 0, data.Size()))
	if err != nil {
		return err
	}
	if line.Path, err = looks.takeOut(name, documentEnding(name), raw); err != nil {
		return err
	}
	if kind != "" {
		reading, err := filetext.ReadContext(looks.ctx, kind, data, data.Size())
		switch {
		case looks.ctx.Err() != nil:
			return looks.ctx.Err()
		case err != nil:
			looks.found(shareFoundKind, name, "its words can't be read: "+err.Error())
		case reading.Cut:
			looks.found(shareFoundUnlisted, name, "more words than are read of a file")
		}
		looks.words(name, reading.Text)
		line.Text += "; its words are in the part's"
	}
	looks.list(line)
	switch {
	case packed:
		return looks.office(name, data, 0)
	case bytes.HasPrefix(raw, []byte(`{\rt`)), slices.Contains([]string{"doc", "xls", "ppt"}, kind):
		looks.found(shareFoundUnlisted, name, "what a document written this way reaches for, hides and keeps can't be told: saved as .docx, .xlsx or .pptx it can")
	case kind != "":
		looks.list(shareListed{What: shareListedUnseen, Where: name, Text: "where its links lead, what it hides and who made it aren't listed for a document written this way"})
	}
	return nil
}

// documentEnding is an ending a copy is given: its own where nothing runs by it.
func documentEnding(name string) string {
	switch ending := strings.ToLower(path.Ext(name)); ending {
	case ".pdf", ".docx", ".xlsx", ".pptx", ".odt", ".ods", ".odp", ".hwp", ".hwpx", ".doc", ".xls", ".ppt", ".png", ".jpg", ".jpeg", ".webp", ".gif", ".mp3", ".mp4", ".txt", ".csv", ".md":
		return ending
	}
	return ".bin"
}
