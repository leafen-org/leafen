package pdfpages

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
)

// write puts the drawings over the file's pages and the pages added at its
// end, and answers the file. One that someone signed already is written as
// an addition after its own bytes, which the signatures there are over;
// another is written whole.
func (made *engine) write(one *file, drawings []Drawing, added []Page) ([]byte, error) {
	protected, err := made.pdfium.FPDF_GetSecurityHandlerRevision(&requests.FPDF_GetSecurityHandlerRevision{Document: one.document})
	if err != nil {
		return nil, err
	}
	if protected.SecurityHandlerRevision != -1 {
		return nil, fmt.Errorf("%w: revision %d", ErrProtected, protected.SecurityHandlerRevision)
	}
	for _, drawing := range drawings {
		if drawing.Page < 0 || drawing.Page >= one.pages {
			return nil, fmt.Errorf("%w: it has %d pages", ErrUnreadable, one.pages)
		}
		loaded, err := made.pdfium.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: one.document, Index: drawing.Page})
		if err != nil {
			return nil, fmt.Errorf("%w: page %d: %v", ErrUnreadable, drawing.Page+1, err)
		}
		size, err := made.size(one, drawing.Page)
		if err == nil {
			err = made.put(one, loaded.Page, size, drawing.Paths, drawing.Pictures)
		}
		if err != nil {
			return nil, err
		}
	}
	for at, page := range added {
		loaded, err := made.pdfium.FPDFPage_New(&requests.FPDFPage_New{Document: one.document, PageIndex: one.pages + at, Width: page.Width, Height: page.Height})
		if err != nil {
			return nil, err
		}
		if err := made.put(one, loaded.Page, Size{page.Width, page.Height}, page.Paths, page.Pictures); err != nil {
			return nil, err
		}
	}
	flags := requests.SaveFlagNoIncremental
	if signed, err := made.pdfium.FPDF_GetSignatureCount(&requests.FPDF_GetSignatureCount{Document: one.document}); err == nil && signed.Count > 0 {
		flags = requests.SaveFlagIncremental
	}
	written := &bounded{most: writtenMost}
	if _, err := made.pdfium.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{Document: one.document, Flags: flags, FileWriter: written}); err != nil {
		return nil, err
	}
	if written.over {
		return nil, fmt.Errorf("%w: it would be too large written", ErrUnreadable)
	}
	if written.Len() == 0 {
		return nil, errors.New("nothing was written")
	}
	return written.Bytes(), nil
}

// bounded is a buffer that takes no more than most.
type bounded struct {
	bytes.Buffer
	most int
	over bool
}

func (buffer *bounded) Write(data []byte) (int, error) {
	if buffer.Len()+len(data) > buffer.most {
		buffer.over = true
		return 0, errors.New("too large")
	}
	return buffer.Buffer.Write(data)
}

// ground turns places on a page as it is seen into the file's own: where the
// page's top left corner is, and the way across and down it for one point.
type ground struct{ corner, across, down Point }

func (at ground) place(point Point) (float32, float32) {
	return float32(at.corner.X + point.X*at.across.X + point.Y*at.down.X), float32(at.corner.Y + point.X*at.across.Y + point.Y*at.down.Y)
}

func (made *engine) ground(page requests.Page, size Size) (ground, error) {
	const far = 100_000
	corners := [3]Point{}
	for at, device := range [3][2]int{{0, 0}, {far, 0}, {0, far}} {
		got, err := made.pdfium.FPDF_DeviceToPage(&requests.FPDF_DeviceToPage{Page: page, SizeX: far, SizeY: far, DeviceX: device[0], DeviceY: device[1]})
		if err != nil {
			return ground{}, err
		}
		corners[at] = Point{got.PageX, got.PageY}
	}
	from := func(end Point, length float64) Point {
		return Point{(end.X - corners[0].X) / length, (end.Y - corners[0].Y) / length}
	}
	return ground{corners[0], from(corners[1], size.Width), from(corners[2], size.Height)}, nil
}

// put draws paths and pictures over a page's content and closes the page.
func (made *engine) put(one *file, loaded references.FPDF_PAGE, size Size, paths []Path, pictures []Picture) error {
	page := requests.Page{ByReference: &loaded}
	at, err := made.ground(page, size)
	if err != nil {
		return err
	}
	for _, path := range paths {
		object, err := made.path(at, path)
		if err != nil {
			return err
		}
		if object == nil {
			continue
		}
		if _, err := made.pdfium.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: *object}); err != nil {
			return err
		}
	}
	for _, picture := range pictures {
		object, err := made.picture(one, at, picture)
		if err != nil {
			return err
		}
		if _, err := made.pdfium.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{Page: page, PageObject: object}); err != nil {
			return err
		}
	}
	if len(paths)+len(pictures) > 0 {
		if _, err := made.pdfium.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{Page: page}); err != nil {
			return err
		}
	}
	_, err = made.pdfium.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded})
	return err
}

// path is a shape as the engine has it, nil for one with nothing to see.
func (made *engine) path(at ground, path Path) (*references.FPDF_PAGEOBJECT, error) {
	if len(path.Steps) == 0 || (path.Fill == nil && path.Stroke == nil) {
		return nil, nil
	}
	if path.Steps[0].Kind != MoveTo {
		return nil, errors.New("a path begins by going to a point")
	}
	x, y := at.place(path.Steps[0].Points[0])
	begun, err := made.pdfium.FPDFPageObj_CreateNewPath(&requests.FPDFPageObj_CreateNewPath{X: x, Y: y})
	if err != nil {
		return nil, err
	}
	object := begun.PageObject
	for _, step := range path.Steps[1:] {
		x, y := at.place(step.Points[0])
		switch step.Kind {
		case MoveTo:
			_, err = made.pdfium.FPDFPath_MoveTo(&requests.FPDFPath_MoveTo{PageObject: object, X: x, Y: y})
		case LineTo:
			_, err = made.pdfium.FPDFPath_LineTo(&requests.FPDFPath_LineTo{PageObject: object, X: x, Y: y})
		case CurveTo:
			x2, y2 := at.place(step.Points[1])
			x3, y3 := at.place(step.Points[2])
			_, err = made.pdfium.FPDFPath_BezierTo(&requests.FPDFPath_BezierTo{PageObject: object, X1: x, Y1: y, X2: x2, Y2: y2, X3: x3, Y3: y3})
		case Close:
			_, err = made.pdfium.FPDFPath_Close(&requests.FPDFPath_Close{PageObject: object})
		default:
			err = fmt.Errorf("no such step: %d", step.Kind)
		}
		if err != nil {
			return nil, err
		}
	}
	color := func(one *Color) structs.FPDF_COLOR {
		return structs.FPDF_COLOR{R: uint(one.R), G: uint(one.G), B: uint(one.B), A: uint(one.A)}
	}
	fill := enums.FPDF_FILLMODE_NONE
	if path.Fill != nil {
		fill = enums.FPDF_FILLMODE_WINDING
		if _, err := made.pdfium.FPDFPageObj_SetFillColor(&requests.FPDFPageObj_SetFillColor{PageObject: object, FillColor: color(path.Fill)}); err != nil {
			return nil, err
		}
	}
	if path.Stroke != nil {
		for _, set := range []func() error{
			func() error {
				_, err := made.pdfium.FPDFPageObj_SetStrokeColor(&requests.FPDFPageObj_SetStrokeColor{PageObject: object, StrokeColor: color(path.Stroke)})
				return err
			},
			func() error {
				_, err := made.pdfium.FPDFPageObj_SetStrokeWidth(&requests.FPDFPageObj_SetStrokeWidth{PageObject: object, StrokeWidth: float32(path.Width)})
				return err
			},
			func() error {
				_, err := made.pdfium.FPDFPageObj_SetLineCap(&requests.FPDFPageObj_SetLineCap{PageObject: object, LineCap: enums.FPDF_LINECAP_ROUND})
				return err
			},
			func() error {
				_, err := made.pdfium.FPDFPageObj_SetLineJoin(&requests.FPDFPageObj_SetLineJoin{PageObject: object, LineJoin: enums.FPDF_LINEJOIN_ROUND})
				return err
			},
		} {
			if err := set(); err != nil {
				return nil, err
			}
		}
	}
	_, err = made.pdfium.FPDFPath_SetDrawMode(&requests.FPDFPath_SetDrawMode{PageObject: object, FillMode: fill, Stroke: path.Stroke != nil})
	return &object, err
}

// picture is a PNG file as the engine has it, in its box.
func (made *engine) picture(one *file, at ground, picture Picture) (references.FPDF_PAGEOBJECT, error) {
	var none references.FPDF_PAGEOBJECT
	config, err := png.DecodeConfig(bytes.NewReader(picture.PNG))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > pictureMost || config.Height > pictureMost {
		return none, errors.New("a picture that isn't a PNG file, or is too large")
	}
	decoded, err := png.Decode(bytes.NewReader(picture.PNG))
	if err != nil {
		return none, err
	}
	seen := image.NewNRGBA(image.Rect(0, 0, config.Width, config.Height))
	draw.Draw(seen, seen.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	alpha := 1
	if seen.Opaque() {
		alpha = 0
	}
	bitmap, err := made.pdfium.FPDFBitmap_Create(&requests.FPDFBitmap_Create{Width: config.Width, Height: config.Height, Alpha: alpha})
	if err != nil {
		return none, err
	}
	defer func() {
		_, _ = made.pdfium.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: bitmap.Bitmap})
	}()
	buffer, err := made.pdfium.FPDFBitmap_GetBuffer(&requests.FPDFBitmap_GetBuffer{Bitmap: bitmap.Bitmap})
	if err != nil {
		return none, err
	}
	// The engine's memory itself, whose colors are the other way round.
	stride := len(buffer.Buffer) / config.Height
	for y := range config.Height {
		from, to := seen.Pix[y*seen.Stride:], buffer.Buffer[y*stride:]
		for x := 0; x < 4*config.Width; x += 4 {
			to[x], to[x+1], to[x+2], to[x+3] = from[x+2], from[x+1], from[x], from[x+3]
		}
	}
	object, err := made.pdfium.FPDFPageObj_NewImageObj(&requests.FPDFPageObj_NewImageObj{Document: one.document})
	if err != nil {
		return none, err
	}
	if _, err := made.pdfium.FPDFImageObj_SetBitmap(&requests.FPDFImageObj_SetBitmap{ImageObject: object.PageObject, Bitmap: bitmap.Bitmap}); err != nil {
		return none, err
	}
	// A picture is a square of one point, its foot at the origin: here it is
	// laid in its box.
	e, f := at.place(Point{picture.X, picture.Y + picture.H})
	rightX, rightY := at.place(Point{picture.X + picture.W, picture.Y + picture.H})
	topX, topY := at.place(Point{picture.X, picture.Y})
	_, err = made.pdfium.FPDFPageObj_SetMatrix(&requests.FPDFPageObj_SetMatrix{PageObject: object.PageObject,
		Transform: structs.FPDF_FS_MATRIX{A: rightX - e, B: rightY - f, C: topX - e, D: topY - f, E: e, F: f}})
	return object.PageObject, err
}
