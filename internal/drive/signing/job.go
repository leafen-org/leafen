// Package signing lays out what people signed: their signatures, names, dates
// and words in their places over a PDF's pages, and the page the signed file
// ends with, which tells who signed it and when. It draws with lines and
// pictures alone, each letter as its own shape, so the PDF needs no font; a
// Paper writes them in the PDF.
package signing

import (
	"context"
	"errors"
)

// Paper reads a PDF's pages and writes over them, apart from the server: a
// PDF is made by whoever uploaded it.
type Paper interface {
	// Pages are the sizes of a PDF's pages as they are shown: turned as each
	// says, within its visible box.
	Pages(ctx context.Context, pdf []byte) ([]Size, error)
	// Write draws over a PDF's pages and adds pages after its last. One with
	// nothing to draw is read and written all the same, which says whether
	// the PDF can be signed at all.
	Write(ctx context.Context, pdf []byte, drawings []Drawing, added []Page) ([]byte, error)
}

var (
	// ErrUnreadable is a PDF that can't be read or written again.
	ErrUnreadable = errors.New("signing: the PDF can't be read")
	// ErrProtected is one kept under a password or a permission of its maker's.
	ErrProtected = errors.New("signing: the PDF is protected")
	// ErrUnavailable says no signed file can be made now: it ran past its time
	// or its memory, or this server has nothing to write one with.
	ErrUnavailable = errors.New("signing: the PDF couldn't be worked on")
)

// All places are in points from the top left of a page as it is shown, y down.
type (
	// Size is a page's width and height.
	Size struct{ Width, Height float64 }
	// Spot is a place on a page.
	Spot struct{ X, Y float64 }
	// Colour is red, green and blue, 0 to 1.
	Colour [3]float64
	// Step is one step of a path: to a spot (one), along a line to one, or a
	// curve by two to a third; a step with no spot closes what it began.
	Step struct {
		Move  bool
		Spots []Spot
	}
	// Path is a shape, filled where Fill says (what its lines wind round), and
	// drawn along, Width wide and round at its ends, where Line says.
	Path struct {
		Steps      []Step
		Fill, Line *Colour
		Width      float64
	}
	// Picture is a PNG in a place, see-through where it is.
	Picture struct {
		PNG        []byte
		X, Y, W, H float64
	}
	// Drawing is what goes over a page, counted from 0.
	Drawing struct {
		Page     int
		Paths    []Path
		Pictures []Picture
	}
	// Page is a page to add.
	Page struct {
		Size
		Paths    []Path
		Pictures []Picture
	}
)

// Rect is a place on a page in parts of its width and height, from its top left.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Point is a spot on a drawn signature, in parts of its width and height.
type Point [2]float64

// Mark is one thing to draw in a place on a page: a text, or a drawing's
// strokes.
type Mark struct {
	// Page counts from 0.
	Page int
	At   Rect
	Text string
	// Size is the text's in points; 0 is as large as the place takes it.
	Size float64
	// Picture is the text as a PNG, drawn where the face lacks a letter of it.
	Picture []byte
	// Strokes are a drawing's lines, Aspect its width over its height.
	Strokes [][]Point
	Aspect  float64
}

// Trail is the page the signed file ends with, in the words it is to say.
type Trail struct {
	Title string
	// Facts stand under the title, each a name and what it is.
	Facts []Fact
	// Steps are what happened, oldest first.
	Steps []Event
	// Foot stands at the foot of each of its pages.
	Foot string
}

// Fact is a line of a trail's facts.
type Fact struct {
	Name, Text string
	Picture    []byte
}

// Event is one thing that happened: what, by whom, and when.
type Event struct {
	What, Who string
	Picture   []byte
	// More are lines under who: their address, the name they signed with.
	More []string
	When string
}
