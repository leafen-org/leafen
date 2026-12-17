package drive

// A new presentation's empty boxes say what to put in them in the language
// its person reads Leafen in, as the original's say it in theirs (제목을
// 추가하려면 클릭하세요.): the blank file's layouts give their title, subtitle
// and text boxes those words as prompts of their own, which the presentation
// engine shows in such a box of a slide until something is written in it —
// the slides added later from the same layouts too —, and PowerPoint as well.

import (
	"regexp"
	"strings"
)

// pptxType is the type a presentation is kept as.
const pptxType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"

// placeholderPrompts are a new presentation's prompts by language and by the
// kind of box ("title", "subTitle", "body"); English keeps the engine's own.
var placeholderPrompts = map[string]map[string]string{
	"ko": {"title": "제목을 추가하려면 클릭하세요.", "subTitle": "부제목을 추가하려면 클릭하세요.", "body": "텍스트를 추가하려면 클릭하세요."},
}

// layoutPart is a slide layout of the blank presentation.
var layoutPart = regexp.MustCompile(`^ppt/slideLayouts/slideLayout\d+\.xml$`)

// layoutShape is a shape of a layout, and placeholderMark the mark that makes
// one a placeholder, with what it says of its kind.
var (
	layoutShape     = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	placeholderMark = regexp.MustCompile(`<p:ph\b([^>]*?)/>`)
	placeholderType = regexp.MustCompile(`\btype="([^"]*)"`)
)

// emptyText is the empty paragraph that ends a blank layout's box.
const emptyText = "<a:p/></p:txBody>"

// blankPresentationInLanguage is the blank presentation with its layouts'
// title, subtitle and text boxes prompting in the person's language; nil
// where they stay as they are.
func blankPresentationInLanguage(blank []byte, code string) []byte {
	tag, _ := wordLanguage(code)
	if tag == "" {
		return nil
	}
	prompts := placeholderPrompts[strings.SplitN(tag, "-", 2)[0]]
	if prompts == nil {
		return nil
	}
	return rewriteParts(blank, func(name string, content []byte) ([]byte, bool) {
		if !layoutPart.MatchString(name) {
			return content, false
		}
		changed := false
		next := layoutShape.ReplaceAllFunc(content, func(shape []byte) []byte {
			mark := placeholderMark.FindSubmatch(shape)
			if mark == nil || strings.Contains(string(mark[1]), "hasCustomPrompt") || !strings.Contains(string(shape), emptyText) {
				return shape
			}
			words := prompts[promptKind(mark[1])]
			if words == "" {
				return shape
			}
			changed = true
			said := strings.Replace(string(shape), string(mark[0]), `<p:ph`+string(mark[1])+` hasCustomPrompt="1"/>`, 1)
			said = strings.Replace(said, emptyText, `<a:p><a:r><a:rPr lang="`+tag+`"/><a:t>`+words+`</a:t></a:r></a:p></p:txBody>`, 1)
			return []byte(said)
		})
		return next, changed
	})
}

// promptKind is which prompt a placeholder of these attributes takes: a
// title's, a subtitle's or a text box's ("" for a date, a footer, a number,
// a picture's and the other kinds the engine prompts for itself). A box that
// names no kind holds content, as a text box does.
func promptKind(attributes []byte) string {
	kind := "obj"
	if found := placeholderType.FindSubmatch(attributes); found != nil {
		kind = string(found[1])
	}
	switch kind {
	case "title", "ctrTitle":
		return "title"
	case "subTitle":
		return "subTitle"
	case "body", "obj":
		return "body"
	}
	return ""
}
