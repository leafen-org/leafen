package app

import (
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"github.com/gorilla/websocket"
)

// A page's live connection opens from the address it is opened at: every
// place that takes one compares the page's origin with the name the request
// came to (socketOriginAllowed, the services' own upgraders). A reverse proxy
// that isn't told to pass that name on, nginx with proxy_pass alone, names the
// server by where the proxy reaches it: each of them refused the server's own
// pages there, by a WebSocket and by plain requests (live_line.go) alike,
// while all else was answered.
//
// So a connection a page of the server's own address opens came to that
// address, whatever the proxy named. A browser says the page's origin and no
// page can write it, and the address is the administrator's, so no other page
// gains by it. Only a WebSocket's opening is taken so.

// registerSocketsAtOwnAddress names such a request by the address it came to,
// before any route reads it.
func registerSocketsAtOwnAddress(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenSocketAtOwnAddress", Priority: apis.DefaultPanicRecoverMiddlewarePriority + 1,
		Func: func(request *core.RequestEvent) error {
			origin := request.Request.Header.Get("Origin")
			if origin != "" && websocket.IsWebSocketUpgrade(request.Request) && sameOrigin(origin) == sameOrigin(configuredPublicOrigin()) {
				if at, err := url.Parse(origin); err == nil && at.Host != "" && !strings.EqualFold(at.Host, request.Request.Host) {
					request.Request.Host = at.Host
				}
			}
			return request.Next()
		},
	})
}
