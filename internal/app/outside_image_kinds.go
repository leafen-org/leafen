package app

import (
	"bytes"
	"io"
	"net/http"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/servedfiles"
)

// What an address on another site holds is a picture only by its own bytes,
// whatever its site says of it: one of the kinds a browser draws, or an SVG
// drawing, which a page shows as any other picture — a badge, a logo — but
// which can hold scripts. A drawing goes out cleaned of what runs or reaches
// out, under the sandbox every drawing Leafen serves goes under
// (servedfiles.CleanDrawing, servedfiles.Decide), so nothing in it runs at
// this server's address even opened there by itself.

const outsideDrawingKind = "image/svg+xml"

// outsidePictureKind is the kind of picture its first bytes say it is;
// anything that is no picture is refused, an SVG among them, which
// outsideDrawing reads.
func outsidePictureKind(head []byte) (string, error) {
	kind := http.DetectContentType(head)
	if !strings.HasPrefix(kind, "image/") {
		kind = laterPictureKind(head)
	}
	if kind == "" || strings.HasPrefix(kind, "image/svg") {
		return "", errNoOutsidePicture()
	}
	return kind, nil
}

func errNoOutsidePicture() error {
	return outsidePictureMissing(refuse(errURLMetadataFetchFailed, "the address holds no picture"))
}

// laterPictureKind is a kind some browsers draw that
// http.DetectContentType doesn't know, "" for none: AVIF and HEIC by the
// brands their first box names, JPEG XL, and TIFF.
func laterPictureKind(head []byte) string {
	if len(head) >= 16 && string(head[4:8]) == "ftyp" {
		box := int(head[0])<<24 | int(head[1])<<16 | int(head[2])<<8 | int(head[3])
		brands := string(head[8:min(max(box, 12), len(head))])
		for _, brand := range []struct{ name, kind string }{
			{"avif", "image/avif"}, {"avis", "image/avif"}, {"heic", "image/heic"}, {"heix", "image/heic"}, {"mif1", "image/heic"},
		} {
			if strings.Contains(brands, brand.name) {
				return brand.kind
			}
		}
	}
	for _, start := range []struct{ bytes, kind string }{
		{"\xff\x0a", "image/jxl"}, {"\x00\x00\x00\x0cJXL \r\n\x87\n", "image/jxl"}, {"II*\x00", "image/tiff"}, {"MM\x00*", "image/tiff"},
	} {
		if bytes.HasPrefix(head, []byte(start.bytes)) {
			return start.kind
		}
	}
	return ""
}

// holdsOutsideDrawing is whether an answer looks an SVG drawing: markup its
// site calls one, or that names one near its start.
func holdsOutsideDrawing(stated string, head []byte) bool {
	start := bytes.TrimSpace(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf")))
	return bytes.HasPrefix(start, []byte("<")) &&
		(strings.Contains(strings.ToLower(stated), "svg") || bytes.Contains(bytes.ToLower(head), []byte("<svg")))
}

// outsideDrawing is an SVG drawing read whole and cleaned.
func outsideDrawing(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, servedfiles.MaxDrawing+1))
	if err != nil {
		return nil, errURLMetadataFetchFailed
	}
	if len(data) > servedfiles.MaxDrawing {
		return nil, outsidePictureMissing(errURLMetadataResponseTooLarge)
	}
	data, fits := withDrawingEntities(data)
	if !fits {
		return nil, outsidePictureMissing(errURLMetadataResponseTooLarge)
	}
	cleaned, err := servedfiles.CleanDrawing(data)
	if err != nil {
		return nil, errNoOutsidePicture()
	}
	return cleaned, nil
}

// drawingEntity is a short word an SVG gives a name to before its drawing.
// Drawing programs name the addresses its parts are told by so ("&ns_svg;"),
// and without them read nothing of it is drawn.
var drawingEntity = regexp.MustCompile(`<!ENTITY\s+([A-Za-z_][\w.-]{0,40})\s+(?:"([^"<&%]{0,128})"|'([^'<&%]{0,128})')\s*>`)

const (
	drawingEntitiesMost      = 32
	drawingEntitiesMostBytes = 1 << 20
)

// withDrawingEntities writes out the words a drawing names, in one no larger
// than drawing programs' own; false, with nothing written out, where the
// drawing they make would be larger than one that is cleaned
// (servedfiles.MaxDrawing), counted before it is made.
func withDrawingEntities(data []byte) ([]byte, bool) {
	if len(data) > drawingEntitiesMostBytes || !bytes.Contains(data, []byte("<!ENTITY")) {
		return data, true
	}
	words, named, size := []string{}, map[string]bool{}, len(data)
	for _, entity := range drawingEntity.FindAllSubmatch(data, drawingEntitiesMost) {
		// A name given twice is written out as it was first given.
		name, word := "&"+string(entity[1])+";", string(entity[2])+string(entity[3])
		if named[name] {
			continue
		}
		named[name] = true
		size += bytes.Count(data, []byte(name)) * (len(word) - len(name))
		words = append(words, name, word)
	}
	if size > servedfiles.MaxDrawing {
		return nil, false
	}
	return []byte(strings.NewReplacer(words...).Replace(string(data))), true
}

// outsidePictureHeaders are how a picture from another site goes out:
// under a policy that runs and reaches nothing, as the kind its bytes are and
// no other. A drawing goes as every drawing Leafen serves does, but under no
// name: the page saving it knows what it is called, and a name given here
// would stand over that one.
func outsidePictureHeaders(header http.Header, cache, kind string) {
	header.Set("Cache-Control", cache)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	header.Set("Content-Type", kind)
	if kind != outsideDrawingKind {
		return
	}
	serving := servedfiles.Decide("picture.svg", kind, false)
	header.Set("Content-Security-Policy", serving.Policy)
	header.Set("Content-Disposition", "attachment")
}
