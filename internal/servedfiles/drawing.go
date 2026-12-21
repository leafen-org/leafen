package servedfiles

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// An SVG drawing goes out of Leafen with what could run or reach out taken
// from it: every SVG Leafen draws from its own origin is this cleaned drawing,
// and the documents keep one they bring from elsewhere cleaned already. What
// is kept is the drawing — shapes, text, gradients, styles and pictures held
// in the file — without scripts, event handlers, embedded documents or links
// and references to anything outside the file. It is served under a sandbox,
// and a page draws it as an image, which never runs a script.

// MaxDrawing bounds an SVG read whole to be cleaned, and the drawing it is
// written again as; a larger one is a plain file, served only to save.
// Cleaning takes time and memory in proportion to the file.
const MaxDrawing = 16 << 20

// ErrNotDrawing is a file CleanDrawing has no drawing of.
var ErrNotDrawing = errors.New("the file is not an SVG drawing that can be cleaned")

// drawingLeftOut are the elements taken out whole, with all
// they hold: what runs, embeds another document, or changes a link as it
// plays.
var drawingLeftOut = map[string]bool{
	"script": true, "foreignobject": true, "iframe": true, "object": true, "embed": true,
	"handler": true, "listener": true, "audio": true, "video": true, "set": true,
}

// CleanDrawing writes the drawing of an SVG again without what could run or
// reach out. It refuses a file that isn't an SVG drawing, or is larger than
// MaxDrawing, or whose drawing written again would be: its text's quotes and
// ampersands go out as entities, several bytes each.
func CleanDrawing(data []byte) ([]byte, error) {
	if len(data) > MaxDrawing {
		return nil, ErrNotDrawing
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	decoder.Entity = xml.HTMLEntity
	var out drawingWriter
	out.Grow(len(data))
	skipping, depth, styling, root := 0, 0, 0, false
	for !out.over {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch current := token.(type) {
		case xml.StartElement:
			depth++
			local := strings.ToLower(current.Name.Local)
			if !root {
				if local != "svg" {
					return nil, ErrNotDrawing
				}
				root = true
			}
			if skipping > 0 || drawingLeftOut[local] || strings.HasPrefix(local, "animate") && animatesLink(current) {
				skipping++
				continue
			}
			if local == "style" {
				styling++
			}
			out.raw("<" + drawingName(current.Name))
			for _, attribute := range current.Attr {
				if value, keep := drawingAttribute(attribute); keep {
					out.raw(" " + drawingName(attribute.Name) + `="`)
					out.escaped(value)
					out.raw(`"`)
				}
			}
			out.raw(">")
		case xml.EndElement:
			depth--
			if skipping > 0 {
				skipping--
				continue
			}
			if styling > 0 && strings.EqualFold(current.Name.Local, "style") {
				styling--
			}
			out.raw("</" + drawingName(current.Name) + ">")
		case xml.CharData:
			// A style sheet is the text CSS reads; the rest is the drawing's words.
			if text := string(current); skipping == 0 && depth > 0 && styling > 0 {
				out.escaped(drawingStyle(text))
			} else if skipping == 0 && depth > 0 {
				out.escaped(text)
			}
		}
		// Comments, processing instructions and declarations (a DOCTYPE's
		// entities among them) are left out.
	}
	if out.over || !root || depth != 0 {
		return nil, ErrNotDrawing
	}
	return out.Bytes(), nil
}

// drawingWriter is a cleaned drawing as it is written, over once it would
// pass MaxDrawing.
type drawingWriter struct {
	bytes.Buffer
	over bool
}

func (out *drawingWriter) raw(text string) {
	if out.over || out.Len()+len(text) > MaxDrawing {
		out.over = true
		return
	}
	out.WriteString(text)
}

// escaped writes text as html.EscapeString does, its length counted before
// any of it is written, and without a copy of it made whole first.
func (out *drawingWriter) escaped(text string) {
	grown := len(text)
	for at := 0; at < len(text); at++ {
		if entity := drawingEntityOf(text[at]); entity != "" {
			grown += len(entity) - 1
		}
	}
	if out.over || out.Len()+grown > MaxDrawing {
		out.over = true
		return
	}
	from := 0
	for at := 0; at < len(text); at++ {
		if entity := drawingEntityOf(text[at]); entity != "" {
			out.WriteString(text[from:at])
			out.WriteString(entity)
			from = at + 1
		}
	}
	out.WriteString(text[from:])
}

// drawingEntityOf is how a byte of text is written out, "" where it is
// written as it is: the five html.EscapeString writes as entities.
func drawingEntityOf(c byte) string {
	switch c {
	case '&':
		return "&amp;"
	case '\'':
		return "&#39;"
	case '<':
		return "&lt;"
	case '>':
		return "&gt;"
	case '"':
		return "&#34;"
	}
	return ""
}

func drawingName(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

// drawingAttribute keeps an attribute unless it handles an event, is
// a link or reference out of the file, or names a script.
func drawingAttribute(attribute xml.Attr) (string, bool) {
	local := strings.ToLower(attribute.Name.Local)
	value := attribute.Value
	squeezed := strings.ToLower(strings.Join(strings.Fields(value), ""))
	switch {
	case strings.HasPrefix(local, "on"):
		return "", false
	case strings.Contains(squeezed, "javascript:") || strings.Contains(squeezed, "vbscript:"):
		return "", false
	case local == "href" || local == "src" || local == "base" && attribute.Name.Space == "xml":
		// A reference within the file, or a picture held in it.
		return value, strings.HasPrefix(strings.TrimSpace(value), "#") || heldPicture(squeezed)
	}
	// A style, or a value read as one (fill="url(…)", and its name written
	// with escapes as well).
	return drawingStyle(value), true
}

// heldPicture is a raster picture written into the file.
func heldPicture(value string) bool {
	for _, kind := range []string{"png", "jpeg", "jpg", "gif", "webp"} {
		if strings.HasPrefix(value, "data:image/"+kind+";") || strings.HasPrefix(value, "data:image/"+kind+",") {
			return true
		}
	}
	return false
}

// animatesLink is an animation that changes a link as it plays.
func animatesLink(element xml.StartElement) bool {
	for _, attribute := range element.Attr {
		if strings.EqualFold(attribute.Name.Local, "attributeName") && strings.Contains(strings.ToLower(attribute.Value), "href") {
			return true
		}
	}
	return false
}
