package webcopy

import "strings"

// A slide may give a thing in two forms, one for programs that know a later
// feature and one for those that don't (mc:AlternateContent): an equation,
// as words of math and as a picture of them. The page that plays a published
// presentation draws one form, so the copy keeps that form alone, and what
// the others hold, which nobody reading the page sees, stays behind.
//
// The form drawn is the page's drawer's: the first choice whose requirements
// are all of the presentation's and drawing's own kinds — or of the 2010
// drawing kind, where all it holds of that kind is math —, else the
// fallback. Where the math is the form kept, the drawer still turns to the
// fallback if it can't read the math; so that comes along too, without its
// words.

// mathSpace is the 2010 drawing kind an equation's math is written in.
const mathSpace = "http://schemas.microsoft.com/office/drawing/2010/main"

// drawnSpaces are the kinds a choice may require for the page to draw it.
var drawnSpaces = map[string]bool{
	"http://schemas.openxmlformats.org/presentationml/2006/main": true, "http://purl.oclc.org/ooxml/presentationml/main": true,
	"http://schemas.openxmlformats.org/drawingml/2006/main": true, "http://purl.oclc.org/ooxml/drawingml/main": true,
	"http://schemas.openxmlformats.org/drawingml/2006/chart": true, "http://purl.oclc.org/ooxml/drawingml/chart": true,
	"http://schemas.openxmlformats.org/drawingml/2006/diagram": true, "http://purl.oclc.org/ooxml/drawingml/diagram": true,
	"http://schemas.microsoft.com/office/drawing/2008/diagram": true, "http://schemas.microsoft.com/office/drawing/2016/SVG/main": true,
}

// choices are, through one part, the alternatives open and what is known of
// the names of kinds.
type choices struct {
	spaces map[string]string
	open   []*alternative
	// wordless is how deep the fallback kept without its words is; 0 for none.
	wordless int
}

type alternative struct {
	depth  int
	spaces map[string]string
	chosen bool
	math   bool
	// checking is the choice of math held till its end: the prefixes of the
	// math kind, how many math elements it holds, and whether it holds another
	// element of that kind, which has the drawer turn from it.
	checking *mathCheck
}

type mathCheck struct {
	depth    int
	prefixes map[string]bool
	maths    int
	other    bool
}

// declared adds the names of kinds an element declares to those known.
func declared(found *element, known map[string]string) map[string]string {
	spaces := map[string]string{}
	for prefix, space := range known {
		spaces[prefix] = space
	}
	for _, attribute := range found.attributes {
		if attribute.Name.Space == "xmlns" {
			spaces[attribute.Name.Local] = attribute.Value
		}
	}
	return spaces
}

// start says what becomes of an element that is part of an alternative, and
// whether it is one.
func (made *choices) start(part *cut, found *element) (verdict, bool) {
	depth := len(part.path)
	if depth == 1 {
		made.spaces = declared(found, nil)
		return keep, false
	}
	var top *alternative
	if len(made.open) > 0 {
		top = made.open[len(made.open)-1]
	}
	if top != nil && top.checking != nil && made.spaces != nil && top.checking.prefixes[found.prefix] {
		if found.name == "m" {
			top.checking.maths++
		} else {
			top.checking.other = true
		}
	}
	switch {
	case found.name == "AlternateContent":
		known := made.spaces
		if top != nil {
			known = top.spaces
		}
		made.open = append(made.open, &alternative{depth: depth, spaces: declared(found, known)})
		return keep, true
	case top == nil || depth != top.depth+1:
		return keep, false
	case found.name == "Choice":
		if top.chosen {
			return drop, true
		}
		spaces := declared(found, top.spaces)
		math := map[string]bool{}
		for _, prefix := range strings.Fields(found.value("Requires")) {
			switch space := spaces[prefix]; {
			case drawnSpaces[space]:
			case space == mathSpace:
				math[prefix] = true
			default:
				return drop, true
			}
		}
		if len(math) == 0 {
			top.chosen = true
			return keep, true
		}
		top.checking = &mathCheck{depth: depth, prefixes: math}
		return hold, true
	case found.name == "Fallback":
		if top.chosen && !top.math {
			return drop, true
		}
		if top.math {
			made.wordless = depth
		}
		top.chosen = true
		return keep, true
	}
	return keep, false
}

// end hears an element that stayed end: a choice of math kept or let go, an
// alternative closed.
func (made *choices) end(part *cut, name string) {
	if len(made.open) == 0 {
		return
	}
	top := made.open[len(made.open)-1]
	depth := len(part.path)
	switch {
	case name == "Choice" && top.checking != nil && top.checking.depth == depth:
		drawn := top.checking.maths > 0 && !top.checking.other
		part.letGo(!drawn)
		top.chosen, top.math, top.checking = drawn, drawn, nil
	case name == "Fallback" && made.wordless == depth:
		made.wordless = 0
	case name == "AlternateContent" && top.depth == depth:
		made.open = made.open[:len(made.open)-1]
	}
}

// wordsLeft says whether the words at this point are left out: those of a
// fallback kept beside the math drawn in its place.
func (made *choices) wordsLeft(part *cut) bool {
	return made.wordless > 0 && len(part.path) > made.wordless && part.within(0) == "t"
}
