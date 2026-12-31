package app

import (
	"strings"
	"time"
)

// The code of an HTML or printable export. It holds its colors as the pieces
// of the code they color (code_colors.go) and the rules that color them, so
// it shows them with no script and no request outside the file, on paper too.

const (
	// workspaceExportCodeColorTime is how long one code may take to color. The
	// most a page is likely to hold takes a small part of it.
	workspaceExportCodeColorTime = 2 * time.Second
	// workspaceExportCodeColorsTime is how long all of an export's may
	// take together: every other export on the server waits for this one, so
	// what is left past it is written plain.
	workspaceExportCodeColorsTime = time.Minute
)

// codeHTML writes a code block as a <pre> of the "code code-wrap" class, its
// language its syntax by Prism's name (codeLanguagePrismNames; none for plain
// text and ASCII art), and with a caption as a figure holding it and the
// caption, named by the block. Its words have their language's colors
// (codeWordsHTML).
func (renderer *workspaceExportRenderer) codeHTML(block *workspaceExportDocBlock, id string) string {
	syntax, language := "", strings.TrimSpace(mapString(block.Content, "language"))
	text := renderer.codeWordsHTML(workspaceExportPlainText(block.Runs), language)
	codeClass := ""
	if _, unmarked := unmarkedCodeLanguageNames[language]; language != "" && language != plainTextCodeLanguage && !unmarked {
		if prism := codeLanguagePrismNames[language]; prism != "" {
			language = prism
		}
		syntax = ` data-notion-code-syntax="` + workspaceExportEscape(language) + `"`
		codeClass = ` class="language-` + workspaceExportEscape(language) + `"`
	}
	code := `<code` + codeClass + ` style="white-space:pre-wrap;word-break:break-all">` +
		text + "</code></pre>"
	if renderer.mode == workspaceExportModePrint && strings.TrimSpace(mapString(block.Content, "language")) == "mermaid" {
		// A printed diagram is drawn where its page shows it, which the
		// app does before printing (printExportMermaid.ts).
		syntax += ` data-mermaid-shown="` + workspaceExportMermaidShown(mapString(block.Content, "previewFormat")) + `"`
	}
	caption := renderer.captionHTML(block)
	if caption == "" {
		return `<pre ` + id + ` class="code code-wrap"` + syntax + ">" + code
	}
	return `<figure ` + id + syntax + `><pre class="code code-wrap"` + syntax + ">" + code + caption + "</figure>"
}

// codeWordsHTML is a code's words in its language's colors, plain for a
// language without them, for code that takes too long to color, and once the
// export's codes have taken all the time they may.
func (renderer *workspaceExportRenderer) codeWordsHTML(code, language string) string {
	drawing := renderer.document.drawn()
	if drawing.coloring < workspaceExportCodeColorsTime {
		began := time.Now()
		colored, ok := coloredCodeHTML(code, language, began.Add(workspaceExportCodeColorTime))
		drawing.coloring += time.Since(began)
		if ok {
			return colored
		}
	}
	return workspaceExportEscape(code)
}

// workspaceExportCodeColorsHead is what a file whose body holds colored code
// adds to its head: the rules that color it, with the license of the library
// they come from. Its words can't pass for colored code: a quotation mark in
// them is written escaped.
func workspaceExportCodeColorsHead(body string) string {
	if !strings.Contains(body, codeColorPieceOpen) {
		return ""
	}
	colors := readCodeColors()
	return "<style>/*! Prism\n" + strings.ReplaceAll(colors.License, "*/", "* /") + "*/\n" + colors.CSS + "</style>"
}
