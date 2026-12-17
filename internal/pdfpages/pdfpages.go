// Package pdfpages reads and draws PDF files in the server: how large a
// file's pages are, a page as a picture — for someone who may see a file but
// not take it —, and shapes and pictures put on pages, with pages added, as
// a signed document needs. It is the one place a PDF is drawn or written in
// Go, for every service.
//
// PDFium does the work, the PDF engine of Chrome, built to WebAssembly
// (github.com/klippa-app/go-pdfium) and run by wazero, which the app
// platform's workers run in too: no C in the program, and a file made to
// break the engine breaks only its sandbox, which has no files, no network
// and a bound on its memory. The engine runs in a process of its own besides
// (worker.go), as a file's words are read in one (internal/filetext), so
// that what a file costs in time or memory ends with that process: the file
// is answered as ErrUnavailable, and the server goes on.
//
// Places on a page are in points (72 to the inch) from the top left corner
// of the page as it is seen — turned and cropped as the file says —, y
// growing downwards.
package pdfpages

import (
	"context"
	"errors"
	"fmt"
	"math"
)

// What a PDF may be refused for. Callers say each in their own words.
var (
	// ErrProtected is a file that needs a password, or, to be written, one
	// with any protection.
	ErrProtected = errors.New("pdfpages: the PDF is protected")
	// ErrUnreadable is a file that isn't a PDF, or too broken to open, or
	// past the limits below.
	ErrUnreadable = errors.New("pdfpages: the PDF can't be read")
	// ErrUnavailable is a file that ran past the time or memory it may take,
	// or the engine not running now: asked again later, it may do.
	ErrUnavailable = errors.New("pdfpages: the PDF engine is unavailable")
)

const (
	// BytesMost is the largest file opened.
	BytesMost = 64 << 20
	// PagesMost is the most pages a file may have.
	PagesMost = 5_000
	// WidthMost and pixelsMost bound a page's picture: one asked larger is
	// drawn smaller, keeping its shape.
	WidthMost  = 2_400
	pixelsMost = 12_000_000
	// sideMost is the longest side of a page, in points, as Acrobat's
	// (200 inches); a page that says more is taken as that long.
	sideMost = 14_400
	// marksMost and stepsMost bound what is put on one file.
	marksMost = 5_000
	stepsMost = 2_000_000
	// pictureMost is the largest side, in pixels, of a picture put on a page.
	pictureMost = 4_096
)

// Size is a page's width and height as it is seen, in points.
type Size struct{ Width, Height float64 }

// Source is a PDF to draw pages of: what names its content — the same name,
// the same bytes —, and how to read it, asked only where the engine doesn't
// hold it already, so that going through a file's pages reads it once.
type Source struct {
	Key  string
	Read func(context.Context) ([]byte, error)
}

// Color is a color with how much it covers, 255 all of it.
type Color struct{ R, G, B, A uint8 }

// What a Step does: go to a point, draw a line or a curve to one, or close
// the shape back to where it began.
const (
	MoveTo  = iota // 1 point
	LineTo         // 1 point
	CurveTo        // 3 points, the two controls and the end
	Close          // none
)

// Step is one step of a path.
type Step struct {
	Kind   int
	Points [3]Point
}

// Point is a place on a page.
type Point struct{ X, Y float64 }

// Path is a shape: filled (the nonzero rule), its outline drawn Width wide
// with round ends and corners, or both.
type Path struct {
	Steps        []Step
	Fill, Stroke *Color
	Width        float64
}

// Picture is a PNG file in a box on a page, its transparency kept.
type Picture struct {
	PNG        []byte
	X, Y, W, H float64
}

// Drawing is what is put over one of the file's pages, counted from 0:
// paths first, in their order, then pictures.
type Drawing struct {
	Page     int
	Paths    []Path
	Pictures []Picture
}

// Page is a page added at the file's end, with what is on it.
type Page struct {
	Width, Height float64
	Paths         []Path
	Pictures      []Picture
}

// Pages are the sizes of a PDF's pages.
func Pages(ctx context.Context, source Source) ([]Size, error) {
	answer, err := ask(ctx, request{Op: opPages, Key: source.Key}, source.Read)
	return answer.Sizes, err
}

// Draw is a page of a PDF, counted from 0, as a JPEG file width pixels wide,
// or smaller where that would be past WidthMost or too many pixels.
func Draw(ctx context.Context, source Source, page, width int) ([]byte, error) {
	if page < 0 || page >= PagesMost || width < 1 {
		return nil, fmt.Errorf("%w: no such page", ErrUnreadable)
	}
	answer, err := ask(ctx, request{Op: opDraw, Key: source.Key, Page: page, Width: min(width, WidthMost)}, source.Read)
	return answer.Bytes, err
}

// Write puts the drawings over a PDF's pages and the pages added at its end,
// and answers the file written anew. What was on the pages stays as it was,
// and so do their notes, links and forms. With nothing to put it answers the
// file as it would be written, which says whether it can be.
func Write(ctx context.Context, pdf []byte, drawings []Drawing, added []Page) ([]byte, error) {
	if err := sound(drawings, added); err != nil {
		return nil, err
	}
	read := func(context.Context) ([]byte, error) { return pdf, nil }
	answer, err := ask(ctx, request{Op: opWrite, Drawings: drawings, Added: added}, read)
	return answer.Bytes, err
}

// sound refuses what no page can hold before the engine is asked.
func sound(drawings []Drawing, added []Page) error {
	marks, steps := 0, 0
	bad := func(numbers ...float64) bool {
		for _, number := range numbers {
			if math.IsNaN(number) || math.Abs(number) > 4*sideMost {
				return true
			}
		}
		return false
	}
	check := func(paths []Path, pictures []Picture) error {
		marks += len(paths) + len(pictures)
		for _, path := range paths {
			steps += len(path.Steps)
			if bad(path.Width) {
				return errors.New("pdfpages: a line's width isn't a number a page can hold")
			}
			for _, step := range path.Steps {
				for _, point := range step.Points {
					if bad(point.X, point.Y) {
						return errors.New("pdfpages: a point isn't on any page")
					}
				}
			}
		}
		for _, picture := range pictures {
			if bad(picture.X, picture.Y, picture.W, picture.H) || picture.W <= 0 || picture.H <= 0 {
				return errors.New("pdfpages: a picture's box isn't on any page")
			}
		}
		return nil
	}
	for _, drawing := range drawings {
		if err := check(drawing.Paths, drawing.Pictures); err != nil {
			return err
		}
	}
	for _, page := range added {
		if bad(page.Width, page.Height) || page.Width < 1 || page.Height < 1 {
			return errors.New("pdfpages: an added page has no size")
		}
		if err := check(page.Paths, page.Pictures); err != nil {
			return err
		}
	}
	if marks > marksMost || steps > stepsMost {
		return errors.New("pdfpages: too much to draw on one file")
	}
	return nil
}
