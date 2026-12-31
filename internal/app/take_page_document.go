package app

import (
	"errors"
	"io/fs"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/linkcard"
	"leafen.org/leafen/web"
)

// takeLinkPagePath is a take link's address on this server.
const takeLinkPagePath = "/take/{token}"

// servePublicTakeDocument serves the app at a take link's address, headed
// with what is shared, so a chat the link is sent in shows its name before
// anyone opens it. Search engines leave it alone, and no page opened from it
// is told the address, which is all it takes to take the thing.
func servePublicTakeDocument(event *core.RequestEvent) error {
	index, err := fs.ReadFile(web.Dist(), "index.html")
	if err != nil {
		return err
	}
	document := string(index)
	link, err := takeLinkNamed(event, event.Request.PathValue("token"))
	origin, originErr := publicServerOrigin(event.Request)
	if err == nil && originErr == nil {
		naming := loadLinkPreviewNaming(event.App, event.Request)
		document = linkcard.Card{SiteName: naming.title(), Title: link.Title, Description: link.Words, URL: origin + event.Request.URL.Path, Language: naming.Language,
			Picture: linkPreviewCardURL(origin), PictureAlt: naming.title() + " — Leafen"}.Head(document)
	} else {
		if err != nil && !errors.Is(err, errTakeLinkGone) {
			event.App.Logger().Warn("a take link's page couldn't be headed with it", "error", err)
		}
		document = withServerCard(event, document)
	}
	header := event.Response.Header()
	header.Set("X-Robots-Tag", "noindex")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", "no-store")
	setLeafenDocumentPolicy(header, "")
	return event.HTML(http.StatusOK, document)
}

// takeLinkNamed is the link a token opens, for its name alone, while it gives
// anything: its page is headed at once, whether or not its file is made.
func takeLinkNamed(event *core.RequestEvent, token string) (storedTakeLink, error) {
	link, err := loadTakeLinkByToken(event.App, token)
	if err != nil {
		return link, err
	}
	standing, err := takeLinkStandingOf(event.Request.Context(), event.App, link)
	if err == nil && standing.Stopped != nil {
		err = errTakeLinkGone
	}
	return link, err
}
