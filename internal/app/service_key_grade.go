package app

import (
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// What a connection's key may do on a service's routes goes by the grade it
// has on the documents': a key that only reads changes nothing, there as
// here (user_key_read_scope.go). A request that may change what the service
// keeps needs a key that may change content, and which requests those are is
// the one judgement a server that takes no changes of its own refuses them
// by (serviceRequestReads): by their method, or as the service says where
// its methods don't (Service.Changes). The server asks it before the
// service's handler, of a request from outside and of one leafen_call or a
// service's tool makes inside the server alike. What a change needs beyond
// that — its administrators' alone, say — is the service's to decide, by
// its person and, where it likes, by the key's grade (account.Identity's
// Grade). An app password is no key: its person makes it for a program that
// works there as they do, and it changes what they may.

// serviceKeyRule is what a key meets on a service's route: the person's own
// across all their workspaces, as the documents' routes that are, a key that
// may change content for a request that may change anything, and one every
// organization it reaches takes (service_key_policy.go).
func serviceKeyRule(service Service, request *http.Request) userKeyRule {
	scope := userKeyScopeContent
	if serviceRequestReads(service, request) {
		scope = userKeyScopeRead
	}
	return userKeyRule{methods: request.Method, scope: scope, place: userKeyPlacePerson, path: request.URL.Path}.inService()
}

// userKeyRuleOfCall is the rule a key's call meets (authenticateUserKey): a
// service's on its routes, the documents' API's own rule elsewhere, false
// where it names none.
func userKeyRuleOfCall(request *http.Request) (userKeyRule, bool) {
	if service, mounted := serviceOfRoute(request.URL.Path); mounted {
		return serviceKeyRule(service, request), true
	}
	return userKeyRuleFor(request.Method, strings.TrimPrefix(request.URL.Path, apiRoot))
}

// serviceKeyGrade is a key's grade as a service reads it: what the key may
// do now, held to what its organizations allow keys.
func serviceKeyGrade(key userKeyAuthority) account.Grade {
	return account.Grade(userKeyScopeNames[key.grade])
}

// refuseUserKey refuses a call made with a connection's key or an app's
// token, whatever the reason — it has ended or never was, its grade, its
// workspaces, its organization's policy or login rule or the app's scopes
// don't reach what it asks: on a service's route in the service's own error
// form, where the reason is read by a client that knows only that service's
// API, elsewhere in Leafen's. Every refusal of authenticateUserKey that a
// service's route can meet goes through it.
func refuseUserKey(event *core.RequestEvent, status int, code, message string) error {
	return refuseInOwnForm(event, serverRefusal{status: status, code: code, message: message,
		position: diagnosticSourcePosition(1)})
}

// refuseUserKeyUnchecked answers such a call when reading the key failed:
// 500, or busy where the database stayed busy, in the same form.
func refuseUserKeyUnchecked(event *core.RequestEvent, cause error) error {
	return refuseInOwnForm(event, serverRefusal{status: http.StatusInternalServerError, code: errorCodeUserKeyFailed,
		message: "Couldn’t check the key.", cause: cause, position: diagnosticSourcePosition(1)})
}

// ChangesBesides is a service's Changes where a request changes by its
// method, besides these routes, which only read though they are sent as a
// POST: what they ask doesn't fit an address, or they answer an address to
// read at. They are written as net/http's ServeMux reads them, "POST
// /drive/activity/v2/activity:query".
func ChangesBesides(reads ...string) func(*http.Request) bool {
	routes := http.NewServeMux()
	for _, route := range reads {
		routes.HandleFunc(route, func(http.ResponseWriter, *http.Request) {})
	}
	return func(request *http.Request) bool {
		if slices.Contains(serviceReadMethods, request.Method) {
			return false
		}
		_, route := routes.Handler(request)
		return route == ""
	}
}
