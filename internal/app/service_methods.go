package app

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"leafen.org/leafen/internal/datafiles"
)

// A service may take methods besides the ones every service's routes answer
// (serviceMethods): a WebDAV disk takes PROPFIND, PROPPATCH, MKCOL, COPY,
// MOVE, LOCK and UNLOCK, and a client asks OPTIONS first, reading the DAV
// header of the service's answer before anything else. Elsewhere the server's
// CORS answers every OPTIONS itself, as a browser's preflight, and the
// request never reaches a service; on the routes of a service that takes
// methods of its own, a browser's preflight — an OPTIONS naming the method it
// asks for, Access-Control-Request-Method — is still answered so, and any
// other OPTIONS goes on to the service, past the same checks as its other
// requests; while the service is off every one is answered so, as anywhere.
//
// A request to a service reads by a method HTTP and WebDAV hold safe — GET,
// HEAD and OPTIONS; WebDAV's PROPFIND, which reads a folder's listing or a
// file's properties, and REPORT and SEARCH, which read what a calendar, an
// address book or a search asks — and may change what the service keeps by
// any other (PUT, MKCOL, MOVE, LOCK …), the one rule every guard that tells a
// read from a change asks (requestReads): a file program walking a folder is
// counted as reading it, and reads it at a server that takes no changes of
// its own — at an app's endpoint too, by the same methods. A service whose
// calls change or not whatever their method says so itself
// (Service.Changes): an API that takes every call by GET as by
// POST, as the messenger's does, is refused the calls that write at such a
// server, whichever way they come, and reads there with the rest — but at a
// server whose data moved, where a read made with a key or an app password, a
// program's, is refused as well (readTakenForData). A key that only reads is
// refused them too, at every server (service_key_grade.go). The refusal is in
// the service's own error form (datafiles.Refuse), as its client reads one.

// serviceReadMethods are the methods a service's request reads by, and a
// request to an app's endpoint.
var serviceReadMethods = []string{http.MethodGet, http.MethodHead, http.MethodOptions, "PROPFIND", "REPORT", "SEARCH"}

// serviceOfRoute is the mounted service a path is under.
func serviceOfRoute(path string) (Service, bool) {
	for _, service := range servicesOn() {
		if strings.HasPrefix(path, service.Prefix) {
			return service, true
		}
	}
	return Service{}, false
}

// serviceRequestReads is whether a request to a service's route reads.
func serviceRequestReads(service Service, request *http.Request) bool {
	if service.Changes != nil {
		return !service.Changes(request)
	}
	return slices.Contains(serviceReadMethods, request.Method)
}

// refuseServiceRequest answers a request to a service's route the server
// refuses before the service's handler sees it — a change at a server that
// takes none of its own, one whose key or app's token is refused, one past
// the request limit, one while the server stops or its memory is near its
// limit (refusal_own_form.go) — with its status and the sentence that says
// why, in the form the service's API answers its errors in, its code in that
// API's lower-case words (LEAFEN_SERVER_STANDBY as server_standby).
func refuseServiceRequest(response http.ResponseWriter, service Service, status int, code, message string) {
	datafiles.Refuse(service.Name, response, status, strings.ToLower(strings.TrimPrefix(code, "LEAFEN_")), message)
}

// serviceMethodName is a method's name: capital letters, with dashes or
// underscores between them.
var serviceMethodName = regexp.MustCompile(`^[A-Z]+([-_][A-Z]+)*$`)

// checkServiceMethods refuses, as a service is mounted, a method that is no
// method's name or one its routes already take.
func checkServiceMethods(service Service) {
	for index, method := range service.Methods {
		if !serviceMethodName.MatchString(method) || method == "HEAD" || slices.Contains(serviceMethods, method) ||
			slices.Contains(service.Methods[:index], method) {
			panic(fmt.Sprintf("leafen: service %q can't take the method %q: it names one besides %v, once", service.Name, method, serviceMethods))
		}
	}
}

// serviceOptionsCORS stands in for the server's CORS on the OPTIONS route of
// a service that takes methods of its own: a browser's preflight it answers
// as that CORS does everywhere — but on a path the service opened to anyone,
// whose preflight the service answers — and any other OPTIONS it lets on.
func serviceOptionsCORS(routes *router.Router[*core.RequestEvent], service Service) *hook.Handler[*core.RequestEvent] {
	var cors *hook.Handler[*core.RequestEvent]
	for _, middleware := range routes.Middlewares {
		if middleware.Id == apis.DefaultCorsMiddlewareId {
			cors = middleware
		}
	}
	return &hook.Handler[*core.RequestEvent]{
		Id: "leafenServiceOptions", Priority: apis.DefaultCorsMiddlewarePriority,
		Func: func(event *core.RequestEvent) error {
			if cors == nil || ServiceOn(service.Name) && (event.Request.Header.Get("Access-Control-Request-Method") == "" ||
				service.OpenToAnyone != nil && service.OpenToAnyone(event.Request)) {
				return event.Next()
			}
			return cors.Func(event)
		},
	}
}
