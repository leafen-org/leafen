package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A request the documents make to a service's own routes inside the server,
// as the person a request of theirs is: what the documents do with a service
// (a page's file copied into its reader's drive) goes through the service's
// own API, its checks and its refusals, as a request from its screens would,
// with no byte crossing the network. Each server keeps the handler each of
// its services' paths answers by (registerServiceRoutes), the one its
// requests reach.

// serviceInnerAnswerMost is the longest answer a service may give a request
// made inside the server, which is held in memory whole. A longer one ends
// as a failure (errServiceInnerAnswerTooLarge), never as the part that fit.
const serviceInnerAnswerMost = 1 << 20

// errServiceInnerAnswerTooLarge is a service's answer longer than serviceInnerAnswerMost.
var errServiceInnerAnswerTooLarge = errors.New("the service's answer is larger than 1 MiB")

// serviceRoutesStoreKey names a server's handler for a service's prefix.
func serviceRoutesStoreKey(prefix string) string {
	return "leafenServiceRoutes:" + prefix
}

// keepServiceRoutes keeps the handler a service's prefix answers by on its server.
func keepServiceRoutes(app core.App, prefix string, routes http.Handler) {
	app.Store().Set(serviceRoutesStoreKey(prefix), routes)
}

// keptServiceRoutes is the handler a service's prefix answers by on its
// server, false before it is made.
func keptServiceRoutes(app core.App, prefix string) (http.Handler, bool) {
	routes, kept := app.Store().Get(serviceRoutesStoreKey(prefix)).(http.Handler)
	return routes, kept
}

// serviceInnerAnswer is what a service answered a request made inside the server.
type serviceInnerAnswer struct {
	header http.Header
	status int
	body   bytes.Buffer
	// tooLarge says the answer went past serviceInnerAnswerMost; stop then
	// ends the request's context, as a caller that hung up does.
	tooLarge bool
	stop     context.CancelFunc
}

func (answer *serviceInnerAnswer) Header() http.Header { return answer.header }

func (answer *serviceInnerAnswer) WriteHeader(status int) {
	if answer.status == 0 {
		answer.status = status
	}
}

// Write keeps the answer's bytes; one past serviceInnerAnswerMost fails, and
// every one after it, so a handler sending a file stops there.
func (answer *serviceInnerAnswer) Write(data []byte) (int, error) {
	answer.WriteHeader(http.StatusOK)
	if answer.tooLarge || len(data) > serviceInnerAnswerMost-answer.body.Len() {
		answer.tooLarge = true
		answer.stop()
		return 0, errServiceInnerAnswerTooLarge
	}
	return answer.body.Write(data)
}

// serviceInnerHeaders are the headers of the person's own request a request
// made for it carries: those that say the address the server was reached at
// (publicServerOrigin) and who asked.
var serviceInnerHeaders = []string{"Origin", "Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto",
	"User-Agent", "Accept-Language"}

// serveServiceInside runs a request to a service's route on its server as
// identity, reached at the address outer was, the request it is made for;
// false when no mounted service answers the path there. It ends with ctx:
// what a person asked for and should finish though they leave is given a
// context that outlives their request. An answer past serviceInnerAnswerMost
// is errServiceInnerAnswerTooLarge.
func serveServiceInside(ctx context.Context, app core.App, outer *http.Request, identity account.Identity, method, target string,
	header http.Header, body io.Reader) (*serviceInnerAnswer, bool, error) {
	ctx, stop := context.WithCancel(account.WithAddress(account.NewContext(ctx, identity), requestCameFrom(outer)))
	defer stop()
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, false, err
	}
	// A body of a length not known ahead is read to its end.
	if request.Body != nil && request.Body != http.NoBody && request.ContentLength == 0 {
		request.ContentLength = -1
	}
	service, mounted := serviceOfRoute(request.URL.Path)
	if !mounted || !serviceAnswers(ctx, service) {
		return nil, false, nil
	}
	if !serviceCaughtUp(ctx, app, outer, service.Name) {
		return nil, true, errors.Join(ctx.Err(), errServiceCatchingUp)
	}
	routes, kept := keptServiceRoutes(app, service.Prefix)
	if !kept {
		return nil, false, nil
	}
	request.Host, request.TLS, request.RemoteAddr = outer.Host, outer.TLS, outer.RemoteAddr
	for _, name := range serviceInnerHeaders {
		if values := outer.Header.Values(name); len(values) > 0 {
			request.Header[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
		}
	}
	for name, values := range header {
		request.Header[name] = values
	}
	answer := &serviceInnerAnswer{header: http.Header{}, stop: stop}
	if panicked := serveRecovering(routes, answer, request); panicked != nil {
		app.Logger().Error("a service's handler panicked", "service", service.Name, "path", request.URL.Path, "error", panicked)
		if answer.status == 0 {
			refuseServiceRequest(answer, service, http.StatusInternalServerError, errorCodeRequestFailed, serviceHandlerFailed)
		}
	}
	if answer.tooLarge {
		return nil, true, errServiceInnerAnswerTooLarge
	}
	// One ctx ended may have stopped partway.
	if err := ctx.Err(); err != nil {
		return nil, true, err
	}
	if answer.status == 0 {
		answer.status = http.StatusOK
	}
	return answer, true, nil
}
