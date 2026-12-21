package webcopy

import (
	"fmt"
	"strings"
)

// How the parts of an HWPX file's text are copied: its head, its sections
// and its master pages (hwpx.go).

// hangulRoots are the parts copied by these rules, by what they begin with.
var hangulRoots = map[string]bool{"head": true, "sec": true, "masterPage": true}

// headParts are what the head keeps: how the text and the pages look and
// are numbered.
var headParts = map[string]bool{"beginNum": true, "refList": true, "forbiddenWordList": true, "compatibleDocument": true}

// hangulLeftOut are the elements no reader of the pages sees anything of:
// tracked changes and who made them, memos, hidden comments, index marks,
// bookmarks, what a shape is said to be, films and tags.
var hangulLeftOut = map[string]bool{"trackChanges": true, "trackChangeAuthors": true, "trackchageConfig": true, "trackChangeConfig": true,
	"insertBegin": true, "insertEnd": true, "memogroup": true, "memo": true, "hiddenComment": true, "indexmark": true, "bookmark": true,
	"shapeComment": true, "video": true, "metaTag": true}

// pageControls are what a run controls that lays its section's pages out
// and says nothing: it stays where the words about it were taken out.
var pageControls = map[string]bool{"colPr": true, "header": true, "footer": true, "pageNumCtrl": true, "pageHiding": true, "newNum": true, "pageNum": true}

// linkWords are the parameters of a link that aren't where it leads.
var linkWords = map[string]bool{"Prop": true, "Category": true, "TargetType": true, "DocOpenType": true}

func (file *hangul) start(part *cut, found *element) verdict {
	for _, attribute := range found.attributes {
		// Which tracked change made a run as it is.
		if strings.HasSuffix(attribute.Name.Local, "TcId") {
			found.without(attribute.Name.Local)
		}
	}
	switch at := len(part.path); {
	case at == 1 && !hangulRoots[found.name]:
		part.refuse(fmt.Errorf("%w: a part is %s", ErrUnsupported, found.name))
		return drop
	case at == 2 && part.path[0] == "head" && !headParts[found.name], hangulLeftOut[found.name]:
		file.leftOut()
		return drop
	}
	switch found.name {
	case "deleteBegin":
		file.deleting[found.value("Id")] = true
		file.leftOut()
		return drop
	case "deleteEnd":
		delete(file.deleting, found.value("Id"))
		return drop
	}
	if len(file.deleting) > 0 && file.deleted(part, found) {
		file.leftOut()
		return drop
	}
	said := keep
	switch found.name {
	case "p":
		file.changed = append(file.changed, false)
	case "linesegarray":
		// Where its lines broke, said of words some of which aren't copied.
		if len(file.changed) > 0 && file.changed[len(file.changed)-1] {
			return drop
		}
	case "ctrl":
		return await
	case "fieldBegin":
		if found.value("type") == "MEMO" {
			file.fields["id:"+found.value("id")], file.fields["field:"+found.value("fieldid")] = true, true
			file.leftOut()
			return drop
		}
		file.field = found.value("type")
		found.set("name", "")
	case "fieldEnd":
		if file.fields["id:"+found.value("beginIDRef")] || file.fields["field:"+found.value("fieldid")] {
			return drop
		}
	case "parameters":
		// What a field is made from, but for where a link leads.
		if part.within(1) == "fieldBegin" && file.field != "HYPERLINK" {
			file.leftOut()
			return drop
		}
		file.linking, said = part.within(1) == "fieldBegin", hold
	case "stringParam":
		file.param = found.value("name")
	case "masterPage":
		file.names(found.value("idRef"), "page")
	case "pic", "imgClip", "imgDim":
		file.clipping(part, found)
	case "img":
		file.clipping(part, found)
		file.names(found.value("binaryItemIDRef"), "picture")
	case "font":
		file.names(found.value("binaryItemIDRef"), "font")
	case "chart":
		file.names(found.value("chartIDRef"), "chart")
	case "ole":
		// An object kept in the document is another file: its picture alone is drawn.
		found.without("binaryItemIDRef")
	}
	if address := found.value("href"); address != "" && !safeAddress(address) {
		found.without("href")
	}
	if part.within(1) == "ctrl" {
		part.letGo(false)
	}
	return said
}

// deleted says whether an element begun within a tracked deletion is taken
// out with it: words and what stands among them, but how the pages are laid
// out.
func (file *hangul) deleted(part *cut, found *element) bool {
	switch part.within(1) {
	case "run":
		return found.name != "t" && found.name != "secPr" && found.name != "ctrl"
	case "ctrl":
		return !pageControls[found.name]
	case "t":
		return true
	}
	return false
}

func (file *hangul) text(part *cut, words string) string {
	switch within := part.within(0); {
	case len(file.deleting) > 0 && within == "t":
		file.leftOut()
		return ""
	case within == "stringParam" && file.linking && !linkWords[file.param]:
		// A link that leads to a place on its writer's computer, or one this can't tell, leads nowhere.
		address, _, _ := strings.Cut(strings.ReplaceAll(words, `\:`, ":"), ";")
		if !safeAddress(address) {
			part.letGo(true)
		}
	}
	return words
}

func (file *hangul) end(_ *cut, name string) {
	file.clipped(name)
	if name == "parameters" {
		file.linking = false
	}
	if name != "p" || len(file.changed) == 0 {
		return
	}
	// A paragraph a table or a box stands in is laid out by what is in them.
	changed := file.changed[len(file.changed)-1]
	file.changed = file.changed[:len(file.changed)-1]
	if changed && len(file.changed) > 0 {
		file.changed[len(file.changed)-1] = true
	}
}

// leftOut notes that something of the paragraph being copied was left out.
func (file *hangul) leftOut() {
	if len(file.changed) > 0 {
		file.changed[len(file.changed)-1] = true
	}
}
