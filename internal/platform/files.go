package platform

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"

	"leafen.org/leafen/internal/account"
)

// An app's screen shows its person's files — a picture in a grid, say — the
// way its worker reads anything as them (calls.go): the platform's frame
// asks GET /a/<slug>/_/files/{id} as the person signed in at it, and the
// server reads the file's bytes as the app acting as them (account.Apps'
// File), under what they let the app use (the pages), their key's grade and
// the file's own read — a page they can read, nothing the organization keeps
// from being downloaded, none in an organization that turned the app off.
// The bytes go on as they are read, a film never held whole. The frame hands
// them to the screen, which reaches nothing of Leafen's itself
// (sdk/platform/ui/leafen.js fileURL). Each read is in the record of the
// app's calls.

// pagesFiles is the pages' address of a file's bytes, the one read an app's
// file takes.
const pagesFiles = "/api/leafen/v1/files/"

// fileID is how a file's id looks; another is no file.
var fileID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// fileQuery is what a read of a file takes of its address: a picture's
// width (w), a film's still (poster=1).
var fileQuery = []string{"w", "poster"}

// fileAsked are the headers a read of a file goes with: a part of its bytes,
// or none when the browser holds them already.
var fileAsked = []string{"Range", "If-None-Match"}

// personFile answers a file's bytes as the person reads it through the app.
func (service *Service) personFile(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	if !app.runs() {
		status, code, message := pausedRefusal(app)
		refuse(response, status, code, message)
		return
	}
	id := request.PathValue("id")
	if !fileID.MatchString(id) {
		refuse(response, http.StatusNotFound, "file_not_found", "No file is at this address.")
		return
	}
	// One of the app's own files, where it is one, before the pages' (file_passes.go).
	if service.ownFile(response, request, app, identity, id) {
		return
	}
	if service.checks.Apps.File == nil {
		refuse(response, http.StatusServiceUnavailable, "uses_nothing", "This server lets no app read files.")
		return
	}
	query := url.Values{}
	for _, name := range fileQuery {
		if value := request.URL.Query().Get(name); value != "" {
			query.Set(name, value)
		}
	}
	target := pagesFiles + id
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	header := http.Header{}
	for _, name := range fileAsked {
		if value := request.Header.Get(name); value != "" {
			header.Set(name, value)
		}
	}
	by := actor(app, service.language(request.Context(), identity.UserID))
	read, err := service.checks.Apps.File(request.Context(), account.AppCall{App: by, Person: identity, For: request,
		Method: http.MethodGet, Target: target, Header: header})
	status := read.Status
	switch {
	case errors.Is(err, account.ErrAppNotAllowed) && app.keptShut("uses.pages") != nil:
		status = http.StatusForbidden
		refuse(response, status, reasonNotApproved, "The administrator hasn't opened the pages to this app, where the file is.")
	case errors.Is(err, account.ErrAppNotAllowed):
		status = http.StatusForbidden
		refuse(response, status, "not_allowed", "You haven't let this app use the pages, where the file is.")
	case errors.Is(err, account.ErrAppNoWay):
		status = http.StatusForbidden
		refuse(response, status, "person_held", "No app may act as you now.")
	case errors.Is(err, account.ErrAppNoService):
		status = http.StatusNotFound
		refuse(response, status, "file_not_found", "No file is at this address.")
	case err != nil:
		status = http.StatusBadGateway
		refuse(response, status, "file_unread", "The file couldn't be read.")
	default:
		defer read.Body.Close()
		sent := response.Header()
		for name, values := range read.Header {
			sent[name] = values
		}
		// The bytes are never a page of Leafen's, nor another site's to show.
		sent.Set("Content-Security-Policy", "sandbox; default-src 'none'")
		sent.Set("X-Content-Type-Options", "nosniff")
		sent.Set("Cross-Origin-Resource-Policy", "same-origin")
		sent.Set("Referrer-Policy", "no-referrer")
		if status < 200 || status >= 300 {
			sent.Set("Cache-Control", "no-store")
		}
		response.WriteHeader(status)
		_, _ = io.Copy(response, read.Body)
	}
	kept := context.WithoutCancel(request.Context())
	service.record(kept, by, identity, http.MethodGet, target, status)
	service.counted(kept, by.ID, status)
}
