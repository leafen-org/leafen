package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form's link opens the app's own document, as any page of the app does
// (link_preview_page.go). Opened by its embed address — its link with
// "?embed=1", the code "이 양식 임베드" hands out — a form open to anyone with
// its link may sit in another site's frame: its document drops the server's
// SAMEORIGIN and names every site as one that may frame it. Every other form
// address, a form kept to its workspace or closed, a link no form has, and
// every other page of the app, keeps SAMEORIGIN, so no other site can put a
// signed-in person's app under its own page to press it for them.

func registerFormDocumentRoute(event *core.ServeEvent) {
	registerAppDocumentRoute(event, "/form/{token}", serveFormDocument)
}

func serveFormDocument(event *core.RequestEvent) error {
	setLeafenDocumentPolicy(event.Response.Header(), "")
	if event.Request.URL.Query().Get("embed") == "1" {
		frameable, err := publicFormFrameable(event.App, strings.TrimSpace(event.Request.PathValue("token")))
		if err != nil {
			return err
		}
		if frameable {
			event.Response.Header().Del("X-Frame-Options")
			event.Response.Header().Set("Content-Security-Policy", leafenDocumentPolicy("")+
				"; frame-ancestors * "+strings.Join(packagedClientOrigins, " "))
		}
	}
	return serveAppDocument(event)
}

// publicFormFrameable says whether the form a link names answers anyone who
// opens it, as its definition does for someone signed out
// (authorizeFormDefinition): open to the web, not closed or gone, and its
// organization and teamspace letting it be published. One held for a while is
// one still, which says so in its frame (form_held.go), as one whose workspace
// moved to another server does (form_moved.go). A form refused for any other
// reason is not; only the database failing to answer fails the page.
func publicFormFrameable(app core.App, token string) (bool, error) {
	link, err := loadStoredFormLinkByToken(app, token)
	if err != nil {
		return false, storageFailureOnly(err)
	}
	if link.Audience != formAudienceWeb {
		return false, nil
	}
	if err := authorizeFormDefinition(app, "", link); err != nil && !errors.As(err, new(*formHeldError)) && !errors.As(err, new(*formMovedError)) {
		return false, storageFailureOnly(err)
	}
	return true, nil
}

// storageFailureOnly is the error itself when the database failed, and nil
// for a refusal, which keeps the frame closed.
func storageFailureOnly(err error) error {
	if storageFailure(err) {
		return err
	}
	return nil
}
