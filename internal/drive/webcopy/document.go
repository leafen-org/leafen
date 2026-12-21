package webcopy

import (
	"regexp"
	"strings"
)

// document copies a Word document as it reads with its changes taken in: the
// words that show, with their looks, pictures, notes and the headers and
// footers its pages have.
type document struct {
	*office
	// hides says of each style, by its ID, whether words in it are hidden,
	// and ordinary is the style of a paragraph that names none.
	hides    map[string]bool
	ordinary string
	// linked are the places in the document its links lead to.
	linked map[string]bool
	// firstPages and evenPages say whether any page has a header of its own
	// for being a section's first, or an even one.
	firstPages, evenPages bool
	// notes are the notes the words that stay point to.
	notes map[string]bool
}

func (file *office) document() error {
	made := &document{office: file, hides: map[string]bool{}, linked: map[string]bool{}, notes: map[string]bool{}}
	relations, err := file.relations(file.main)
	if err != nil {
		return err
	}
	for _, each := range relations {
		if each.outside || file.parts[each.target] == nil {
			continue
		}
		switch each.kind {
		case "styles":
			err = made.readStyles(each.target)
		case "settings":
			err = file.scan(each.target, cutRules{start: func(_ *cut, found *element) verdict {
				made.evenPages = made.evenPages || found.name == "evenAndOddHeaders" && !off(found)
				return keep
			}})
		}
		if err != nil {
			return err
		}
	}
	err = file.scan(file.main, cutRules{start: func(_ *cut, found *element) verdict {
		switch found.name {
		case "titlePg":
			made.firstPages = made.firstPages || !off(found)
		case "hyperlink":
			made.linked[found.value("anchor")] = true
		}
		return keep
	}})
	if err != nil {
		return err
	}
	return file.copy(file.main, made.body())
}

// off says whether a property that is on by being there says it isn't.
func off(found *element) bool {
	value := found.value("val")
	return value != "" && !isOn(value)
}

// readStyles finds the styles that hide the words set in them, by themselves
// or by the style each is made from.
func (made *document) readStyles(name string) error {
	says, from, all := map[string]bool{}, map[string]string{}, false
	style := ""
	err := made.scan(name, cutRules{start: func(part *cut, found *element) verdict {
		switch found.name {
		case "style":
			style = found.value("styleId")
			from[style] = ""
			if found.on("default") && found.value("type") == "paragraph" {
				made.ordinary = style
			}
		case "basedOn":
			from[style] = found.value("val")
		case "vanish", "specVanish":
			switch {
			case part.within(1) == "rPr" && part.within(2) == "style":
				says[style] = !off(found)
			case part.within(2) == "rPrDefault":
				all = !off(found)
			}
		}
		return keep
	}})
	for style := range from {
		made.hides[style] = all
		for next, steps := style, 0; next != "" && steps < 100; next, steps = from[next], steps+1 {
			if hidden, said := says[next]; said {
				made.hides[style] = hidden
				break
			}
		}
	}
	made.hides[""] = all
	return err
}

// leftOut are the elements no reader sees anything of: what was taken out
// and where it was moved from, how things looked before, comments, who may
// change what, and what stands behind a form's or a bound field.
var leftOut = map[string]bool{
	"del": true, "moveFrom": true, "delText": true, "delInstrText": true, "moveFromRangeStart": true, "moveFromRangeEnd": true, "moveToRangeStart": true,
	"moveToRangeEnd": true, "rPrChange": true, "pPrChange": true, "sectPrChange": true, "tblPrChange": true, "trPrChange": true, "tcPrChange": true,
	"tblGridChange": true, "tblPrExChange": true, "numberingChange": true, "cellMerge": true, "cellIns": true,
	"commentRangeStart": true, "commentRangeEnd": true, "commentReference": true, "annotationRef": true, "permStart": true, "permEnd": true, "proofErr": true,
	"sdtPr": true, "sdtEndPr": true, "smartTagPr": true, "customXmlPr": true, "fldData": true, "ffData": true, "bookmarkEnd": true,
	"OLEObject": true, "control": true, "subDoc": true, "printerSettings": true, "rsid": true, "latentStyles": true, "aliases": true, "contentPart": true,
}

// savedAs are the marks a program leaves on what it wrote in one sitting.
var savedAs = regexp.MustCompile(`^(?:rsid[A-Za-z]*|paraId|textId)$`)

// run is how words being copied stand: hidden by what is said of them
// themselves, or else by their style.
type run struct{ said, hidden, styled bool }

// reading is where in a part of the document the copying is: the paragraphs,
// runs and table cells it is within, a text box's in those it stands in.
type reading struct {
	made *document
	// comes says whether a relationship's part comes along.
	comes func(id string) bool
	// paragraphs say whether their style hides words, and cells whether a
	// merged cell covers them.
	paragraphs, cells []bool
	runs              []run
	// field is what was read of the field last begun.
	field string
}

// words are the rules for the document's body, its headers, footers and notes.
func (made *document) words() (cutRules, *reading) {
	at := &reading{made: made, comes: func(string) bool { return false }}
	return cutRules{start: at.start, text: at.text, end: at.end}, at
}

func (at *reading) start(part *cut, found *element) verdict {
	for _, attribute := range found.attributes {
		if savedAs.MatchString(attribute.Name.Local) {
			found.without(attribute.Name.Local)
		}
	}
	if leftOut[found.name] || strings.HasPrefix(found.name, "customXml") && strings.Contains(found.name, "Range") {
		if found.name == "del" && part.within(1) == "trPr" {
			part.letGo(true)
		}
		return drop
	}
	switch found.name {
	case "footnote", "endnote":
		if kind := found.value("type"); (kind == "" || kind == "normal") && !at.made.notes[found.name+":"+found.value("id")] {
			return drop
		}
	case "p":
		at.paragraphs = append(at.paragraphs, at.made.hides[at.made.ordinary])
	case "pStyle":
		if len(at.paragraphs) > 0 {
			at.paragraphs[len(at.paragraphs)-1] = at.made.hides[found.value("val")]
		}
	case "r":
		at.runs = append(at.runs, run{styled: len(at.paragraphs) > 0 && at.paragraphs[len(at.paragraphs)-1]})
		return hold
	case "rStyle":
		if len(at.runs) > 0 && part.within(2) == "r" && at.made.hides[found.value("val")] {
			at.runs[len(at.runs)-1].styled = true
		}
	case "vanish", "specVanish":
		if len(at.runs) > 0 && part.within(2) == "r" {
			at.runs[len(at.runs)-1].said, at.runs[len(at.runs)-1].hidden = true, !off(found)
		}
	case "tr", "drawing", "pict", "object":
		return hold
	case "hidden":
		if part.within(1) == "trPr" && !off(found) {
			part.letGo(true)
		}
	case "tc":
		at.cells = append(at.cells, false)
		return hold
	case "cellDel":
		part.letGo(true)
		return drop
	case "vMerge", "hMerge":
		if len(at.cells) > 0 && found.value("val") != "restart" {
			at.cells[len(at.cells)-1] = true
		}
	case "ins", "moveTo":
		if within := part.within(1); within == "rPr" || within == "trPr" || within == "numPr" {
			return drop
		}
		found.only("id")
	case "hyperlink":
		if id := found.pointer("id"); id != "" && !at.comes(id) {
			found.without("id")
		}
		found.without("docLocation")
	case "bookmarkStart":
		if !at.made.linked[found.value("name")] {
			return drop
		}
		found.only("id", "name")
	case "headerReference", "footerReference":
		kind := found.value("type")
		if kind == "first" && !at.made.firstPages || kind == "even" && !at.made.evenPages || !at.comes(found.pointer("id")) {
			return drop
		}
	case "footnoteReference", "endnoteReference":
		part.points(strings.TrimSuffix(found.name, "Reference") + ":" + found.value("id"))
	case "fldSimple":
		found.set("instr", pageField("", found.value("instr")))
	case "fldChar":
		if found.value("fldCharType") == "begin" {
			at.field = ""
		}
	case "altChunk":
		// Another file's words in the place of these, read by none of these rules.
		part.refuse(ErrUnsupported)
	case "shape", "imagedata", "rect", "roundrect", "oval", "line", "group", "textbox":
		if strings.Contains(strings.ReplaceAll(found.value("style"), " ", ""), "visibility:hidden") {
			part.letGo(true)
		}
		found.without("alt", "title", "href", "src")
	}
	if said, is := extension(part, found); is {
		return said
	}
	return dropHidden(part, found, at.comes)
}

func (at *reading) text(part *cut, words string) string {
	if part.within(0) != "instrText" {
		return words
	}
	stays := pageField(at.field, words)
	at.field += words
	return stays
}

func (at *reading) end(part *cut, name string) {
	switch name {
	case "p":
		at.paragraphs = at.paragraphs[:len(at.paragraphs)-1]
	case "r":
		one := at.runs[len(at.runs)-1]
		at.runs = at.runs[:len(at.runs)-1]
		if one.said && one.hidden || !one.said && one.styled || len(at.cells) > 0 && at.cells[len(at.cells)-1] {
			part.letGo(true)
		}
	case "tc":
		at.cells = at.cells[:len(at.cells)-1]
	}
}

// page is how a header, a footer or the notes are copied.
func (made *document) page(relation) (part, bool) {
	rules, at := made.words()
	return part{rules: rules, told: func(_ []relation, comes func(string) bool) { at.comes = comes }, follows: map[string]follow{
		"image": made.picture, "hyperlink": link,
		"chart": func(of relation) (part, bool) {
			return made.chart(of, func(string) (bool, func(int) bool) { return false, func(int) bool { return false } })
		},
	}}, true
}

// body is how the document's main part is copied, with the parts its pages
// take their looks from.
func (made *document) body() part {
	how, _ := made.page(relation{})
	how.named = func(pointers map[string]bool) {
		for pointer := range pointers {
			made.notes[pointer] = true
		}
	}
	looks := func(relation) (part, bool) {
		return part{rules: cutRules{start: func(_ *cut, found *element) verdict {
			if leftOut[found.name] || found.name == "extLst" {
				return drop
			}
			return keep
		}}, follows: map[string]follow{"image": made.picture}}, true
	}
	fonts := func(relation) (part, bool) {
		return part{follows: map[string]follow{"font": func(relation) (part, bool) { return part{asIs: true}, true }}}, true
	}
	settings := func(relation) (part, bool) {
		return part{rules: cutRules{start: func(part *cut, found *element) verdict {
			if len(part.path) == 2 && !settingsKept[found.name] {
				return drop
			}
			return keep
		}}}, true
	}
	for kind, next := range map[string]follow{
		"header": made.page, "footer": made.page, "footnotes": made.page, "endnotes": made.page, "theme": looks, "styles": looks, "numbering": looks,
		"settings": settings, "fontTable": fonts,
	} {
		how.follows[kind] = next
	}
	how.always = []string{"footnotes", "endnotes", "theme", "styles", "numbering", "settings", "fontTable"}
	return how
}

// settingsKept are the document's settings its pages are laid out by.
var settingsKept = map[string]bool{
	"evenAndOddHeaders": true, "defaultTabStop": true, "autoHyphenation": true, "mirrorMargins": true, "gutterAtTop": true, "bookFoldPrinting": true,
	"characterSpacingControl": true, "footnotePr": true, "endnotePr": true, "compat": true, "themeFontLang": true, "clrSchemeMapping": true,
	"decimalSymbol": true, "listSeparator": true, "displayBackgroundShape": true,
}

// pageField is what stays of the words of a field, after those before them:
// the name of one that says a page's number or how many there are, which the
// pages are numbered by. What any other field is made from is on no page.
func pageField(before, words string) string {
	whole := before + words
	from := len(whole) - len(strings.TrimLeft(whole, " \t\r\n"))
	to := from
	for to < len(whole) && (whole[to] >= 'A' && whole[to] <= 'Z' || whole[to] >= 'a' && whole[to] <= 'z') {
		to++
	}
	name := strings.ToUpper(whole[from:to])
	switch {
	case name == "PAGE", name == "NUMPAGES":
		return whole[min(len(before), to):to] + " "
	case to == len(whole) && (strings.HasPrefix("PAGE", name) || strings.HasPrefix("NUMPAGES", name)):
		return words
	}
	return ""
}
