package platform

import (
	"context"
	"net/http"
)

// What an app asked as it was installed, told again of the version installed:
// the same lines its review had, made by the same rows (asked_rows.go), so
// that whatever a review comes to say is said here too. Server admin › Apps
// shows them whole beside the few it keeps in sight.

// askedInstalled are an installed app's lines, what isn't open to it now
// marked so (stand), a link with another app that is cut off too.
func (service *Service) askedInstalled(ctx context.Context, app *installed, language string) []askedLine {
	from := service.askedOf(ctx, app.whole, language, func(name string) []byte {
		// dropped read: its tables' files say what an update changes, and none is compared here
		kept, _, _ := service.file(ctx, app.manifest.Slug, name)
		return kept
	})
	// dropped read: unread, another app's action goes by its own name, and the app's details say what works
	links, _ := service.linksOf(ctx, app, language)
	for _, each := range links {
		from.links = append(from.links, reviewedLink{linkView: each})
	}
	let := service.guestsLet(ctx, app.manifest.ID)
	from.guestsByLink = let.Links && !let.opensTo(app.audience)
	lines := []askedLine{}
	for _, row := range askedRows {
		if items := row.asks(from); len(items) > 0 {
			lines = append(lines, askedLine{Kind: row.kind, Head: row.head, Items: items})
		}
	}
	stand(lines, from, app.manifest, nil)
	lines = headed(lines)
	for index, line := range lines {
		for at, item := range line.Items {
			if item.Stands != "" {
				line.Items[at].Stands = askedOff
			}
		}
		lines[index].Said = line.words(from)
	}
	return lines
}

// askedOff is what an installed app's item stands as while it isn't open to
// it: kept off by the administrator, or waiting for them.
const askedOff = "off"

// seenByManagers says of an app's files that only those it was passed on to
// see them all (managers.go), not the server's administrators.
const seenByManagers = "managers"

// filesSeenBy says so of an app, "" while the administrators manage it: what
// its review tells of its files goes by it.
func (service *Service) filesSeenBy(appID string) string {
	if service == nil {
		return ""
	}
	if _, handed, err := service.managersOf(context.Background(), appID); err == nil && !handed {
		return ""
	}
	return seenByManagers
}

// adminAsked answers them, with the services the app uses in full: GET
// api/admin/asked?app=app:<slug>.
func (service *Service) adminAsked(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return
	}
	slug, _ := appSlug(request.URL.Query().Get("app"))
	app, held := service.app(slug)
	if !held {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app.")
		return
	}
	ctx := request.Context()
	language := service.language(ctx, identity.UserID)
	answer(response, map[string]any{"id": app.manifest.ID, "asks": service.askedInstalled(ctx, app, language), "uses": service.usesOf(ctx, app.whole, language)})
}

// guestFilesView is what people with no account may put in an app's files: how
// many megabytes one takes at most, and all of theirs together.
type guestFilesView struct {
	Each int `json:"each"`
	All  int `json:"all"`
}

// guestsMay are what people with no account may do in an app and put in its
// files, or may once they are let in: a part the administrator keeps shut is
// among its doors instead.
func (app *installed) guestsMay(language string) (acts []guestActView, files *guestFilesView) {
	guests := partOf(app.whole.Guests)
	if !app.opened.keptShut(guestsActions) {
		acts = guests.shown(language)
	}
	if guests.Files != nil && !app.opened.keptShut("guests.files") {
		files = &guestFilesView{Each: guests.Files.Megabytes, All: int(totalBytes(guests.Files.Total) >> 20)}
	}
	return acts, files
}
