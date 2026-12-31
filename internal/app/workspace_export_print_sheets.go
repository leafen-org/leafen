package app

import (
	"fmt"
	"strings"
	"unicode"
)

// workspaceExportPrintSheet is one page the printable export prints: its
// article's id and the title its sheets carry at their foot.
type workspaceExportPrintSheet struct {
	articleID string
	title     string
}

// workspaceExportPrintFoot is how a sheet's foot is drawn: 10px gray type,
// the page's title starting 0.375in in from
// the paper's left, the sheet's number ending 0.375in in from its right and
// centered on the title's lines. A title too long for the line goes on in
// lines above it — the foot's box reaching up past the margin, so none is cut
// or pushed off the paper — its last line where a one-line title's is (a
// baseline about 0.44in above the paper's edge). A line of Korean, Chinese or
// Japanese is 15px apart and any other 11px (workspaceExportPrintLines). The
// number's place over more than
// one line, which no CSS can ask of the title beside it, is set where the
// export is printed (web/src/lib/printSheetFoot.ts).
const workspaceExportPrintFoot = `font:10px/11px Helvetica,Arial,"Apple SD Gothic Neo","Noto Sans KR",sans-serif;color:#888;` +
	`vertical-align:bottom;padding-bottom:.398in;margin-top:-8in`

// workspaceExportPrintTitleBox is the title's room on a sheet's foot: from
// 0.375in in on the left to just short of the number.
const workspaceExportPrintTitleBox = `;margin-inline-start:-.625in;width:calc(100% + 1.25in - 18px);text-align:start`

// workspaceExportPrintEastAsian are the letters a line breaks between
// anywhere.
var workspaceExportPrintEastAsian = []*unicode.RangeTable{unicode.Hangul, unicode.Han, unicode.Hiragana, unicode.Katakana}

// workspaceExportPrintBreakable lets a word too long for a foot's line break
// within it, at every 60th letter: margin boxes take no overflow-wrap, and
// such a word would run off the paper.
func workspaceExportPrintBreakable(title string) string {
	var broken strings.Builder
	run, previous := 0, rune(0)
	for _, character := range title {
		switch {
		case unicode.IsSpace(character) || unicode.In(character, workspaceExportPrintEastAsian...):
			run = 0
		case run >= 60 && !unicode.IsMark(character) && character != '\u200d' && previous != '\u200d':
			broken.WriteRune('\u200b')
			run = 1
		default:
			run++
		}
		broken.WriteRune(character)
		previous = character
	}
	return broken.String()
}

// workspaceExportPrintFootTitle is a title as the foot's CSS writes it.
func workspaceExportPrintFootTitle(title string) string {
	return workspaceExportCSSString(workspaceExportPrintBreakable(title))
}

// workspaceExportPrintLines is the rule that sets apart the lines of the
// title on the page named ("" for every page unnamed). A named page always
// says its own, or it would take the unnamed rule's.
func workspaceExportPrintLines(page, title string) string {
	height := "11px"
	for _, character := range title {
		if unicode.In(character, workspaceExportPrintEastAsian...) {
			height = "15px"
			break
		}
	}
	if page != "" {
		page = " " + page
	}
	return `@page` + page + `{@bottom-left{line-height:` + height + `}}`
}

// workspaceExportPrintSheetsCSS sets the printable export's sheets: an inch
// of margin all round, nothing at
// the head, and at the foot the page's title on the left and the sheet's
// number on the right. The foot's words are the document's own margin
// boxes, and a browser that draws them leaves out its own header and footer
// in their place (the date, the title, the address and the sheet count its
// print window adds) — the empty box at the head does the same for the
// header — so the server's address never prints whatever the print window
// is set to. Each printed page — the exported page, a subpage, a database,
// a row page — is a named page whose sheets carry its own title; the empty
// line the HTML export ends its document with, outside every page, is left
// out, or it would print a blank last sheet of its own.
//
// The sheets break by one rule of their own: a heading stays with the block
// after it, so none is left alone at a sheet's foot. Chrome
// keeps them together by the heading's break-after; WebKit (Safari, the
// desktop app) leaves that out, so each heading also carries an unseen
// two-line tail it may not be parted from, which moves it to the next sheet
// when the block after it couldn't start under it, and takes no room
// otherwise. A database's name over its table is one of them, a block here:
// inline, as on screen, it takes no such rule. A code block moves to the
// next sheet whole; a table breaks between its rows
// (workspaceExportDocumentCSS), its header row printed again on the next
// sheet; and every other block breaks across sheets.
func workspaceExportPrintSheetsCSS(title string, sheets []workspaceExportPrintSheet) string {
	const heading, toggleHeading = `:is(h1,h2,h3,h4):not(summary>*)`, `summary:has(>h1,>h2,>h3,>h4)`
	var css strings.Builder
	css.WriteString(`<style>@page{margin:1in;@top-center{content:""}@bottom-left{content:` + workspaceExportPrintFootTitle(title) + `;` +
		workspaceExportPrintFoot + workspaceExportPrintTitleBox + `}@bottom-right{content:counter(page);` +
		workspaceExportPrintFoot + `;margin-inline-end:-.625in;text-align:end;white-space:nowrap}}` +
		workspaceExportPrintLines("", title) +
		heading + `,` + toggleHeading + `{break-after:avoid;break-inside:avoid}` +
		heading + `::after,` + toggleHeading + `::after{content:"";display:block;height:3rem;margin-bottom:-3rem}` +
		`div.collection-content{display:flow-root}h4.collection-title{display:block}` +
		`pre.code{break-inside:avoid}body>span.sans:empty{display:none}`)
	name := ""
	for index, sheet := range sheets {
		name = fmt.Sprintf("leafen-sheet-%d", index+1)
		css.WriteString(`[id=` + workspaceExportCSSString(sheet.articleID) + `]{page:` + name + `}@page ` + name +
			`{@bottom-left{content:` + workspaceExportPrintFootTitle(sheet.title) + `}}` + workspaceExportPrintLines(name, sheet.title))
	}
	if name != "" {
		// The document's end, past the last page, is that page's too, or the
		// change of page would start a blank sheet.
		css.WriteString(`body{page:` + name + `}`)
	}
	css.WriteString(`</style>`)
	return css.String()
}

// workspaceExportCSSString writes text as a CSS string in a <style>
// element: quotes and backslashes escaped, line breaks and other control
// characters by their code, and "<", ">" and "&" by theirs, so no title
// closes the element.
func workspaceExportCSSString(text string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	for _, character := range text {
		switch {
		case character == '"' || character == '\\':
			quoted.WriteByte('\\')
			quoted.WriteRune(character)
		case character < 0x20 || character == 0x7f || character == '<' || character == '>' || character == '&':
			fmt.Fprintf(&quoted, "\\%x ", character)
		default:
			quoted.WriteRune(character)
		}
	}
	quoted.WriteByte('"')
	return quoted.String()
}
