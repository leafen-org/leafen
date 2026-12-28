package app

import (
	"context"
	"net/http"
)

// A request of a service's may hold others: a batch of its API's calls.
// What the server asks of a request — who sent it, whether a key may make
// it, whether this server takes changes now, what its sender may still ask
// in this minute, whether a person is asked first — it asks by the
// request's own method and path, so a call inside another would go by what
// the whole is. ServeCallWithin has the server ask it of the call itself.

// callWithinHeaders are what a call says of itself. The rest — who sends it,
// from where, reached at which address — is what the request it came in has:
// said by the call, it would be believed of no proxy.
var callWithinHeaders = []string{"Accept", "Accept-Language", "Content-Type", "If-Match", "If-Modified-Since", "If-None-Match",
	"If-Unmodified-Since", "Range", userKeyConfirmationHeader}

// callWithinDropped are the headers of the whole that are about its own body
// and its own answer.
var callWithinDropped = []string{"Accept", "Accept-Encoding", "Connection", "Content-Encoding", "Content-Length", "Content-Type",
	"If-Match", "If-Modified-Since", "If-None-Match", "If-Unmodified-Since", "Range", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
	userKeyConfirmationHeader}

// ServeCallWithin answers call, one a service found inside the request
// whole, as if it had come alone: by the server's own router, with the
// sign-in or the key whole came with and from where it came, through all
// the server asks of a request before the service's handler. A call is to a
// route of the service's that whole reached.
func ServeCallWithin(whole, call *http.Request, answer http.ResponseWriter) {
	of, _ := serviceOfRoute(whole.URL.Path)
	to, mounted := serviceOfRoute(call.URL.Path)
	if !mounted || to.Name != of.Name || whole.URL.Path == call.URL.Path {
		refuseServiceRequest(answer, of, http.StatusBadRequest, errorCodeAPIRouteNotFound, "A call inside another is to a route of the same API.")
		return
	}
	routes, _, err := nativeOperationRuntime()
	if err != nil {
		refuseServiceRequest(answer, of, http.StatusServiceUnavailable, errorCodeServerBusy, serverBusyMessage)
		return
	}
	serveCallAlone(routes, whole, call, answer)
}

// serveCallAlone answers call, one the request whole holds, as if it had come
// alone (ServeCallWithin; a page's change in its turn, content_graph_route_turn.go).
func serveCallAlone(routes http.Handler, whole, call *http.Request, answer http.ResponseWriter) {
	// Of the whole's context the call has what says whose it is, where the
	// server itself sent the whole (serveInnerOperation), and its end.
	outer := whole.Context()
	base, cancel := context.WithCancel(withRequestLimitProgram(withInnerRequestArrival(
		withAppRunID(context.Background(), appRunIDOf(outer)), innerRequestArrivalOf(outer)), requestLimitProgramOf(outer)))
	defer cancel()
	defer context.AfterFunc(outer, cancel)()
	if isServerInnerRequest(whole) {
		base = withInnerRequestFrom(withServerInnerRequest(base), innerRequestFromOf(outer))
	}
	if key, inner := outer.Value(userKeyInternalContextKey{}).(userKeyAuthority); inner {
		base = context.WithValue(base, userKeyInternalContextKey{}, key)
	}
	request := call.Clone(base)
	request.Header = whole.Header.Clone()
	for _, name := range callWithinDropped {
		request.Header.Del(name)
	}
	for _, name := range callWithinHeaders {
		if values := call.Header.Values(name); len(values) > 0 {
			request.Header[http.CanonicalHeaderKey(name)] = values
		}
	}
	request.RemoteAddr, request.Host, request.TLS = whole.RemoteAddr, whole.Host, whole.TLS
	request.Proto, request.ProtoMajor, request.ProtoMinor = whole.Proto, whole.ProtoMajor, whole.ProtoMinor
	request.RequestURI = request.URL.RequestURI()
	routes.ServeHTTP(answer, request)
}
