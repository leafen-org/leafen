//go:build !leafen_noapps

package app

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"leafen.org/leafen/internal/bringin"
)

// An office document is an archive of lists. What it reaches for by itself as it
// opens keeps it off: a list, a picture or a template kept elsewhere, a formula or
// a field that asks another site. The sheets, columns and words it hides, the
// addresses it makes, and the names it keeps of its makers are listed. The lists
// are read as whatever opens the document reads them, not by how they are written
// out: under any prefix, in either quote, a letter by its number, a word in
// pieces, in two bytes a letter.

var (
	// What a cell or a field asks another site for as the document opens, and what makes an address to be pressed.
	officeCallsPattern  = regexp.MustCompile(`(?i)\b(?:WEBSERVICE|IMAGE|IMPORTXML|IMPORTDATA|IMPORTHTML|IMPORTFEED|IMPORTRANGE|RTD|DDE)\s*\(`)
	officeFieldsPattern = regexp.MustCompile(`(?i)\b(?:INCLUDEPICTURE|INCLUDETEXT|DDEAUTO|DDE)\b`)
	officeLinksPattern  = regexp.MustCompile(`(?i)\bHYPERLINK\b`)
)

// officeInsideMost is how deep documents in documents are read.
const officeInsideMost = 4

// office reads an office document's own parts for what it reaches for, hides and keeps.
func (looks *shareLook) office(name string, data *io.SectionReader, deep int) error {
	archive, err := zip.NewReader(data, data.Size())
	if err != nil {
		looks.found(shareFoundKind, name, "it can't be looked into")
		return nil
	}
	for _, entry := range archive.File {
		if err := looks.ctx.Err(); err != nil {
			return err
		}
		if entry.FileInfo().IsDir() || entry.Name == "mimetype" {
			continue
		}
		called, where := strings.ToLower(entry.Name), name+"/"+entry.Name
		if strings.HasPrefix(called, "xl/connections") || strings.HasPrefix(called, "xl/querytables/") {
			looks.found(shareFoundOutside, name, "it reads data from elsewhere: "+entry.Name)
		}
		if entry.UncompressedSize64 > shareTextMost {
			// A film or a sound in a slide has no lists in it.
			if head, err := officeHead(entry); err != nil || officeTold(head) {
				looks.found(shareFoundUnlisted, where, "too large to read")
			}
			continue
		}
		opened, err := looks.unpacked(entry)
		if err != nil {
			looks.found(shareFoundKind, where, "it can't be read")
			continue
		}
		raw, err := io.ReadAll(opened)
		if err != nil {
			return err
		}
		switch {
		case bytes.HasPrefix(raw, []byte("PK\x03\x04")):
			if deep >= officeInsideMost {
				looks.found(shareFoundUnlisted, where, fmt.Sprintf("documents in documents over %d deep", officeInsideMost))
			} else if err := looks.office(where, opened, deep+1); err != nil {
				return err
			}
		case browserRuns(where, raw):
			if err := looks.code(where, string(raw)); err != nil {
				return err
			}
		case strings.HasSuffix(called, ".txt"):
			// Its first words over again, as some keep them for a list of files: they may begin as marks do.
			looks.words(where, oneByteLetters(raw))
		case officeTold(raw):
			looks.officePart(name, entry.Name, raw)
		}
	}
	return nil
}

func officeHead(entry *zip.File) ([]byte, error) {
	opened, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer opened.Close()
	return io.ReadAll(io.LimitReader(opened, 512))
}

// officeTold says whether a part is a list of an office document's, by how it begins.
func officeTold(raw []byte) bool {
	return strings.HasPrefix(strings.TrimLeft(oneByteLetters(raw[:min(len(raw), 512)]), " \t\r\n\ufeff"), "<")
}

// browserRuns says whether a file is one a browser would run or draw.
func browserRuns(name string, raw []byte) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm", ".xhtml", ".svg", ".css":
		return true
	}
	return strings.HasPrefix(http.DetectContentType(raw[:min(len(raw), 512)]), "text/html")
}

// oneByteLetters are the words of a file written in two bytes a letter, as others have them.
func oneByteLetters(raw []byte) string {
	at := 0
	switch {
	case bytes.HasPrefix(raw, []byte("\xff\xfe")), len(raw) > 3 && raw[0] == '<' && raw[1] == 0:
	case bytes.HasPrefix(raw, []byte("\xfe\xff")), len(raw) > 3 && raw[0] == 0 && raw[1] == '<':
		at = 1
	default:
		return string(raw)
	}
	letters := make([]uint16, 0, len(raw)/2)
	for ; at&^1+1 < len(raw); at += 2 {
		letters = append(letters, uint16(raw[at])|uint16(raw[at^1])<<8)
	}
	return string(utf16.Decode(letters))
}

// officeReading is one list as it is read: what its words stand in, and what of it is not over yet.
type officeReading struct {
	looks           *shareLook
	document, where string
	// field is what a field says, whose words may be in pieces, and fields how many are open, one in another.
	field  strings.Builder
	fields int
	// run is a run of words, and faded whether it is marked not to be shown, or as white as the page.
	run   strings.Builder
	faded bool
	// style is the one being read, unseen those of sheets that aren't shown, and about what a line about the document is of.
	style  string
	about  string
	unseen map[string]bool
	hidden int
	people map[string]bool
}

func (looks *shareLook) officePart(document, name string, raw []byte) {
	reading := officeReading{looks: looks, document: document, where: document + "/" + name, unseen: map[string]bool{}, people: map[string]bool{}}
	lines := xml.NewDecoder(strings.NewReader(strings.TrimLeft(oneByteLetters(raw), "\ufeff")))
	// A drawing's words have a page's marks in them, not all of them closed.
	lines.Strict, lines.AutoClose, lines.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
	lines.CharsetReader = func(charset string, from io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "utf-8", "utf8", "utf-16", "utf-16le", "utf-16be", "us-ascii", "ascii", "unicode":
			return from, nil
		}
		return nil, errors.New("letters of " + charset)
	}
	within, said := []string{}, strings.Builder{}
	for {
		token, err := lines.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			looks.found(shareFoundKind, reading.where, "it can't be read: "+err.Error())
			return
		}
		switch token := token.(type) {
		case xml.Directive:
			// Words of its own making would stand for others all through it.
			if strings.Contains(strings.ToUpper(string(token)), "<!ENTITY") {
				looks.found(shareFoundKind, reading.where, "it makes words of its own")
				return
			}
		case xml.StartElement:
			said.Reset()
			within = append(within, strings.ToLower(token.Name.Local))
			reading.begins(token)
		case xml.CharData:
			said.Write(token)
			if len(within) > 0 && within[len(within)-1] == "t" {
				reading.run.Write(token)
			}
		case xml.EndElement:
			name := strings.ToLower(token.Name.Local)
			reading.ends(name, said.String())
			said.Reset()
			// One not closed ends with what it is in.
			for at := len(within) - 1; at >= 0; at-- {
				if within[at] == name {
					within = within[:at]
					break
				}
			}
		}
	}
	reading.fieldEnds()
	if reading.hidden > 0 {
		looks.list(shareListed{What: shareListedUnseen, Where: reading.where, Text: "columns, rows or slides that aren't shown, or are filtered", Count: reading.hidden})
	}
}

// marked are an element's marks by their own names, whatever prefix each has.
func marked(element xml.StartElement) map[string]string {
	marks := make(map[string]string, len(element.Attr))
	for _, one := range element.Attr {
		if one.Name.Space != "xmlns" {
			marks[strings.ToLower(one.Name.Local)] = strings.TrimSpace(one.Value)
		}
	}
	return marks
}

func officeYes(said string) bool {
	switch strings.ToLower(said) {
	case "1", "true", "on":
		return true
	}
	return false
}

func officeNo(said string) bool {
	switch strings.ToLower(said) {
	case "0", "false", "off", "none":
		return true
	}
	return false
}

func (reading *officeReading) begins(element xml.StartElement) {
	looks, marks, name := reading.looks, marked(element), strings.ToLower(element.Name.Local)
	reading.leads(name, element)
	for _, mark := range []string{"formula", "expression", "instr"} {
		reading.asks(marks[mark], mark == "instr")
	}
	for _, mark := range []string{"author", "lastauthor"} {
		reading.person(mark, marks[mark])
	}
	if name == "person" || name == "cmauthor" {
		reading.person(name, marks["displayname"]+marks["name"])
	}
	switch name {
	case "ddelink", "olelink", "dde-source", "dde-connection-decl":
		looks.found(shareFoundOutside, reading.where, "it asks another program: "+name)
	case "sheet":
		if state := strings.ToLower(marks["state"]); state == "hidden" || state == "veryhidden" {
			reading.sheet(marks["name"])
		}
	case "style":
		reading.style = marks["name"] + marks["styleid"]
	case "text-properties":
		if officeNo(marks["display"]) {
			reading.unseenStyle()
		}
	case "table-properties":
		if officeNo(marks["display"]) {
			reading.unseen[reading.style] = true
		}
	case "table":
		if style := marks["style-name"]; style != "" && reading.unseen[style] {
			reading.sheet(marks["name"])
		}
	case "col", "row":
		if officeYes(marks["hidden"]) {
			reading.hidden++
		}
	case "sld":
		if officeNo(marks["show"]) {
			reading.hidden++
		}
	case "table-row", "table-column":
		if shown := marks["visibility"]; shown == "collapse" || shown == "filter" {
			reading.hidden++
		}
	case "filtercolumn":
		reading.hidden++
	case "r":
		reading.run.Reset()
		reading.faded = false
	case "vanish":
		if !officeNo(marks["val"]) {
			reading.faded = true
			reading.unseenStyle()
		}
	case "color":
		if shade := strings.ToUpper(marks["val"]); shade == "FFFFFF" || shade == "FEFEFE" {
			reading.faded = true
		}
	case "meta":
		reading.about = strings.ToLower(marks["name"])
	case "fldchar":
		switch strings.ToLower(marks["fldchartype"]) {
		case "begin":
			reading.fields++
		case "end":
			if reading.fields--; reading.fields <= 0 {
				reading.fieldEnds()
			}
		}
	}
}

func (reading *officeReading) ends(name, said string) {
	looks := reading.looks
	switch name {
	case "f", "formula", "formula1", "formula2", "definedname":
		reading.asks(said, false)
	case "instrtext", "delinstrtext":
		reading.field.WriteString(said)
		if reading.fields <= 0 {
			reading.fieldEnds()
		}
	case "r":
		if words := strings.TrimSpace(reading.run.String()); reading.faded && words != "" {
			looks.list(shareListed{What: shareListedUnseen, Where: reading.where, Text: "not shown, or as white as the page: " + words, Count: utf8.RuneCountInString(words)})
		}
		reading.run.Reset()
		reading.faded = false
	case "style":
		reading.style = ""
	case "meta":
		if reading.about == "creator" || reading.about == "lastsaveby" {
			reading.person(reading.about, said)
		}
	case "creator", "lastmodifiedby", "initial-creator", "manager", "company", "author":
		reading.person(name, said)
	}
}

// leads tells where an element leads outside, once pressed or by itself.
func (reading *officeReading) leads(name string, element xml.StartElement) {
	marks := marked(element)
	if name == "relationship" {
		if elsewhere := strings.EqualFold(marks["targetmode"], "external"); elsewhere || leadsAway(marks["target"]) {
			reading.leadsTo(marks["target"], strings.HasSuffix(strings.ToLower(marks["type"]), "/hyperlink"))
		}
		return
	}
	for _, mark := range element.Attr {
		target := strings.TrimSpace(mark.Value)
		switch strings.ToLower(mark.Name.Local) {
		case "href":
			// A shape of an older drawing has the address it is pressed for as its own.
			if leadsAway(target) {
				reading.leadsTo(target, name == "a" || mark.Name.Space == "" || name == "event-listener" && marks["action"] == "show")
			}
		case "src":
			if leadsAway(target) {
				reading.leadsTo(target, false)
			}
		}
	}
}

func leadsAway(target string) bool {
	return bringin.Outside(target) || shareSchemePattern.MatchString(target)
}

func (reading *officeReading) leadsTo(target string, pressed bool) {
	if pressed {
		reading.looks.link(reading.where, target, "")
	} else {
		reading.looks.found(shareFoundOutside, reading.where, target)
	}
}

// asks tells what a formula or a field asks for by itself, or makes an address of.
func (reading *officeReading) asks(said string, field bool) {
	switch {
	case officeCallsPattern.MatchString(said), field && officeFieldsPattern.MatchString(said):
		reading.looks.found(shareFoundOutside, reading.where, said)
	case officeLinksPattern.MatchString(said):
		reading.looks.list(shareListed{What: shareListedFormula, Where: reading.where, Text: strings.TrimSpace(said)})
	}
}

// unseenStyle lists a style whose words aren't shown.
func (reading *officeReading) unseenStyle() {
	if reading.style != "" {
		reading.looks.list(shareListed{What: shareListedUnseen, Where: reading.where, Text: "words of a style that aren't shown: " + reading.style})
	}
}

func (reading *officeReading) fieldEnds() {
	reading.asks(reading.field.String(), true)
	reading.field.Reset()
	reading.fields = 0
}

func (reading *officeReading) sheet(name string) {
	reading.looks.list(shareListed{What: shareListedSheet, Where: reading.document, Text: name})
}

// person lists a name the document keeps, once a list.
func (reading *officeReading) person(as, name string) {
	if name = strings.TrimSpace(name); name == "" || reading.people[name] {
		return
	}
	reading.people[name] = true
	reading.looks.list(shareListed{What: shareListedPerson, Where: reading.where + " " + as, Text: name})
}
