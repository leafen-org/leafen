// Package linkcard heads a page with the card a link to it shows where it is
// pasted — in a messenger, a chat app, a search engine's list —, for every page
// the server answers that such a reader comes to with no account: the server's
// own (internal/app/link_preview_card.go) and an installed app's
// (internal/platform/link_card.go). Whoever asks for a card has settled what it
// may say; here is how it is written and how its picture is drawn.
package linkcard

import (
	"bytes"
	"html"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Width and Height are a card's picture's, as the readers of cards ask for it.
const (
	Width  = 1200
	Height = 630
)

// Card is what a link says of the page it leads to. What it doesn't know is "".
type Card struct {
	SiteName, Title, Description string
	// URL is the page's own address.
	URL string
	// Language is the one its words are in, by its code.
	Language string
	// Picture is where its picture is (Draw), and PictureAlt what is on it.
	Picture, PictureAlt string
}

// locales are the languages a card names as its own, as a reader of cards does.
var locales = map[string]string{"ko": "ko_KR", "en": "en_US"}

// Head is a document with the card in its head. Everything in the card is text
// there, whoever wrote it.
func (card Card) Head(document string) string {
	head := []string{}
	says := func(kind, name, content string) {
		if content != "" {
			head = append(head, `<meta `+kind+`="`+name+`" content="`+html.EscapeString(content)+`" />`)
		}
	}
	says("property", "og:type", "website")
	says("property", "og:site_name", card.SiteName)
	says("property", "og:title", card.Title)
	says("property", "og:description", card.Description)
	says("name", "description", card.Description)
	says("property", "og:url", card.URL)
	says("property", "og:locale", locales[card.Language])
	kind := "summary"
	if card.Picture != "" {
		kind = "summary_large_image"
		says("property", "og:image", card.Picture)
		says("property", "og:image:type", "image/png")
		says("property", "og:image:width", strconv.Itoa(Width))
		says("property", "og:image:height", strconv.Itoa(Height))
		says("property", "og:image:alt", card.PictureAlt)
	}
	says("name", "twitter:card", kind)
	says("name", "twitter:title", card.Title)
	says("name", "twitter:description", card.Description)
	if card.Picture != "" {
		says("name", "twitter:image", card.Picture)
		says("name", "twitter:image:alt", card.PictureAlt)
	}
	return strings.Replace(document, "</head>", "    "+strings.Join(head, "\n    ")+"\n  </head>", 1)
}

// SiteOn is what a card calls the site of a page that people of the server
// wrote, rather than Leafen: the server's address, so that whoever reads the
// card knows whose server it is on.
func SiteOn(origin string) string {
	host := origin
	if parsed, err := url.Parse(origin); err == nil && parsed.Host != "" {
		host = parsed.Host
	}
	return host + " on Leafen"
}

var (
	paper = color.RGBA{0xF7, 0xF6, 0xF3, 0xFF}
	ink   = color.RGBA{0x37, 0x35, 0x2F, 0xFF}
)

// iconSide is how large an icon is on a card, its longer side.
const iconSide = 400

// Draw is a card's picture: an icon, large, on Leafen's paper, and a name under
// it, "" for none, both in the middle, so that a messenger that shows the
// middle of it as a square keeps them. The name is in the one font the server
// has, Go's own, which has no letters of Korean, Japanese or Chinese.
func Draw(icon image.Image, name string) ([]byte, error) {
	card := image.NewRGBA(image.Rect(0, 0, Width, Height))
	draw.Draw(card, card.Bounds(), image.NewUniform(paper), image.Point{}, draw.Src)
	top := (Height - iconSide) / 2
	if name != "" {
		top = 66
	}
	if icon != nil && !icon.Bounds().Empty() {
		wide, high := icon.Bounds().Dx(), icon.Bounds().Dy()
		longer := max(wide, high)
		wide, high = max(1, wide*iconSide/longer), max(1, high*iconSide/longer)
		left, top := (Width-wide)/2, top+(iconSide-high)/2
		draw.CatmullRom.Scale(card, image.Rect(left, top, left+wide, top+high), icon, icon.Bounds(), draw.Over, nil)
	}
	if bold := boldFont(); bold != nil && name != "" {
		drawLine(card, bold, name, 56, 552)
	}
	return Encode(card)
}

var boldFont = sync.OnceValue(func() *opentype.Font {
	bold, _ := opentype.Parse(gobold.TTF)
	return bold
})

// drawLine draws one centered line at baseline y, made smaller until it fits
// the card with room on each side.
func drawLine(card *image.RGBA, typeface *opentype.Font, text string, size float64, baseline int) {
	const room = Width - 2*72
	for ; size >= 24; size -= 4 {
		face, err := opentype.NewFace(typeface, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return
		}
		width := font.MeasureString(face, text).Ceil()
		if width <= room || size-4 < 24 {
			drawer := font.Drawer{Dst: card, Src: image.NewUniform(ink), Face: face, Dot: fixed.P((Width-width)/2, baseline)}
			drawer.DrawString(text)
			_ = face.Close()
			return
		}
		_ = face.Close()
	}
}

// Encode writes a picture as a card's is: small, as it is made once and read by many.
func Encode(picture image.Image) ([]byte, error) {
	encoded := bytes.Buffer{}
	err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&encoded, picture)
	return encoded.Bytes(), err
}
