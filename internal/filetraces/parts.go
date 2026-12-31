package filetraces

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"hash/crc32"
	"regexp"
	"slices"
	"strings"
)

// Where an office document names who wrote it, by its kind and part. A
// comment or a change keeps what it says and loses its writer's name, all of
// one name after (author), so that nothing in it leads to someone; the
// addresses and numbers of accounts beside a name are emptied.

// noAccount stands for an organization's or an account's number that a part
// has to have.
const noAccount = "{00000000-0000-0000-0000-000000000000}"

func emptied(string) string { return "" }

// ruleOf is how a part is written again; nil for one that names no one.
func (written *document) ruleOf(name string) func(*xmlTag) {
	switch written.kind {
	case documentOOXML:
		return written.ooxmlRule(name)
	case documentODF:
		switch base := name[strings.LastIndex(name, "/")+1:]; base {
		case "meta.xml", "content.xml", "styles.xml":
			return written.odf(base == "meta.xml")
		}
	case documentHWPX:
		return written.hwpxRule(name)
	}
	return nil
}

func (written *document) ooxmlRule(name string) func(*xmlTag) {
	in := func(folder string) bool { return strings.HasPrefix(name, folder) && strings.HasSuffix(name, ".xml") }
	switch {
	case strings.HasSuffix(name, ".rels"):
		return func(tag *xmlTag) {
			if place, local := localPlace(tag.value("Target")); local && tag.name == "Relationship" {
				tag.set("Target", place)
			}
		}
	case name == "docprops/core.xml":
		return emptying("creator", "lastModifiedBy")
	case name == "docprops/app.xml":
		return emptying("Company", "Manager")
	case name == "docprops/custom.xml":
		// Named by whoever made it, so every one of them in words: a program keeps account names and addresses here.
		return emptying("lpwstr", "lpstr", "bstr")
	case strings.HasPrefix(name, "docmetadata/"):
		return func(tag *xmlTag) {
			if tag.name == "label" {
				tag.set("siteId", noAccount)
			}
		}
	case in("customxml/item"):
		people := false
		return func(tag *xmlTag) {
			for _, attribute := range tag.attributes {
				people = people || attribute.prefix == "xmlns" && strings.HasSuffix(attribute.value, "/office/2006/metadata/properties")
			}
			if people && slices.Contains([]string{"DisplayName", "AccountId", "Email", "AccountType"}, tag.name) {
				tag.words = emptied
			}
		}
	case strings.Contains(name, "/documenttasks/"):
		return func(tag *xmlTag) {
			for _, attribute := range []string{"userId", "userName", "userProvider"} {
				tag.set(attribute, "")
			}
		}
	case in("word/people"):
		return func(tag *xmlTag) { tag.drop = tag.name == "person" }
	case in("word/"):
		return func(tag *xmlTag) {
			for index := range tag.attributes {
				if attribute := &tag.attributes[index]; attribute.prefix == "w" && attribute.name == "author" && attribute.value != written.author {
					attribute.value, attribute.changed = written.author, true
				} else if attribute.prefix == "w" && attribute.name == "initials" && attribute.value != "" {
					attribute.value, attribute.changed = "", true
				}
			}
			if tag.name == "connectString" {
				tag.set("val", withoutLogin(tag.value("val")))
			}
			if tag.name == "vanish" && !slices.Contains([]string{"0", "false", "off"}, tag.value("val")) {
				written.said.HiddenWords = written.said.HiddenWords || name == "word/document.xml"
			}
		}
	case name == "xl/workbook.xml":
		return func(tag *xmlTag) {
			switch tag.name {
			case "absPath":
				tag.set("url", "")
			case "fileSharing":
				tag.set("userName", "")
			case "sheet":
				if state := tag.value("state"); state == "hidden" || state == "veryHidden" {
					written.said.HiddenSheets++
				}
			}
		}
	case name == "xl/connections.xml":
		return func(tag *xmlTag) {
			tag.set("connection", withoutLogin(tag.value("connection")))
			for _, attribute := range []string{"sourceFile", "odcFile"} {
				if place, local := localPlace(tag.value(attribute)); local {
					tag.set(attribute, place)
				}
			}
		}
	case in("xl/comments"):
		written.called = nil
		return func(tag *xmlTag) {
			switch tag.name {
			case "author":
				tag.words = func(name string) string {
					// The mark of a thread, whose writer is among the persons.
					if strings.HasPrefix(name, "tc={") {
						return name
					}
					written.called = append(written.called, name)
					return written.author
				}
			case "t":
				tag.words = written.withoutCaller
			}
		}
	case in("xl/persons/"):
		return func(tag *xmlTag) {
			if tag.name == "person" {
				tag.set("displayName", written.author)
				tag.set("userId", written.author)
				tag.set("providerId", "None")
			}
		}
	case in("xl/revisions/"):
		return func(tag *xmlTag) {
			tag.set("userName", written.author)
			if tag.name == "userInfo" {
				tag.set("name", written.author)
			}
		}
	case in("xl/pivotcache/"):
		return func(tag *xmlTag) {
			if tag.name == "pivotCacheDefinition" {
				tag.set("refreshedBy", written.author)
			}
		}
	case name == "ppt/commentauthors.xml", name == "ppt/authors.xml":
		return func(tag *xmlTag) {
			if tag.name != "cmAuthor" && tag.name != "author" {
				return
			}
			tag.set("name", written.author)
			tag.set("initials", "")
			tag.set("userId", written.author)
			tag.set("providerId", "None")
		}
	case in("ppt/changesinfos/"):
		return func(tag *xmlTag) {
			if tag.name == "chgData" {
				tag.set("name", written.author)
				tag.set("userId", "")
			}
		}
	case in("ppt/slides/"):
		return func(tag *xmlTag) {
			if show := tag.value("show"); tag.name == "sld" && (show == "0" || show == "false") {
				written.said.HiddenSlides++
			}
		}
	}
	return nil
}

var connectionLogin = regexp.MustCompile(`(?i)\b(password|pwd|user id|uid|workstation id)\s*=[^;]*;?`)

// withoutLogin is how a document reaches a database without who it does as.
func withoutLogin(connection string) string { return connectionLogin.ReplaceAllString(connection, "") }

// emptying empties the words of the elements named.
func emptying(names ...string) func(*xmlTag) {
	return func(tag *xmlTag) {
		if slices.Contains(names, tag.name) {
			tag.words = emptied
		}
	}
}

// withoutCaller is a workbook comment's words without the name its program
// writes before them: "Kim:" and what they say.
func (written *document) withoutCaller(words string) string {
	for _, name := range written.called {
		if rest, called := strings.CutPrefix(words, name+":"); called && name != "" {
			return written.author + ":" + rest
		}
	}
	return words
}

// odf is an OpenDocument part's: its metadata's, or its text's.
func (written *document) odf(meta bool) func(*xmlTag) {
	return func(tag *xmlTag) {
		if place, local := localPlace(tag.value("href")); local {
			tag.set("href", place)
		}
		switch tag.prefix + ":" + tag.name {
		case "dc:creator":
			tag.words = func(string) string {
				if meta {
					return ""
				}
				return written.author
			}
		case "meta:initial-creator", "meta:printed-by", "meta:creator-initials", "meta:user-defined":
			tag.words = emptied
		case "style:style":
			written.style = tag.value("name")
		case "style:table-properties":
			if tag.value("display") == "false" {
				written.hidden[written.style] = true
			}
		case "table:table":
			if written.hidden[tag.value("style-name")] {
				written.said.HiddenSheets++
			}
		case "text:hidden-text", "text:hidden-paragraph":
			written.said.HiddenWords = true
		}
	}
}

func (written *document) hwpxRule(name string) func(*xmlTag) {
	switch {
	case strings.HasSuffix(name, ".hpf"):
		return func(tag *xmlTag) {
			if who := strings.ToLower(tag.value("name")); tag.name == "meta" && (who == "creator" || who == "lastsaveby" || who == "manager" || who == "company") {
				tag.words = emptied
			}
		}
	case strings.HasPrefix(name, "contents/") && strings.HasSuffix(name, ".xml"):
		return func(tag *xmlTag) {
			for _, attribute := range []string{"href", "path"} {
				if place, local := localPlace(tag.value(attribute)); local {
					tag.set(attribute, place)
				}
			}
			switch tag.name {
			case "trackChangeAuthor":
				tag.set("name", written.author)
			case "stringParam":
				switch tag.value("name") {
				case "Author":
					tag.words = func(string) string { return written.author }
				case "Path", "Command":
					tag.words = hangulPlace
				}
			case "hiddenComment":
				written.said.HiddenWords = true
			}
		}
	}
	return nil
}

// hangulPlace is where a Hangul link goes, a place on a computer as its last
// part alone: "C\:\\Users\\kim\\form.hwp;1;0;0;" keeps form.hwp and what follows.
func hangulPlace(words string) string {
	at, rest, more := strings.Cut(words, ";")
	place, local := localPlace(strings.ReplaceAll(at, `\:`, ":"))
	if !local {
		return words
	}
	if more {
		place += ";" + rest
	}
	return place
}

// wordsRules are a drawing's written in words (SVG), and an OpenDocument's
// written as one part: what its program says of it and where it was saved.
func wordsRules(said *Said, author string) func(*xmlTag) {
	flat := &document{kind: documentODF, author: author, said: said, hidden: map[string]bool{}}
	office, first := flat.odf(false), true
	drawing := true
	return func(tag *xmlTag) {
		if first {
			first, drawing = false, tag.name != "document"
		}
		if !drawing {
			office(tag)
			return
		}
		tag.drop = tag.name == "metadata"
		for _, attribute := range []string{"docname", "docbase", "absref", "export-filename"} {
			tag.set(attribute, "")
		}
		if place, local := localPlace(tag.value("href")); local {
			tag.set("href", place)
		}
	}
}

// packEntry writes a part made anew, packed as it was packed. The same words
// give the same bytes as long as the server packs them alike: a later Go may
// pack them otherwise, and nothing else here changes from one time to the next.
func packEntry(into *zip.Writer, header zip.FileHeader, content []byte) error {
	header.CRC32, header.UncompressedSize64 = crc32.ChecksumIEEE(content), uint64(len(content))
	if header.Method == zip.Deflate {
		packed := bytes.Buffer{}
		writer, err := flate.NewWriter(&packed, flate.DefaultCompression)
		if err != nil {
			return err
		}
		if _, err := writer.Write(content); err != nil {
			return err
		}
		if err := writer.Close(); err != nil {
			return err
		}
		content = packed.Bytes()
	} else {
		header.Method = zip.Store
	}
	header.CompressedSize64 = uint64(len(content))
	to, err := into.CreateRaw(&header)
	if err == nil {
		_, err = to.Write(content)
	}
	return err
}
