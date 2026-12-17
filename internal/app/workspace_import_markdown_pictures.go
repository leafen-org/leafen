package app

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	extensionast "github.com/yuin/goldmark/extension/ast"
)

// A picture is a block of its own, wherever an image stands in a block's
// words (in emphasis, a strikethrough or a link too), as Notion's Markdown
// import reads one (seen 2026-12-13, two imports):
//
//   - an image right in a paragraph parts it: the words before and after
//     it are paragraphs of their own ("앞 ![](a) 뒤" is "앞", the picture
//     and "뒤"); one in emphasis, a strikethrough or a link stands after the
//     paragraph it is in, the words keeping their spaces ("**굵 ![](a)
//     굵**" is "굵  굵" and the picture);
//   - one in a heading stands after the heading ("### 제목 ![](a) 끝" is
//     "제목  끝" and the picture);
//   - one in a list item's first paragraph stands first inside the item
//     (workspace_import_markdown_item_pictures.go), and a later paragraph
//     of the item holding one right in it gives its words to the item's,
//     nothing put between, its pictures standing where it stood
//     (itemLaterParts), as a math block does;
//   - one in a quote's first words — a paragraph, a heading or its list —
//     stands first inside the quote, the words keeping their spaces
//     (quotePictures). Notion's quote drops such a picture when no words
//     come before it, and the words after it when some do; Leafen keeps
//     both, as it keeps a quote's words after a math block.
//
// A picture in a table's cell is a file of its row
// (workspace_import_markdown_picture_tables.go), and one in an aside, whose
// blocks are one paragraph's lines, stands after that paragraph.
//
// An image that makes no picture — no address an image can have, or a
// text color mark — stays its words.

// paragraphPart is a part of a paragraph pictures part: its words, then
// the pictures that stand after them.
type paragraphPart struct {
	words    ast.Node
	pictures []workspaceImportPicture
}

// pictureParagraph reads a paragraph holding a picture as its parts. It
// says whether the paragraph held one, and whether its parts fit.
func (reader *workspaceImportMarkdownReader) pictureParagraph(paragraph ast.Node, indent int) (bool, bool) {
	if !reader.holdsPicture(paragraph) {
		return false, true
	}
	parts := []paragraphPart{}
	words := ast.Node(ast.NewParagraph())
	var next ast.Node
	for child := paragraph.FirstChild(); child != nil; child = next {
		next = child.NextSibling()
		if image, ok := child.(*ast.Image); ok {
			if picture, mark, made := reader.imagePicture(image); made {
				if mark != nil {
					next = mark.NextSibling()
				}
				parts = append(parts, paragraphPart{words: words}, paragraphPart{pictures: []workspaceImportPicture{picture}})
				words = ast.NewParagraph()
				continue
			}
		}
		words.AppendChild(words, child)
	}
	parts = append(parts, paragraphPart{words: words})
	for _, part := range parts {
		if part.words != nil {
			part.pictures = reader.innerPictures(part.words)
			if !reader.block(part.words, indent) {
				return true, false
			}
		}
		if !reader.addPictures(part.pictures, indent) {
			return true, false
		}
	}
	return true, true
}

// holdsPicture says whether a block's words hold an image that makes a
// picture, right in them or in emphasis, a strikethrough or a link.
func (reader *workspaceImportMarkdownReader) holdsPicture(parent ast.Node) bool {
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		switch child := child.(type) {
		case *ast.Image:
			if _, _, made := reader.imagePicture(child); made {
				return true
			}
		case *ast.Emphasis, *extensionast.Strikethrough, *ast.Link:
			if reader.holdsPicture(child) {
				return true
			}
		}
	}
	return false
}

// innerPictures takes the pictures out of the emphasis, strikethroughs and
// links in a block's words, and gives them.
func (reader *workspaceImportMarkdownReader) innerPictures(parent ast.Node) []workspaceImportPicture {
	pictures := []workspaceImportPicture{}
	var next ast.Node
	for child := parent.FirstChild(); child != nil; child = next {
		next = child.NextSibling()
		switch inner := child.(type) {
		case *ast.Emphasis, *extensionast.Strikethrough, *ast.Link:
			pictures = append(pictures, reader.allPictures(inner)...)
		}
	}
	return pictures
}

// allPictures takes every picture out of a block's words, right in them or
// in emphasis, a strikethrough or a link, and gives them.
func (reader *workspaceImportMarkdownReader) allPictures(parent ast.Node) []workspaceImportPicture {
	pictures := []workspaceImportPicture{}
	var next ast.Node
	for child := parent.FirstChild(); child != nil; child = next {
		next = child.NextSibling()
		switch inner := child.(type) {
		case *ast.Image:
			if picture, mark, made := reader.imagePicture(inner); made {
				if mark != nil {
					next = mark.NextSibling()
					parent.RemoveChild(parent, mark)
				}
				parent.RemoveChild(parent, inner)
				pictures = append(pictures, picture)
			}
		case *ast.Emphasis, *extensionast.Strikethrough, *ast.Link:
			pictures = append(pictures, reader.allPictures(inner)...)
		}
	}
	return pictures
}

// imagePicture reads an image into its picture, drawn at the width a mark
// right after it names, and gives that mark; false for an image that makes
// none.
func (reader *workspaceImportMarkdownReader) imagePicture(image *ast.Image) (workspaceImportPicture, ast.Node, bool) {
	if strings.HasPrefix(string(image.Destination), workspaceImportTextColorMark) {
		return workspaceImportPicture{}, nil, false
	}
	width := ""
	var mark ast.Node
	if link, linked := image.NextSibling().(*ast.Link); linked && !link.HasChildren() {
		if named, found := strings.CutPrefix(string(link.Destination), workspaceImportWidthMark); found {
			width, mark = named, link
		}
	}
	kind, content, ok := reader.picture(image, width)
	if !ok {
		return workspaceImportPicture{}, nil, false
	}
	return workspaceImportPicture{kind: kind, content: content}, mark, true
}

// quotePictures reads a quote's first words with read, taking out the
// pictures in them, which stand first inside the quote.
func (reader *workspaceImportMarkdownReader) quotePictures(read func()) []workspaceImportPicture {
	pictures := []workspaceImportPicture{}
	reader.pictureQuote, reader.pictures = true, &pictures
	read()
	reader.pictureQuote, reader.pictures = false, nil
	return pictures
}

// workspaceImportPlainSpans is words as spans, plain words a span of their own.
func workspaceImportPlainSpans(plain string, spans []graphTextSpan) []graphTextSpan {
	if spans == nil && plain != "" {
		return []graphTextSpan{{Text: plain}}
	}
	return spans
}
