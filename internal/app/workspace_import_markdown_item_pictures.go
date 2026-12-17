package app

import (
	"encoding/json"

	"github.com/yuin/goldmark/ast"
	extensionast "github.com/yuin/goldmark/extension/ast"
)

// A list item's words hold no pictures: a picture is a block of its own, so
// an image in the paragraph a list item opens with — right in it or in its
// emphasis, strikethroughs and links — drawn at the width a mark right
// after it names, is taken out of the item's words and stands first among
// the blocks inside the item ("- ![](a)", "- 앞 ![](a) 뒤", "1. [x] ![](a)"
// and "- **굵 ![](a)** 뒤" are items of the words "", "앞  뒤", "" and "굵
// 뒤" holding the image). The words left keep their own spaces, their ends'
// trimmed as any block's. A quote's first words are read so too
// (workspace_import_markdown_pictures.go).

// workspaceImportPicture is a picture taken out of a list item's words.
type workspaceImportPicture struct {
	kind    string
	content json.RawMessage
}

// itemPictures reads a list item's opening paragraph with read, taking out
// the pictures right in it.
func (reader *workspaceImportMarkdownReader) itemPictures(opening ast.Node, read func()) []workspaceImportPicture {
	pictures := []workspaceImportPicture{}
	reader.pictureFrom, reader.pictures = opening, &pictures
	read()
	reader.pictureFrom, reader.pictures = nil, nil
	return pictures
}

// takePicture takes an image whose pictures are being taken out, and says
// whether it did; an image that makes no picture stays words.
func (reader *workspaceImportMarkdownReader) takePicture(parent ast.Node, image *ast.Image) bool {
	if reader.pictures == nil || !reader.picturesFrom(parent) {
		return false
	}
	picture, mark, made := reader.imagePicture(image)
	if !made {
		return false
	}
	if mark != nil {
		image.Parent().RemoveChild(image.Parent(), mark)
	}
	*reader.pictures = append(*reader.pictures, picture)
	return true
}

// picturesFrom says whether an image in parent is taken out: one in the
// paragraph whose pictures are being taken out, or in a quote's first words
// one in any paragraph or heading of them, right in it or in its emphasis,
// strikethroughs and links.
func (reader *workspaceImportMarkdownReader) picturesFrom(parent ast.Node) bool {
	for parent != nil {
		switch parent.(type) {
		case *ast.Emphasis, *extensionast.Strikethrough, *ast.Link:
			parent = parent.Parent()
			continue
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading:
			return parent == reader.pictureFrom || reader.pictureQuote
		}
		return parent == reader.pictureFrom
	}
	return false
}

// addPictures adds the pictures taken out of a list item's words inside it.
func (reader *workspaceImportMarkdownReader) addPictures(pictures []workspaceImportPicture, indent int) bool {
	for _, picture := range pictures {
		if !reader.list.add(picture.kind, "", nil, picture.content, indent) {
			return false
		}
	}
	return true
}
