package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image/png"
	"io/fs"
	"net/http"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/linkcard"
	"leafen.org/leafen/web"
)

// The server's own link preview: a messenger, chat app or search engine
// that reads the server's address — its first screen, its sign-in, any
// address of the app but a published page's — gets an Open Graph and
// Twitter card whatever page it names: og:type website, og:url the app's
// root and a 1200×625 picture. The card is the
// server's: its name, Leafen's one line in the server's language, and a
// wide picture the server draws from its icon (KakaoTalk had made the
// preview of the 180px touch icon, stretched and blurred, with its own
// words). The picture holds the icon, large, and Leafen's name,
// whatever the server is called or speaks: the server's own name is the
// card's title alone (the server has no Korean font for a name in Hangul).
// A reader of a preview is signed in to
// nothing: a page's address says nothing of the page unless the page is
// published to the web (link_preview_page.go).

const (
	linkPreviewCardPath = "/link-preview.png"
	linkPreviewIconFile = "icon-512.png"
)

// The line a server's card says under its name: Leafen's, as its own site
// and README say it.
var linkPreviewProductLine = map[string]string{
	accountLanguageKo: "노션을 오픈소스로 다시 만들었습니다.",
	accountLanguageEn: "Notion, rebuilt as open source.",
}

// linkPreviewNaming is what the server's card says it is.
type linkPreviewNaming struct {
	Name     string
	Alias    string
	Language string
}

// loadLinkPreviewNaming reads the server's name and the language its card
// speaks: that of the person who set the server up, else the reader's.
func loadLinkPreviewNaming(app core.App, request *http.Request) linkPreviewNaming {
	stored := struct {
		Name  string `db:"server_name"`
		Admin string `db:"setup_admin_id"`
		Alias string `db:"server_alias"`
	}{}
	// dropped read: the card's words only; unread, it goes by the default
	// name in the reader's language.
	_, _ = queryOne(app.DB().NewQuery(`
		SELECT [[server_name]], [[setup_admin_id]],
			COALESCE((SELECT [[alias]] FROM {{leafen_server_identity}} WHERE [[id]] = 'current'), '') AS [[server_alias]]
		FROM {{leafen_server_settings}} WHERE [[id]] = 'default'
	`), &stored)
	return linkPreviewNaming{Name: stored.Name, Alias: stored.Alias, Language: textLanguageOfCode(personLanguageCode(app, stored.Admin, request))}
}

// serviceCardLanguage is the language of a link's card for a service beside the
// documents (account.Checks.CardLanguage), by the same rule as the server's own.
func serviceCardLanguage(app core.App, request *http.Request) string {
	administrator := ""
	// dropped read: the card's language only; unread, it is the reader's
	_ = app.DB().NewQuery(`SELECT [[setup_admin_id]] FROM {{leafen_server_settings}} WHERE [[id]] = 'default'`).Row(&administrator)
	return personLanguageCode(app, administrator, request)
}

// title is the server's name as its people read it: its administrators'
// name, or its alias in the card's language.
func (naming linkPreviewNaming) title() string {
	return serverDisplayNameIn(naming.Language, naming.Name, naming.Alias)
}

// withServerCard heads the app's document with the server's card, for an
// address that shows nothing else: the app's own, and a share link or site
// that is unknown, turned off or expired — which says nothing of its page,
// as a messenger had made a blurred preview of the touch icon for it too.
func withServerCard(event *core.RequestEvent, document string) string {
	origin, err := publicServerOrigin(event.Request)
	if err != nil {
		return document
	}
	return appDocumentWithServerCard(document, origin, loadLinkPreviewNaming(event.App, event.Request))
}

// appDocumentWithServerCard heads the app's document with the server's card.
func appDocumentWithServerCard(document, origin string, naming linkPreviewNaming) string {
	title := naming.title()
	return linkcard.Card{SiteName: "Leafen", Title: title, Description: linkPreviewProductLine[naming.Language], URL: origin + "/",
		Language: naming.Language, Picture: linkPreviewCardURL(origin), PictureAlt: title + " — Leafen"}.Head(document)
}

// The card's picture is drawn once from the icon; its address names the
// icon, so a card read again after the icon changed is the new one (a
// messenger keeps a picture by its address).
var linkPreviewCardDrawn struct {
	sync.Mutex
	version string
	picture []byte
}

func linkPreviewIcon() []byte {
	icon, _ := fs.ReadFile(web.Dist(), linkPreviewIconFile)
	return icon
}

func linkPreviewCardVersion() string {
	digest := sha256.Sum256(linkPreviewIcon())
	return hex.EncodeToString(digest[:])[:16]
}

// linkPreviewCardURL is the card picture's address on the server at origin.
func linkPreviewCardURL(origin string) string {
	return origin + linkPreviewCardPath + "?v=" + linkPreviewCardVersion()
}

// serveLinkPreviewCard draws the server's card picture.
func serveLinkPreviewCard(event *core.RequestEvent) error {
	version := linkPreviewCardVersion()
	linkPreviewCardDrawn.Lock()
	defer linkPreviewCardDrawn.Unlock()
	if linkPreviewCardDrawn.version != version {
		picture, err := drawLinkPreviewCard()
		if err != nil {
			return apiErrorWithCause(event, http.StatusInternalServerError, errorCodePublicContentFailed,
				"Couldn't draw the link preview.", "link_preview.card", "draw", errorCodePublicContentFailed, err)
		}
		linkPreviewCardDrawn.version, linkPreviewCardDrawn.picture = version, picture
	}
	event.Response.Header().Set("Cache-Control", "public, max-age=3600")
	return event.Blob(http.StatusOK, "image/png", linkPreviewCardDrawn.picture)
}

// drawLinkPreviewCard draws the card: the server's icon, and Leafen's name under it.
func drawLinkPreviewCard() ([]byte, error) {
	// dropped read: an icon that didn't read leaves the name alone on the card
	icon, _ := png.Decode(bytes.NewReader(linkPreviewIcon()))
	return linkcard.Draw(icon, "Leafen")
}
