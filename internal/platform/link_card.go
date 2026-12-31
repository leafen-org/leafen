package platform

import (
	"bytes"
	"context"
	"html"
	"image"
	"net/http"
	"strings"
	"sync"

	"leafen.org/leafen/internal/linkcard"
)

// What a link to an app says where it is pasted, in a messenger or on a page of
// links, and what its tab is called before anything of it has run: its name, its
// line on what it is for and its picture, once the app is open to anyone with
// its address (opensByAddress), and at a place of its guests' what the app says
// of that place (place_cards.go). Whoever reads a link for its card has no
// account and runs nothing, so all of it is in the page as it first comes, read
// from what is kept: no link that is read runs an app.
//
// Every other address under /a/ comes as one page, to the letter and with the
// same headers: of an app that is shut, stopped, open by links alone, or not
// there. A name would tell a stranger which apps a server has. The one question
// asked first is opensByAddress, which reads as much for no app as for one.
//
// Nothing of a card is kept by a browser or a proxy without asking again, its
// picture neither, so the first answer after an address is shut says nothing.

// cardPicture is where an app's picture for its links' cards is, under its address.
const cardPicture = "_/card.png"

// cardTitleMost is how long what stands before the app's name is, in a card's
// title as in a tab's (platform-web/src/tabTitle.ts).
const cardTitleMost = 80

// linkCard is what an app's page says of itself in its head.
type linkCard struct {
	linkcard.Card
	// place is the one of the app's guests' that said is what the app calls, ""
	// where the title is the app's own name.
	place, said string
	// unlisted keeps the page out of what search engines list.
	unlisted bool
}

// head is a page with the card in its head and its title. What the app calls
// the place, and which, stand on the title, for the tab to be called so while
// the page is at that place (platform-web/src/tabTitle.ts).
func (card linkCard) head(page string) string {
	of := ""
	if card.place != "" {
		of = ` data-place="` + html.EscapeString(card.place) + `" data-title="` + html.EscapeString(card.said) + `"`
	}
	return card.Card.Head(strings.Replace(page, "<title>Leafen</title>", "<title"+of+">"+html.EscapeString(card.Title)+"</title>", 1))
}

// linkCard is what the page at an app's address says, false where it says
// nothing, as for every app that isn't open to anyone with its address.
func (service *Service) linkCard(request *http.Request) (linkCard, bool) {
	ctx := request.Context()
	app, _ := service.app(request.PathValue("slug"))
	if !service.opensByAddress(ctx, app) {
		return linkCard{}, false
	}
	place, shown := pagePlace(request)
	if !shown {
		return linkCard{}, false
	}
	origin, err := service.cardOrigin(request)
	if err != nil {
		return linkCard{}, false
	}
	language := "en"
	if service.checks.CardLanguage != nil {
		language = service.checks.CardLanguage(request)
	}
	name := oneLine(app.manifest.NameIn(language))
	card := linkCard{Card: linkcard.Card{SiteName: linkcard.SiteOn(origin), Title: name, Description: oneLine(nameIn(app.manifest.Description, language)),
		URL: origin + appLink(app, ""), Language: language}}
	if isCardPicture(app.manifest.Icon) {
		card.Picture, card.PictureAlt = origin+Prefix+app.manifest.Slug+"/"+cardPicture+"?v="+app.digest[:16], name
	}
	// One that didn't read is called what the app is, and kept out of what
	// search engines list, as it may have said to.
	said, unread := service.placeCardAt(ctx, app, place)
	if said.Title != "" {
		card.Title, card.place, card.said = titled(said.Title, name), place, said.Title
		card.URL = origin + appLink(app, place)
	}
	if said.Text != "" {
		card.Description = said.Text
	}
	if said.Title != "" || said.Text != "" {
		// The app's own words, in whatever language it wrote them.
		card.Language = ""
	}
	card.unlisted = unread != nil || said.Search != nil && !*said.Search
	return card, true
}

// titled is a title with whose it is after it, always: an app writes what it
// likes before its own name, and can't pass for another by it.
func titled(title, app string) string {
	if title == app {
		return app
	}
	return title + " | " + app
}

func (service *Service) cardOrigin(request *http.Request) (string, error) {
	if service.checks.PublicOrigin == nil {
		return "", nil
	}
	return service.checks.PublicOrigin(request)
}

// pagePlace is the place in an app its page is asked for at, as the page reads
// its own address (platform-web/src/places.ts placeHere), "" for the first; and
// whether the page there is one a stranger comes to, which of Leafen's own
// under "_/" the one that an invite link opens alone is.
func pagePlace(request *http.Request) (string, bool) {
	rest := strings.TrimRight(request.PathValue("rest"), "/")
	place := request.URL.Query().Get("open")
	switch {
	case rest == "_/guest":
		// Its link says where it opens after "#", which no server is sent.
		return "", true
	case strings.HasPrefix(rest+"/", "_/"):
		return "", false
	case place == "" && !strings.HasPrefix(rest, "_"):
		place = rest
	}
	if len(place) > maxNoticeOpen {
		place = ""
	}
	return place, true
}

// isCardPicture says an app's icon is one the server draws: a drawing (SVG)
// isn't, and a link to such an app has no picture.
func isCardPicture(icon string) bool {
	switch screenType(icon) {
	case "image/png", "image/jpeg", "image/webp":
		return true
	}
	return false
}

// cardPictures are the pictures drawn for the links to the apps, each app's of
// its package as installed, one drawn at a time.
type cardPictures struct {
	sync.Mutex
	drawn map[string]drawnCard
}

type drawnCard struct {
	digest  string
	picture []byte
}

// iconMost is the most pixels an icon drawn on a card has.
const iconMost = 16 << 20

// linkCardPicture answers the picture of the links to an app: GET
// /a/<slug>/_/card.png, for one open to anyone with its address, and for every
// other the same as where there is none.
func (service *Service) linkCardPicture(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	app, _ := service.app(request.PathValue("slug"))
	if !service.opensByAddress(ctx, app) || !isCardPicture(app.manifest.Icon) {
		http.NotFound(response, request)
		return
	}
	picture, err := service.drawnFor(ctx, app)
	if err != nil {
		http.NotFound(response, request)
		return
	}
	header := response.Header()
	header.Set("Content-Type", "image/png")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-cache")
	header.Set("ETag", `"`+app.digest+`"`)
	if strings.Contains(request.Header.Get("If-None-Match"), app.digest) {
		response.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = response.Write(picture)
}

func (service *Service) drawnFor(ctx context.Context, app *installed) ([]byte, error) {
	pictures, slug := &service.cardPictures, app.manifest.Slug
	pictures.Lock()
	defer pictures.Unlock()
	if held := pictures.drawn[slug]; held.digest == app.digest {
		if held.picture == nil {
			return nil, image.ErrFormat
		}
		return held.picture, nil
	}
	content, _, err := service.file(ctx, slug, app.manifest.Icon)
	if err != nil {
		return nil, err
	}
	picture, err := drawnCardOf(content)
	if pictures.drawn == nil {
		pictures.drawn = map[string]drawnCard{}
	}
	// One that doesn't draw is kept as such, and not tried at each ask.
	pictures.drawn[slug] = drawnCard{digest: app.digest, picture: picture}
	return picture, err
}

func drawnCardOf(icon []byte) ([]byte, error) {
	size, _, err := image.DecodeConfig(bytes.NewReader(icon))
	if err != nil {
		return nil, err
	}
	if size.Width*size.Height > iconMost {
		return nil, image.ErrFormat
	}
	drawn, _, err := image.Decode(bytes.NewReader(icon))
	if err != nil {
		return nil, err
	}
	return linkcard.Draw(drawn, "")
}
