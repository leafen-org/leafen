package signing

import (
	"bytes"
	"errors"
	"image/png"
	"math"
)

// ink is the colour signatures, names and words are written in, and quiet
// that of what stands beside them on the trail.
var (
	ink   = Colour{0.09, 0.11, 0.18}
	quiet = Colour{0.4, 0.4, 0.43}
)

// sheet is what is drawn on one page.
type sheet struct {
	paths    []Path
	pictures []Picture
}

// Marks are the drawings that put marks in their places on pages of these
// sizes.
func Marks(sizes []Size, marks []Mark) ([]Drawing, error) {
	byPage := map[int]*sheet{}
	var order []int
	for _, mark := range marks {
		if mark.Page < 0 || mark.Page >= len(sizes) {
			return nil, errors.New("signing: a mark is on a page the PDF hasn't")
		}
		over := byPage[mark.Page]
		if over == nil {
			over = &sheet{}
			byPage[mark.Page], order = over, append(order, mark.Page)
		}
		page := sizes[mark.Page]
		over.mark(mark, mark.At.X*page.Width, mark.At.Y*page.Height, mark.At.W*page.Width, mark.At.H*page.Height)
	}
	drawings := make([]Drawing, 0, len(order))
	for _, page := range order {
		drawings = append(drawings, Drawing{Page: page, Paths: byPage[page].paths, Pictures: byPage[page].pictures})
	}
	return drawings, nil
}

func (over *sheet) mark(mark Mark, x, y, width, height float64) {
	switch {
	case width <= 0 || height <= 0:
	case len(mark.Strokes) > 0:
		over.strokes(mark, x, y, width, height)
	case mark.Text != "":
		over.fitted(mark.Text, mark.Picture, mark.Size, x, y, width, height)
	}
}

// fitted writes a text in a place: at its size, or as large as the place
// takes it, smaller where it would run past.
func (over *sheet) fitted(text string, picture []byte, size, x, y, width, height float64) {
	if size <= 0 {
		size = height * 0.62
	}
	side := width * 0.02
	if !HasLetters(text) && len(picture) > 0 {
		tall := math.Min(height, size*1.45)
		over.picture(picture, x+side, y+(height-tall)/2, width-2*side, tall)
		return
	}
	words, err := shaped(text)
	if err != nil || words.width == 0 {
		return
	}
	size = math.Min(size, (width-2*side)/words.width)
	// A line's letters stand between 0.88 over its baseline and 0.12 under it.
	over.paths = append(over.paths, Path{Steps: words.placed(Spot{x + side, y + (height+size)/2 - 0.12*size}, size), Fill: &ink})
}

// text writes a line at a size from a spot on its baseline, cut where it
// would run past most; a text the face lacks letters of is its picture.
func (over *sheet) text(text string, picture []byte, x, y, size, most float64, colour *Colour) {
	if text == "" {
		return
	}
	if !HasLetters(text) && len(picture) > 0 {
		over.picture(picture, x, y-1.12*size, most, size*1.45)
		return
	}
	words, err := shaped(text)
	for letters := []rune(text); err == nil && words.width*size > most && len(letters) > 1; {
		letters = letters[:len(letters)-1]
		words, err = shaped(string(letters) + "…")
	}
	if err == nil {
		over.paths = append(over.paths, Path{Steps: words.placed(Spot{x, y}, size), Fill: colour})
	}
}

// strokes draws a drawing as large as the place takes it, in its middle, its
// lines round as a pen's.
func (over *sheet) strokes(mark Mark, x, y, width, height float64) {
	aspect := mark.Aspect
	if aspect <= 0 {
		aspect = width / height
	}
	wide, tall := width, width/aspect
	if tall > height {
		wide, tall = height*aspect, height
	}
	x, y = x+(width-wide)/2, y+(height-tall)/2
	place := func(p Point) Spot { return Spot{x + p[0]*wide, y + p[1]*tall} }
	path := Path{Line: &ink, Width: math.Max(0.9, tall*0.035)}
	for _, stroke := range mark.Strokes {
		if len(stroke) == 0 {
			continue
		}
		from := place(stroke[0])
		path.Steps = append(path.Steps, Step{Move: true, Spots: []Spot{from}})
		if len(stroke) == 1 {
			path.Steps = append(path.Steps, Step{Spots: []Spot{{from.X + 0.01, from.Y}}})
		}
		// Through the middles between its points, each the curve's pull.
		for at := 1; at < len(stroke); at++ {
			pull, next := place(stroke[at-1]), place(stroke[at])
			to := Spot{(pull.X + next.X) / 2, (pull.Y + next.Y) / 2}
			if at == len(stroke)-1 {
				to = next
			}
			path.Steps = append(path.Steps, bend(from, pull, to))
			from = to
		}
	}
	over.paths = append(over.paths, path)
}

// The most a text's picture may measure: a line of it.
const (
	pictureWide = 4096
	pictureTall = 512
)

// PictureSize reads a text's picture's size, with an error for one that is no
// whole PNG or too large: one that couldn't be put on a page would keep the
// signed file from ever being written.
func PictureSize(data []byte) (width, height int, err error) {
	measured, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	if measured.Width < 1 || measured.Height < 1 || measured.Width > pictureWide || measured.Height > pictureTall {
		return 0, 0, errors.New("signing: a text's picture is too large")
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return 0, 0, err
	}
	return measured.Width, measured.Height, nil
}

// picture puts a PNG in a place, from its left, at its own proportions.
func (over *sheet) picture(data []byte, x, y, width, height float64) {
	wide, tall, err := PictureSize(data)
	if err != nil {
		return
	}
	scale := math.Min(width/float64(wide), height/float64(tall))
	w, h := float64(wide)*scale, float64(tall)*scale
	over.pictures = append(over.pictures, Picture{PNG: data, X: x, Y: y + (height-h)/2, W: w, H: h})
}
