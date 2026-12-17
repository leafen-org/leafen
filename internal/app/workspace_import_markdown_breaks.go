package app

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// A <br> in imported Markdown's words is a line break, in any of them — a
// table's cell, whose breaks have no other spelling and which Leafen's own
// export writes so (workspace_export_markdown_breaks.go), a heading, a list
// item, emphasis or a link's words. Code holds it as its letters, and so
// does an escaped one (\<br>). A line end written right after one is the
// same break.
//
// One right in a paragraph's or a quote's words ends the paragraph, as it
// does in an imported HTML document's <p>: what follows is the next
// paragraph, inside the quote for a quote's, several in a row ending it
// once. A line of them alone above words is no HTML block holding those
// words as its letters but the words' own first line, so it leaves nothing.

// lineBreak is whether inline HTML is a <br> alone.
func (reader *workspaceImportMarkdownReader) lineBreak(node *ast.RawHTML) bool {
	raw := strings.Builder{}
	for index := range node.Segments.Len() {
		segment := node.Segments.At(index)
		raw.Write(segment.Value(reader.source))
	}
	return workspaceImportBreaksAlone(raw.String())
}

// workspaceImportBreaksAlone is whether HTML is a <br>, or several, and
// nothing else.
func workspaceImportBreaksAlone(written string) bool {
	return markdownLineBreakPattern.MatchString(written) && strings.TrimSpace(markdownLineBreakPattern.ReplaceAllString(written, "")) == ""
}

// lineBreakEnd is a line break's last node: the line end written right after
// it, else the break itself.
func lineBreakEnd(node ast.Node) ast.Node {
	if end, ok := node.NextSibling().(*ast.Text); ok && end.Segment.IsEmpty() && end.SoftLineBreak() {
		return end
	}
	return node
}

// endParagraphAtBreak ends a paragraph at the first <br> right in its words,
// with words before it, and puts the rest in a paragraph of its own after
// it, which is read as any next block.
func (reader *workspaceImportMarkdownReader) endParagraphAtBreak(paragraph ast.Node) {
	if paragraph.Parent() == nil {
		return
	}
	worded := false
	for node := paragraph.FirstChild(); node != nil; {
		raw, ok := node.(*ast.RawHTML)
		if !ok || !reader.lineBreak(raw) {
			words, plain := node.(*ast.Text)
			worded = worded || !plain || len(bytes.TrimSpace(words.Segment.Value(reader.source))) > 0
			node = node.NextSibling()
			continue
		}
		next := lineBreakEnd(node).NextSibling()
		for node != next {
			after := node.NextSibling()
			paragraph.RemoveChild(paragraph, node)
			node = after
		}
		if !worded || next == nil {
			continue
		}
		rest := ast.NewParagraph()
		for node != nil {
			after := node.NextSibling()
			rest.AppendChild(rest, node)
			node = after
		}
		paragraph.Parent().InsertAfter(paragraph.Parent(), paragraph, rest)
	}
}

// workspaceImportBreakLines reads a line of <br> alone as a paragraph's
// first line, where CommonMark reads it and the lines under it, up to a
// blank one, as one HTML block.
type workspaceImportBreakLines struct{}

func (workspaceImportBreakLines) Extend(markdown goldmark.Markdown) {
	markdown.Parser().AddOptions(parser.WithBlockParsers(util.Prioritized(workspaceImportBreakLineParser{parser.NewParagraphParser()}, 890)))
}

type workspaceImportBreakLineParser struct{ parser.BlockParser }

func (workspaceImportBreakLineParser) Trigger() []byte { return []byte{'<'} }

func (paragraph workspaceImportBreakLineParser) Open(parent ast.Node, reader text.Reader, context parser.Context) (ast.Node, parser.State) {
	if line, _ := reader.PeekLine(); !workspaceImportBreaksAlone(string(line)) {
		return nil, parser.NoChildren
	}
	return paragraph.BlockParser.Open(parent, reader, context)
}
