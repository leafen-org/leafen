package v3

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/drive/signing"
	"leafen.org/leafen/internal/pdfpages"
)

// pdfPaper reads and writes the PDFs people sign with the server's PDF
// engine (internal/pdfpages).
type pdfPaper struct{}

func (pdfPaper) Pages(ctx context.Context, pdf []byte) ([]signing.Size, error) {
	found, err := pdfpages.Pages(ctx, pdfpages.Source{Read: func(context.Context) ([]byte, error) { return pdf, nil }})
	if err != nil {
		return nil, ofPaper(err)
	}
	sizes := make([]signing.Size, len(found))
	for at, size := range found {
		sizes[at] = signing.Size(size)
	}
	return sizes, nil
}

func (pdfPaper) Write(ctx context.Context, pdf []byte, drawings []signing.Drawing, added []signing.Page) ([]byte, error) {
	over := make([]pdfpages.Drawing, len(drawings))
	for at, drawing := range drawings {
		over[at] = pdfpages.Drawing{Page: drawing.Page, Paths: signedPaths(drawing.Paths), Pictures: signedPictures(drawing.Pictures)}
	}
	after := make([]pdfpages.Page, len(added))
	for at, page := range added {
		after[at] = pdfpages.Page{Width: page.Width, Height: page.Height, Paths: signedPaths(page.Paths), Pictures: signedPictures(page.Pictures)}
	}
	written, err := pdfpages.Write(ctx, pdf, over, after)
	return written, ofPaper(err)
}

// ofPaper is the engine's refusal in the words of signing.
func ofPaper(err error) error {
	switch {
	case errors.Is(err, pdfpages.ErrProtected):
		return errors.Join(signing.ErrProtected, err)
	case errors.Is(err, pdfpages.ErrUnreadable):
		return errors.Join(signing.ErrUnreadable, err)
	case errors.Is(err, pdfpages.ErrUnavailable):
		return errors.Join(signing.ErrUnavailable, err)
	}
	return err
}

func signedPaths(paths []signing.Path) []pdfpages.Path {
	made := make([]pdfpages.Path, len(paths))
	for at, path := range paths {
		steps := make([]pdfpages.Step, len(path.Steps))
		for index, step := range path.Steps {
			switch {
			case len(step.Spots) == 0:
				steps[index].Kind = pdfpages.Close
			case step.Move:
				steps[index].Kind = pdfpages.MoveTo
			case len(step.Spots) == 1:
				steps[index].Kind = pdfpages.LineTo
			default:
				steps[index].Kind = pdfpages.CurveTo
			}
			for each, spot := range step.Spots {
				steps[index].Points[each] = pdfpages.Point(spot)
			}
		}
		made[at] = pdfpages.Path{Steps: steps, Fill: signedColour(path.Fill), Stroke: signedColour(path.Line), Width: path.Width}
	}
	return made
}

func signedPictures(pictures []signing.Picture) []pdfpages.Picture {
	made := make([]pdfpages.Picture, len(pictures))
	for at, picture := range pictures {
		made[at] = pdfpages.Picture(picture)
	}
	return made
}

func signedColour(colour *signing.Colour) *pdfpages.Color {
	if colour == nil {
		return nil
	}
	part := func(value float64) uint8 { return uint8(value*255 + 0.5) }
	return &pdfpages.Color{R: part(colour[0]), G: part(colour[1]), B: part(colour[2]), A: 255}
}
