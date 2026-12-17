package app

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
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

// personAppPageQuestion is the question for a change in the pages, in the
// words an agent's is asked in (describeMCPAction), and what more it opens.
func personAppPageQuestion(app core.App, current func(path string) map[string]any, personID, operation, kind, preview string,
	more func(language string) []string) account.AppQuestion {
	language := personAppLanguage(app, personID)
	words := describeMCPAction(app, current, personID, operation, preview, language)
	question := account.AppQuestion{Does: mcpActionLine(words), Final: words.Final, Language: language}
	_, body := mcpActionRequestParts(preview)
	for _, change := range words.Changes {
		line := change.Field + ": " + change.After
		if change.Before != "" {
			line = change.Field + ": " + change.Before + " → " + change.After
		}
		named := slices.ContainsFunc(words.Targets, func(target mcpActionTarget) bool { return target.Name == change.After })
		switch {
		// A title sent as it is says nothing the name above didn't.
		case change.Before == "" && named:
		// A field with no name of its own reads as code.
		case strings.Contains(string(body), `"`+change.Field+`"`):
			question.Sent = append(question.Sent, line)
		default:
			question.Details = append(question.Details, line)
		}
	}
	if web, found := personAppWebSharing[operation+" "+mcpActionBodyAction(body)]; found {
		says := web(body)
		words.Action = says.does.in(language)
		on := mcpActionFieldNames["enabled"].in(language) + ": "
		question.Details = slices.DeleteFunc(question.Details, func(line string) bool { return strings.HasPrefix(line, on) })
		question.Does, question.Details = mcpActionLine(words), append(question.Details, says.seen.in(language))
	}
	if more != nil {
		question.Details = append(question.Details, more(language)...)
	}
	if kind == "" {
		kind = personAppAskedKind[operation]
	}
	question.Effect = mcpActionDoesSaid(operation, kind, body, words.Final, language)
	return question
}

// personAppWebSays is a change of a page's sharing on the web as its person
// is asked about it: what it does, and who comes to see the page.
type personAppWebSays struct{ does, seen mcpWords }

var (
	personAppWebOpens = personAppWebSays{does: mcpWords{"웹에 공개", "Share to web"},
		seen: mcpWords{"링크가 있는 누구나 이 페이지와 하위 페이지를 볼 수 있게 됩니다.", "Anyone with the link can then view this page and the pages under it."}}
	personAppWebCloses = personAppWebSays{does: mcpWords{"웹 공개 끄기", "Stop sharing to web"},
		seen: mcpWords{"웹 링크로 보던 사람은 더 볼 수 없게 됩니다.", "People who viewed it by its web link no longer can."}}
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

var personAppPlainDoes = mcpWords{"%s에서 이 요청을 합니다", "Make this request in %s"}

// personAppPlainQuestion is the question for a request whose service gives
// no words of its own: the request as it is sent.
func personAppPlainQuestion(service Service, request *http.Request, body []byte, language string) account.AppQuestion {
	question := account.AppQuestion{Does: fmt.Sprintf(personAppPlainDoes.in(language), firstNonempty(service.Title, service.Name)),
		Details: []string{request.Method + " " + request.URL.RequestURI()}}
	if len(body) > 0 {
		question.Details = append(question.Details, personAppDetail(mcpActionHideSecrets(string(body))))
	}
	return question
}

// personAppDetail is a line of a question no longer than one reads.
func personAppDetail(text string) string {
	const most = 500
	if runes := []rune(text); len(runes) > most {
		return string(runes[:most]) + "…"
	}
	return text
}

// withPersonAppAsking carries what an app's person said yes to, and takes
// the question a request has to ask.
func withPersonAppAsking(ctx context.Context, yes string) (context.Context, *personAppAsking) {
	asking := &personAppAsking{yes: yes}
	return context.WithValue(ctx, personAppAskingKey{}, asking), asking
}
