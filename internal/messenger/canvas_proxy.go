package messenger

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	gws "github.com/gorilla/websocket"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A canvas a shared channel's host keeps opens on a copy's screen through
// the copy: the screen's connection comes here as any canvas's does, with a
// ticket this server gave, and is passed through, message by message, to
// the host's room, which the copy joined for that person with the host's
// own ticket. The host keeps the document and decides what they may do. A
// canvas of a third server's (federation_tabs.go) is passed on twice: by
// the copy to the host, by the host to that server.

type canvasPass struct {
	me             caller
	host           string
	room, upstream string
	expires        time.Time
}

// passThrough turns the host's answer to canvases.connect into this
// server's: its own address and a ticket for the host's room. The room is
// looked for at the address the host is known by, whatever address its
// answer says.
func (rooms *canvasRooms) passThrough(me caller, host store.RemoteServer, answer map[string]any) (slackapi.Result, error) {
	room, ticket := mcpArg(answer, "room"), mcpArg(answer, "ticket")
	if !store.RemoteIDOK(room) || ticket == "" {
		return nil, slackapi.Refuse("remote_unreachable")
	}
	upstream := socketOrigin(strings.TrimRight(host.Address, "/")) + "/canvases/" + url.PathEscape(room) + "?" + url.Values{"ticket": {ticket}}.Encode()
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	value := base64.RawURLEncoding.EncodeToString(random)
	now := time.Now()
	rooms.mu.Lock()
	for key, old := range rooms.passes {
		if now.After(old.expires) {
			delete(rooms.passes, key)
		}
	}
	rooms.passes[value] = canvasPass{me: me, host: host.ID, room: room, upstream: upstream, expires: now.Add(canvasTicketLife)}
	rooms.mu.Unlock()
	return slackapi.Answer(canvasConnectAnswer{URL: socketOrigin(rooms.web.origin()) + Prefix + "canvases", Room: room, Ticket: value, Access: mcpArg(answer, "access")}), nil
}

// takePass uses up a ticket for a host's room.
func (rooms *canvasRooms) takePass(value, room string) (canvasPass, bool) {
	rooms.mu.Lock()
	defer rooms.mu.Unlock()
	found, ok := rooms.passes[value]
	if ok {
		delete(rooms.passes, value)
	}
	return found, ok && found.room == room && time.Now().Before(found.expires)
}

// sameHost lets in a screen of this server's own pages, or a client that
// names no page.
var passUpgrader = gws.Upgrader{CheckOrigin: func(request *http.Request) bool {
	origin := request.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && strings.EqualFold(parsed.Host, request.Host)
}}

const (
	// passWrites is how long a message has to go over to either side.
	passWrites = 10 * time.Second
	// passAsks is how often each side is asked whether it is there, and
	// passQuiet how long one may say nothing.
	passAsks  = 30 * time.Second
	passQuiet = 75 * time.Second
)

// dialerTo opens connections as far as requests to a server go (clientFor):
// to addresses on the internet, and a server known here on a tailnet.
func (w *web) dialerTo(ctx context.Context, data *store.Store, address string) *gws.Dialer {
	dialer := &gws.Dialer{HandshakeTimeout: passWrites}
	if transport, ok := w.clientFor(ctx, data, address).Transport.(*http.Transport); ok {
		dialer.NetDialContext = transport.DialContext
		// outward: that client's own (newAppClient), which goes by netproxy.ForRequest.
		dialer.Proxy = transport.Proxy
	}
	return dialer
}

// pass joins a screen's connection to the host's room, both ways, until
// either ends — or its person may no longer be here, which is asked as of
// every other connection to a canvas.
func (rooms *canvasRooms) pass(response http.ResponseWriter, request *http.Request, pass canvasPass) {
	// One of another server's people is passed on for that server, which
	// asked for them.
	if pass.me.remote == "" && !rooms.web.live.MayStay(pass.me.account) {
		http.Error(response, "invalid_auth", http.StatusUnauthorized)
		return
	}
	leave := rooms.admit(response, pass.me)
	if leave == nil {
		return
	}
	defer leave()
	known, err := pass.me.data.RemoteServerByID(request.Context(), pass.host)
	if err != nil || !known.Connected() {
		http.Error(response, "canvas_not_found", http.StatusNotFound)
		return
	}
	host, _, err := rooms.web.dialerTo(request.Context(), pass.me.data, known.Address).DialContext(request.Context(), pass.upstream, nil)
	if err != nil {
		http.Error(response, "remote_unreachable", http.StatusBadGateway)
		return
	}
	defer host.Close()
	screen, err := passUpgrader.Upgrade(response, request, nil)
	if err != nil {
		return
	}
	defer screen.Close()
	ctx, end := context.WithCancelCause(request.Context())
	defer end(nil)
	defer rooms.enter(ctx, &canvasSocket{me: pass.me, file: store.File{ID: pass.room}, end: end, host: pass.host})()
	host.SetReadLimit(mostCanvasMessage)
	screen.SetReadLimit(mostCanvasEdit)
	done := make(chan struct{}, 2)
	copyOver := func(from, to *gws.Conn) {
		defer func() { done <- struct{}{} }()
		heard := func(string) error { return from.SetReadDeadline(time.Now().Add(passQuiet)) }
		from.SetPongHandler(heard)
		_ = heard("")
		for {
			kind, message, err := from.ReadMessage()
			if err != nil {
				code, why := gws.CloseNormalClosure, ""
				if closed, ok := err.(*gws.CloseError); ok {
					code, why = closed.Code, closed.Text
				}
				_ = to.WriteControl(gws.CloseMessage, gws.FormatCloseMessage(code, why), time.Now().Add(time.Second))
				return
			}
			_ = heard("")
			if to.SetWriteDeadline(time.Now().Add(passWrites)) != nil || to.WriteMessage(kind, message) != nil {
				return
			}
		}
	}
	guard.Go("canvas passed to its host", func() { copyOver(screen, host) })
	guard.Go("canvas passed from its host", func() { copyOver(host, screen) })
	asks := time.NewTicker(passAsks)
	defer asks.Stop()
	for {
		select {
		case <-done:
			return
		case <-asks.C:
			until := time.Now().Add(passWrites)
			if host.WriteControl(gws.PingMessage, nil, until) != nil || screen.WriteControl(gws.PingMessage, nil, until) != nil {
				return
			}
		case <-ctx.Done():
			code, why := gws.CloseNormalClosure, ""
			if ended := (closed{}); errors.As(context.Cause(ctx), &ended) {
				code, why = ended.CloseCode()
			}
			until := time.Now().Add(time.Second)
			_ = screen.WriteControl(gws.CloseMessage, gws.FormatCloseMessage(code, why), until)
			_ = host.WriteControl(gws.CloseMessage, gws.FormatCloseMessage(gws.CloseNormalClosure, ""), until)
			return
		}
	}
}
