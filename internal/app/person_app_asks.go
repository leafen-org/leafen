package app

import (
	"context"
	"net/http"
	"regexp"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
)

// What an installed app does only with its person's yes each time: what an
// agent of theirs asks before doing it (user_key_acting_ask.go), and what a
// service says is asked about (account.AppAsks). The request is made as far
// as the question and no further: its answer carries the question, in the
// person's language — what it does, to what, whom it opens something to —,
// the platform shows it to them outside the app's screen, and on their yes
// makes the same request again with that question's key (account.AppCall.Yes).
// The question is made again then, and the request goes on only where it
// still says the same: a page shared more widely since asks anew.

// personAppAsking is an app's request on its way: the question its person
// said yes to, and the one it has to ask.
type personAppAsking struct {
	yes      string
	question *account.AppQuestion
}

type personAppAskingKey struct{}

// personAppAskedPaths are the pages' routes closed to a page plugin
// (appTokenClosedPath) that an installed app reaches: each asks first.
var personAppAskedPaths = regexp.MustCompile(`^/pages/[^/]+/(public-mutations|share-inheritance)$`)

// personAppClosed says whether a route of the pages' API is closed to an
// installed app: one its rule says is never an app's (neverApps), the page
// plugins' own, and what carries something out of Leafen by itself.
func personAppClosed(rule userKeyRule, path string) bool {
	return rule.apps == userKeyAppsNever || personAppPluginPaths.MatchString(path) ||
		appTokenClosedPath(path) && !personAppAskedPaths.MatchString(path)
}

// askPersonApp lets an app's request go on where its person said yes to
// this very question, and otherwise answers that they are asked first
// (true, the question kept for the platform).
func askPersonApp(event *core.RequestEvent, question account.AppQuestion) (bool, error) {
	asking, _ := event.Request.Context().Value(personAppAskingKey{}).(*personAppAsking)
	if asking != nil && asking.yes != "" && asking.yes == question.Key() {
		return false, nil
	}
	if asking != nil {
		asking.question = &question
	}
	return true, refuseUserKey(event, http.StatusPreconditionRequired, errorCodeUserKeyApprovalRequired,
		"The person is asked first: it goes ahead only with their yes.")
}

// personAppLanguage is the language an app's person is asked in.
func personAppLanguage(app core.App, personID string) string {
	language, err := serverTextLanguage(app, personID, nil)
	// dropped read: words' language only; unread, they are in English
	if err != nil {
		language = accountLanguageEn
	}
	return language
}

// personAppAskedKind is what kind of action a route only an installed app's
// person is asked about is (opensToMore).
var personAppAskedKind = map[string]string{
	"POST /pages/{pageId}/guest-requests": "sharing", "POST /pages/{pageId}/teamspace-conversion": "sharing",
	"POST /pages/{pageId}/workspace-move":                                "sharing",
	"PUT /workspaces/{workspaceId}/teamspaces/{teamspaceId}/invite-link": "members",
	"POST /workspaces/{workspaceId}/teamspace-mutations":                 "members",
}

// personAppWebSays is a change of a page's sharing on the web as its person
// is asked about it: what it does, and who comes to see the page.
type personAppWebSays struct{ does, seen meant.Line }

var (
	personAppWebOpens  = personAppWebSays{does: meant.PagesSharesToWeb, seen: meant.PagesSharesToWebMore}
	personAppWebCloses = personAppWebSays{does: meant.PagesStopsWebSharing, seen: meant.PagesStopsWebSharingMore}
)

// personAppWebSharing words such a change by the action its request names.
var personAppWebSharing = map[string]func(body []byte) personAppWebSays{
	"POST /pages/{pageId}/public-mutations set_web_sharing": func(body []byte) personAppWebSays {
		sent := struct {
			Enabled bool `json:"enabled"`
		}{}
		if readUserKeyBodyInto(body, &sent) == nil && !sent.Enabled {
			return personAppWebCloses
		}
		return personAppWebOpens
	},
	"POST /pages/{pageId}/public-mutations publish_site":   func([]byte) personAppWebSays { return personAppWebOpens },
	"POST /pages/{pageId}/public-mutations unpublish_site": func([]byte) personAppWebSays { return personAppWebCloses },
}

// personAppServiceAsks asks an app's person before a request its service
// says is asked about goes to the service's handler (serveService): in the
// service's own words (Service.AppQuestion), or by the request itself where
// it gives none: yes says they said yes to it, answered that the request was
// answered instead of going on.
func personAppServiceAsks(event *core.RequestEvent, service Service, identity account.Identity) (yes, answered bool, err error) {
	if service.Apps == nil || service.Apps(event.Request) != account.AppAsks {
		return false, false, nil
	}
	body, err := readUserKeyBody(event.Request)
	if err != nil {
		return false, true, refuseUserKeyUnchecked(event, err)
	}
	question, answered, err := serviceQuestion(event, service, identity, body)
	if answered || err != nil {
		return false, answered, err
	}
	if question == nil {
		return false, false, nil
	}
	answered, err = askPersonApp(event, *question)
	return !answered, answered, err
}

// personAppServiceLines are the services as their person calls them.
var personAppServiceLines = map[string]meant.Line{"pages": meant.ServicePages, "messenger": meant.ServiceMessenger, "drive": meant.ServiceDrive,
	"office": meant.ServiceOffice}

// personAppPlainQuestion is the question for a request whose service gives
// no words of its own: the request as it is sent.
func personAppPlainQuestion(service Service, request *http.Request, body []byte, language string) account.AppQuestion {
	called := meant.Name(firstNonempty(service.Title, service.Name))
	if line, known := personAppServiceLines[service.Name]; known {
		called = meant.Said(line)
	}
	lines := []meant.Line{meant.Plain(personAppDetail(request.Method + " " + request.URL.RequestURI()))}
	if len(body) > 0 {
		lines = append(lines, meant.Plain(personAppDetail(mcpActionHideSecrets(string(body)))))
	}
	question := account.AppQuestion{}
	question.Say(language, meant.Request(called), lines, nil)
	return question
}

// personAppDetail is a line of a question no longer than one reads.
func personAppDetail(text string) string {
	const most = 500
	return meant.OneLine(text, most)
}

// withPersonAppAsking carries what an app's person said yes to, and takes
// the question a request has to ask.
func withPersonAppAsking(ctx context.Context, yes string) (context.Context, *personAppAsking) {
	asking := &personAppAsking{yes: yes}
	return context.WithValue(ctx, personAppAskingKey{}, asking), asking
}
