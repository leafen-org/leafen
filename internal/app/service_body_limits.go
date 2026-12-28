package app

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// A service may let a few of its routes take a request larger than the
// server's default size (32 MiB), which its other routes keep, as every
// route of the documents does: an office editor saves a document's whole
// content in one request, as WOPI's PutFile has it, and a document full of
// pictures runs to a few hundred megabytes. Such a route's body reaches the
// service as it arrives, read once: the server keeps no copy of it, neither
// in memory nor in its temporary folder, which the router's copy of a body
// otherwise uses past its first 16 MiB — a second file of the body's size,
// on the data disk where the temporary folder is in the data folder, written
// past the disk's floor. What the service writes from the body meets the
// floor as any of its writes does (its stored files' Room). A body longer
// than the route's limit is refused (413) before any of it is read when its
// length says so, and in place of what the service answered when it passed
// the limit as the service read it (request_body_overrun.go), as on every
// route (request_body_limit.go); one sent while the data disk is already
// under its floor is refused (507) before any of it is read, as nothing of
// it could be kept, both in the service's own error form (refuseInOwnForm).

// BodyLimit is the most a request to one of a service's routes may hold.
type BodyLimit struct {
	// Route is a method and a path under the service's prefix, as an
	// http.ServeMux pattern names them:
	// "POST /office/wopi/files/{fileId}/contents".
	Route string
	// Bytes is the most its body may hold.
	Bytes int64
}

// checkServiceBodyLimits refuses a limit that names no method a service
// answers, a path outside the service's prefix, no size or a route named
// twice.
func checkServiceBodyLimits(service Service) {
	named := map[string]bool{}
	for _, limit := range service.BodyLimits {
		method, path, ok := strings.Cut(limit.Route, " ")
		if !ok || !slices.Contains(serviceMethods, method) && !slices.Contains(service.Methods, method) ||
			!strings.HasPrefix(path, service.Prefix) || path == service.Prefix {
			panic(fmt.Sprintf("leafen: service %q can't limit the body of %q: a limit names a method and a path under %q",
				service.Name, limit.Route, service.Prefix))
		}
		if limit.Bytes <= 0 {
			panic(fmt.Sprintf("leafen: service %q gives %q no limit", service.Name, limit.Route))
		}
		if named[limit.Route] {
			panic(fmt.Sprintf("leafen: service %q limits %q twice", service.Name, limit.Route))
		}
		named[limit.Route] = true
	}
}

// registerServiceBodyLimits mounts a service's routes of a larger body,
// each more particular than the prefix's own route, so the server's router
// chooses it for a request it matches.
func registerServiceBodyLimits(event *core.ServeEvent, service Service) {
	for _, limit := range service.BodyLimits {
		method, path, _ := strings.Cut(limit.Route, " ")
		door := serviceDoor(service, func(routes http.Handler) func(*core.RequestEvent) error {
			return serveServiceBody(service, routes, limit.Bytes)
		})
		event.Router.Route(method, path, door).Unbind(apis.DefaultBodyLimitMiddlewareId)
	}
}

// serveServiceBody runs a service's handler on a request whose body may
// hold as many as most bytes, handed over as it arrives.
func serveServiceBody(service Service, handler http.Handler, most int64) func(*core.RequestEvent) error {
	serve := serveService(service, handler)
	refuse := func(event *core.RequestEvent) error { return refuseRequestTooLarge(event, most) }
	return func(event *core.RequestEvent) error {
		request := event.Request
		if request.ContentLength > most {
			return refuse(event)
		}
		if request.ContentLength != 0 {
			if err := requireStoredFilesDiskRoom(event.App, 0); err != nil {
				serverDiskRetryAfter(event, err)
				return refuseInOwnForm(event, serverRefusal{status: http.StatusInsufficientStorage, code: errorCodeServerDiskLow,
					message: serverDiskRefusalMessage(event, err), stage: "disk-floor", cause: err, position: diagnosticSourcePosition(0)})
			}
		}
		// The router reads the body through a copy it keeps for reading it
		// again; nothing has read it yet, and the service reads it once.
		if copied, ok := request.Body.(*router.RereadableReadCloser); ok {
			request.Body = copied.ReadCloser
		}
		return answerBodyOverrun(event, most, refuse, func(event *core.RequestEvent) error {
			if request.Body != nil {
				request.Body = http.MaxBytesReader(event.Response, request.Body, most)
			}
			return serve(event)
		})
	}
}
