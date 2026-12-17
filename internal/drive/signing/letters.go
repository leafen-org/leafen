package signing

import (
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"leafen.org/leafen/internal/hangulfont"
)

// Words are drawn as shapes: each letter's outline, filled, so the PDF needs
// no font of its own and reads the same wherever it is opened. The face is
// Noto Sans KR, which has Korean, Latin with its accents, kana and the
// commoner Chinese characters; a text with a letter it lacks — a rarer
// character, an emoji — is drawn as the picture its writer's browser made
// of it (Mark.Picture).

// em is the units a letter's outline is read in.
const em = 1000

// face is the parsed font, read once.
var face = sync.OnceValues(func() (*sfnt.Font, error) {
	data, err := hangulfont.Regular()
	if err != nil {
		return nil, err
	}
	return sfnt.Parse(data)
})

// HasLetters says whether every letter of a text can be drawn as shapes.
func HasLetters(text string) bool {
	parsed, err := face()
	if err != nil {
		return false
	}
	var buffer sfnt.Buffer
	for _, letter := range text {
		if index, err := parsed.GlyphIndex(&buffer, letter); err != nil || index == 0 {
			return false
		}
	}
	return true
}

// line is a text as its letters' shapes at one unit to the em, from its
// baseline's start, y down, and how wide it is.
type line struct {
	steps []Step
	width float64
}

// shaped draws a text's letters one after another. A letter the face lacks
// stands as its empty box, never as nothing.
func shaped(text string) (line, error) {
	parsed, err := face()
	if err != nil {
		return line{}, err
	}
	var buffer sfnt.Buffer
	var drawn line
	at := 0.0
	size := fixed.I(em)
	for _, letter := range text {
		index, err := parsed.GlyphIndex(&buffer, letter)
		if err != nil {
			return line{}, err
		}
		outline, err := parsed.LoadGlyph(&buffer, index, size, nil)
		if err != nil {
			return line{}, err
		}
		drawn.trace(outline, at)
		advance, err := parsed.GlyphAdvance(&buffer, index, size, font.HintingNone)
		if err != nil {
			return line{}, err
		}
		at += units(advance)
	}
	drawn.width = at / em
	return drawn, nil
}

func units(value fixed.Int26_6) float64 { return float64(value) / 64 }

// trace adds a letter's outline, moved right by at.
func (drawn *line) trace(outline sfnt.Segments, at float64) {
	spot := func(p fixed.Point26_6) Spot { return Spot{(units(p.X) + at) / em, units(p.Y) / em} }
	var from Spot
	for _, segment := range outline {
		switch segment.Op {
		case sfnt.SegmentOpMoveTo:
			from = spot(segment.Args[0])
			drawn.steps = append(drawn.steps, Step{Move: true, Spots: []Spot{from}})
		case sfnt.SegmentOpLineTo:
			from = spot(segment.Args[0])
			drawn.steps = append(drawn.steps, Step{Spots: []Spot{from}})
		case sfnt.SegmentOpQuadTo:
			to := spot(segment.Args[1])
			drawn.steps = append(drawn.steps, bend(from, spot(segment.Args[0]), to))
			from = to
		case sfnt.SegmentOpCubeTo:
			from = spot(segment.Args[2])
			drawn.steps = append(drawn.steps, Step{Spots: []Spot{spot(segment.Args[0]), spot(segment.Args[1]), from}})
		}
	}
}

// bend is a curve with one pull as the curve with two a PDF has.
func bend(from, pull, to Spot) Step {
	return Step{Spots: []Spot{
		{from.X + 2*(pull.X-from.X)/3, from.Y + 2*(pull.Y-from.Y)/3},
		{to.X + 2*(pull.X-to.X)/3, to.Y + 2*(pull.Y-to.Y)/3}, to}}
}

// placed is the line's shape from a spot on its baseline, at a size.
func (drawn line) placed(at Spot, size float64) []Step {
	steps := make([]Step, len(drawn.steps))
	for index, step := range drawn.steps {
		spots := make([]Spot, len(step.Spots))
		for each, spot := range step.Spots {
			spots[each] = Spot{at.X + size*spot.X, at.Y + size*spot.Y}
		}
		steps[index] = Step{Move: step.Move, Spots: spots}
	}
	return steps
}
