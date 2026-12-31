package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A request an installed app of the platform makes as a person who let it
// (person_apps.go) goes through the server's own router under their
// connection, as their agent's leafen_call does: authenticateUserKey judges
// it by the same rules — its grade, their organizations' key policy, what
// no key and what no app does — on the pages' API and on a service's routes
// alike. A service says besides which of its requests are an app's to make
// (Service.Apps); one that says nothing takes none.

// errorCodeServiceAnswerTooLarge answers an app's call whose answer is past
// what one made inside the server takes (serviceInnerAnswerMost).
const errorCodeServiceAnswerTooLarge = "LEAFEN_SERVICE_ANSWER_TOO_LARGE"

// personAppPluginPaths are the page plugins' own routes, which act with a
// plugin's own rights.
var personAppPluginPaths = regexp.MustCompile(`^/(apps|installed-apps|app-guests|app-catalog|app-availability)(/|$)`)

// personAppServiceRule holds a platform app's request on a service's route
// to what the service says of it: rule, no longer the person's alone, where
// it is an app's to make, else why it isn't.
func personAppServiceRule(service Service, request *http.Request, rule userKeyRule) (userKeyRule, string) {
	said := account.AppClosed
	if service.Apps != nil {
		said = service.Apps(request)
	}
	switch said {
	// What is asked about is asked as it comes to the service, once the key's
	// own checks let it (personAppServiceAsks).
	case account.AppOpen, account.AppAsks:
		rule.own = false
		return rule, ""
	}
	return rule, "An app can’t do this; it’s its person’s own."
}

// appServiceAt names the service that takes apps' requests at a path, the pages' own API or a mounted one, "" for none.
func appServiceAt(path string) string {
	service, mounted := serviceOfRoute(path)
	switch {
	case mounted && service.Apps != nil:
		return service.Name
	case !mounted && (path == apiRoot || strings.HasPrefix(path, apiRoot+"/")):
		return account.AppPages
	}
	return ""
}

// callForPersonApp makes an app's request as the person it is made for.
func callForPersonApp(ctx context.Context, app core.App, call account.AppCall) (account.AppAnswer, error) {
	address, err := url.ParseRequestURI(call.Target)
	if err != nil || address.Host != "" || !account.PlainPath(address) {
		return account.AppAnswer{}, account.ErrAppNoService
	}
	service, mounted := serviceOfRoute(address.Path)
	name := appServiceAt(address.Path)
	if name == "" || mounted && !serviceAnswers(ctx, service) {
		return account.AppAnswer{}, account.ErrAppNoService
	}
	key, err := personAppCallKey(ctx, app, call, name)
	if err != nil {
		return account.AppAnswer{}, err
	}
	return servePersonAppRequest(ctx, app, key, service, mounted, call)
}

// personAppCallKey is the key an app's request to a service goes under as
// its person: their connection for the app, at what they let it do there
// and no more than the key the request is made for.
func personAppCallKey(ctx context.Context, app core.App, call account.AppCall, service string) (userKeyAuthority, error) {
	id, access, found, err := personAppConnection(ctx, app, call.App.ID, call.Person.UserID)
	if err != nil {
		return userKeyAuthority{}, err
	}
	scope := personAppScope(access[service])
	if !found || scope == userKeyScopeClosed {
		return userKeyAuthority{}, account.ErrAppNotAllowed
	}
	key, held, err := personAppKey(app, id, call.Person.UserID)
	if err != nil {
		return userKeyAuthority{}, err
	}
	if !held {
		return userKeyAuthority{}, account.ErrAppNoWay
	}
	// What a key does through an app is held to the key's own grade.
	if call.Person.Grade != "" {
		through, _ := parseUserKeyScope(string(call.Person.Grade))
		scope = min(scope, through)
	}
	key.AppInstallID, key.Name, key.Scope = call.App.ID, call.App.Name, scope
	return key, nil
}

// personAppCallHeaders are the headers of an app's request that go on with
// it: what it sends and wants, never who or where it says it is from.
var personAppCallHeaders = []string{"Accept", "Accept-Language", "Content-Range", "Content-Type", "If-Match", "If-None-Match", "Range",
	"X-Upload-Content-Length", "X-Upload-Content-Type"}

// servePersonAppRequest runs the request through the server's router and
// keeps its answer, up to serviceInnerAnswerMost.
func servePersonAppRequest(ctx context.Context, app core.App, key userKeyAuthority, service Service, mounted bool, call account.AppCall) (account.AppAnswer, error) {
	routes, _, err := nativeOperationRuntime()
	if err != nil {
		return account.AppAnswer{}, err
	}
	// The request carries the key's authority and the caller's end, whose agent
	// it is made for, and arrives where the one it is made for did; nothing else
	// of it.
	if call.For != nil {
		if agent := pageHistoryConnectionName(app, call.For.Context()).agent; agent != "" {
			key.actsFor = madeWay{Agent: agent, Owner: key.OwnerID, Kind: madeWayApp}
		}
	}
	base, stop := context.WithCancel(withServerInnerRequest(context.WithValue(context.Background(), userKeyInternalContextKey{}, key)))
	defer stop()
	defer context.AfterFunc(ctx, stop)()
	if call.For != nil {
		base = withRequestOrigins(base, call.For)
	}
	base, asking := withPersonAppAsking(base, call.Yes)
	request, err := newInnerRequest(base, call.Method, call.Target, call.Body)
	if err != nil {
		return account.AppAnswer{}, err
	}
	request.RemoteAddr = "127.0.0.1:0"
	for _, name := range personAppCallHeaders {
		if values := call.Header.Values(name); len(values) > 0 {
			request.Header[name] = values
		}
	}
	answer := &serviceInnerAnswer{header: http.Header{}, stop: stop}
	routes.ServeHTTP(answer, request)
	if answer.tooLarge {
		return personAppAnswerTooLarge(service, mounted), nil
	}
	if err := ctx.Err(); err != nil {
		return account.AppAnswer{}, err
	}
	if answer.status == 0 {
		answer.status = http.StatusOK
	}
	return account.AppAnswer{Status: answer.status, Header: answer.header, Body: answer.body.Bytes(), Asks: asking.question}, nil
}

// personAppAnswerTooLarge is the server's answer in place of one longer
// than serviceInnerAnswerMost, in the form of the API it was asked of.
func personAppAnswerTooLarge(service Service, mounted bool) account.AppAnswer {
	const said = "The answer is larger than 1 MiB, the most one call takes: ask for less at a time — a smaller page (pageSize), " +
		"fewer fields, or a part of a file (a Range header)."
	answer := &serviceInnerAnswer{header: http.Header{}, stop: func() {}}
	if mounted {
		refuseServiceRequest(answer, service, http.StatusRequestEntityTooLarge, errorCodeServiceAnswerTooLarge, said)
	} else {
		answer.header.Set("Content-Type", "application/json; charset=utf-8")
		answer.WriteHeader(http.StatusRequestEntityTooLarge)
		body, _ := json.Marshal(map[string]any{"error": map[string]string{"code": errorCodeServiceAnswerTooLarge, "message": said}})
		_, _ = answer.Write(body)
	}
	return account.AppAnswer{Status: answer.status, Header: answer.header, Body: answer.body.Bytes()}
}
