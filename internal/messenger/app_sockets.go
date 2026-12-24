package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// Socket Mode: an app opens a connection to the messenger with a token of
// its own (apps.connections.open) and is told everything over it, each thing
// in an envelope it answers by the envelope's ID — how a bot with no
// address on the internet, inside a company's network, works as any other.

const (
	// socketTicketLife is how long an address apps.connections.open gives
	// waits to be used.
	socketTicketLife = time.Minute
	// mostSockets is how many connections an app has at once.
	mostSockets = 10
	// socketPing is how often a connection is pinged: an app's own library
	// takes one it hasn't heard from in thirty seconds for a broken one.
	// socketQuiet is how long one that answers nothing is kept.
	socketPing    = 10 * time.Second
	socketQuiet   = 90 * time.Second
	socketReads   = 1 << 20
	socketWriting = 10 * time.Second
)

type socketTicket struct {
	app     string
	expires time.Time
}

type appSocket struct {
	conn *websocket.Conn
	// writing keeps one write at a time.
	writing sync.Mutex
	mu      sync.Mutex
	waiting map[string]chan json.RawMessage
}

// appsConnectionsOpen gives an app the address of its own connection.
func (w *web) appsConnectionsOpen(api *slackapi.API) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		as, ok := call.As.(appCaller)
		if !ok {
			return nil, slackapi.Refuse("not_allowed_token_type")
		}
		app, err := as.data.AppByID(ctx, as.app)
		if err != nil {
			return nil, err
		}
		if !app.Socket || app.Deleted {
			return nil, slackapi.Refuse("forbidden_team")
		}
		origin, err := api.Origin(call)
		if err != nil {
			return nil, err
		}
		ticket, now := newSecret("", 24), w.now()
		w.apps.mu.Lock()
		for key, old := range w.apps.tickets {
			if now.After(old.expires) {
				delete(w.apps.tickets, key)
			}
		}
		w.apps.tickets[ticket] = socketTicket{app: as.app, expires: now.Add(socketTicketLife)}
		w.apps.mu.Unlock()
		return slackapi.Answer(connectionsOpenAnswer{URL: socketOrigin(origin) + Prefix + "socket?ticket=" + ticket + "&app_id=" + as.app}), nil
	}
}

// ServeHTTP opens an app's connection.
func (apps *apps) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	ticket := request.URL.Query().Get("ticket")
	apps.mu.Lock()
	used, ok := apps.tickets[ticket]
	delete(apps.tickets, ticket)
	open := len(apps.sockets[used.app])
	apps.mu.Unlock()
	if !ok || apps.web.now().After(used.expires) {
		http.Error(response, "invalid_auth", http.StatusUnauthorized)
		return
	}
	if open >= mostSockets {
		http.Error(response, "too_many_websockets", http.StatusTooManyRequests)
		return
	}
	upgrader := websocket.Upgrader{ReadBufferSize: 4096, WriteBufferSize: 4096}
	conn, err := upgrader.Upgrade(response, request, nil)
	if err != nil {
		return
	}
	socket := &appSocket{conn: conn, waiting: map[string]chan json.RawMessage{}}
	apps.mu.Lock()
	apps.sockets[used.app] = append(apps.sockets[used.app], socket)
	count := len(apps.sockets[used.app])
	apps.mu.Unlock()
	defer func() {
		apps.mu.Lock()
		apps.sockets[used.app] = slices.DeleteFunc(apps.sockets[used.app], func(one *appSocket) bool { return one == socket })
		apps.mu.Unlock()
		socket.end()
	}()
	if socket.write(map[string]any{"type": "hello", "num_connections": count, "connection_info": map[string]any{"app_id": used.app},
		"debug_info": map[string]any{"host": "leafen", "approximate_connection_time": 18060}}) != nil {
		return
	}
	select {
	case apps.wake <- struct{}{}:
	default:
	}
	gone := make(chan struct{})
	defer close(gone)
	guard.Go("app socket pinged", func() {
		ping := time.NewTicker(socketPing)
		defer ping.Stop()
		for {
			select {
			case <-gone:
				return
			case <-ping.C:
				if conn.WriteControl(websocket.PingMessage, []byte("Ping from leafen"), time.Now().Add(socketWriting)) != nil {
					return
				}
			}
		}
	})
	conn.SetReadLimit(socketReads)
	_ = conn.SetReadDeadline(time.Now().Add(socketQuiet))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(socketQuiet)) })
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(socketQuiet))
		var answer struct {
			Envelope string          `json:"envelope_id"`
			Payload  json.RawMessage `json:"payload"`
		}
		if json.Unmarshal(data, &answer) == nil && answer.Envelope != "" {
			socket.answered(answer.Envelope, answer.Payload)
		}
	}
}

func (socket *appSocket) write(message any) error {
	socket.writing.Lock()
	defer socket.writing.Unlock()
	_ = socket.conn.SetWriteDeadline(time.Now().Add(socketWriting))
	return socket.conn.WriteJSON(message)
}

func (socket *appSocket) answered(envelope string, payload json.RawMessage) {
	socket.mu.Lock()
	waiting, ok := socket.waiting[envelope]
	delete(socket.waiting, envelope)
	socket.mu.Unlock()
	if ok {
		waiting <- payload
	}
}

// end lets go of a connection and whoever waits for its answers.
func (socket *appSocket) end() {
	_ = socket.conn.Close()
	socket.mu.Lock()
	defer socket.mu.Unlock()
	for envelope, waiting := range socket.waiting {
		delete(socket.waiting, envelope)
		close(waiting)
	}
}

var (
	errNoSocket  = errors.New("messenger: the app has no connection open")
	errNotAnswer = errors.New("messenger: the app didn't answer")
)

// ask tells an app something over one of its connections and waits for its
// answer, as long as an app has to give one.
func (apps *apps) ask(ctx context.Context, app string, envelope map[string]any) (json.RawMessage, error) {
	apps.mu.Lock()
	open := slices.Clone(apps.sockets[app])
	apps.mu.Unlock()
	if len(open) == 0 {
		return nil, errNoSocket
	}
	// Spread over the connections, so none of them hears it all.
	socket := open[int(apps.web.now().UnixNano())%len(open)]
	id := newSecret("", 16)
	envelope["envelope_id"] = id
	waiting := make(chan json.RawMessage, 1)
	socket.mu.Lock()
	socket.waiting[id] = waiting
	socket.mu.Unlock()
	if err := socket.write(envelope); err != nil {
		socket.end()
		return nil, err
	}
	over := time.NewTimer(appWait)
	defer over.Stop()
	select {
	case answer, ok := <-waiting:
		if !ok {
			return nil, errNotAnswer
		}
		return answer, nil
	case <-over.C:
	case <-ctx.Done():
	}
	socket.mu.Lock()
	delete(socket.waiting, id)
	socket.mu.Unlock()
	return nil, errNotAnswer
}

// dropSockets ends an app's connections, saying why: it is gone or told at its
// address from now on (link_disabled), or is to open them anew
// (refresh_requested).
func (apps *apps) dropSockets(app, why string) {
	apps.mu.Lock()
	open := slices.Clone(apps.sockets[app])
	apps.mu.Unlock()
	for _, socket := range open {
		_ = socket.write(map[string]any{"type": "disconnect", "reason": why})
		socket.end()
	}
}
