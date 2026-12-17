package app

import (
	"context"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's file saved from a service's screen — the office's editors, whose
// window saves as the person, holding no token of its own — names the
// service in the page's history beside the person, as a save through an app
// named the app ("〈이름〉 · 오피스" where it read "〈이름〉 · 오피스 편집기"):
// the save says which service it came from ("service" in its body), and the
// version names that service in the saver's language (serviceNameFor) as the
// connection it was made through. Only a service that opens the person's
// files (serviceFileOpenersFor) is named — the history's line is no free
// text — and a save naming another goes on as the person's own, unnamed,
// rather than losing what was saved over a name. A save made with a key or
// a connection names that, as before (pageHistoryConnectionName).

// pageHistoryServicePrefix starts the connection id of a version saved from
// a service's screen: "service:" and the service's name.
const pageHistoryServicePrefix = "service:"

type pageFileServiceContextKey struct{}

// namePageFileService has the request's save name the service it says it was
// made in, when that service opens the person's files.
func namePageFileService(event *core.RequestEvent, personID, service string) {
	service = strings.TrimSpace(service)
	if service == "" {
		return
	}
	ctx := event.Request.Context()
	openers, err := serviceFileOpenersFor(ctx, event.App, personID)
	// dropped read: names the save's service only; unread, the save names none
	if err != nil || !slices.ContainsFunc(openers, func(one serviceFileOpener) bool { return one.service == service }) {
		return
	}
	connection := pageHistoryConnection{Name: serviceNameFor(ctx, event.App, service, personID), ID: pageHistoryServicePrefix + service}
	event.Request = event.Request.WithContext(context.WithValue(ctx, pageFileServiceContextKey{}, connection))
}

// pageFileServiceOf is the service a request's save was made in, if it named one.
func pageFileServiceOf(ctx context.Context) (pageHistoryConnection, bool) {
	connection, ok := ctx.Value(pageFileServiceContextKey{}).(pageHistoryConnection)
	return connection, ok
}
