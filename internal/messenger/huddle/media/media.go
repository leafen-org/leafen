package media

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/livekit/livekit-server/pkg/config"
	"github.com/livekit/livekit-server/pkg/routing"
	"github.com/livekit/livekit-server/pkg/service"
	"github.com/livekit/livekit-server/pkg/telemetry/prometheus"
	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	"github.com/pion/turn/v5"

	"leafen.org/leafen/internal/mediadoor"
	"leafen.org/leafen/internal/messenger/guard"
)

// Server is LiveKit's, inside this one.
type Server struct {
	// OnlyHere says whether this computer alone reaches the server: its
	// media then come and go by this computer's own address, and no port is
	// opened on its network — at which Windows asks whether to let the
	// program through its firewall. Nil for a server others reach.
	OnlyHere func() bool

	mu      sync.Mutex
	started *running
	// asked is when someone was last given a place.
	asked time.Time
	// shut is how long after its last room its door closes, rest how long
	// after LiveKit stops, look how often that is seen.
	shut, rest, look time.Duration
	// failed is why it didn't start, kept so every huddle doesn't wait for
	// it to fail again.
	failed   error
	failedAt time.Time
}

// Stop ends LiveKit's server, if it runs, as the messenger it carries the
// huddles of ends: one started again in the same program starts another.
func (server *Server) Stop() {
	server.mu.Lock()
	run := server.started
	server.started = nil
	server.mu.Unlock()
	if run != nil {
		close(run.over)
		run.stop()
	}
}

type running struct {
	// here says its media are at this computer's own address alone
	// (OnlyHere), and media is the port of UDP they come and go by.
	here  bool
	media int
	// over is closed as it stops before its rest (Stop).
	over        chan struct{}
	key, secret string
	signal      *httputil.ReverseProxy
	rooms       livekit.RoomService
	turnSecret  string
	server      *service.LivekitServer
	// open has its media come by the server's own door, closed no more;
	// end lets the door go for good.
	open, closed, end func()
}

// New is a server that starts with the first huddle.
func New() *Server { return &Server{shut: shuts, rest: rests, look: time.Minute} }

const (
	// shuts is how long after the last room the door its media comes by is
	// open: from then on no connection of the server's is looked at for it.
	shuts = 5 * time.Minute
	// rests is how long LiveKit goes on with no room. Resting it holds some
	// 10 MB and a little of the processor, and beginning anew takes a tenth
	// of a second; but each time it stops it leaves a megabyte behind, which
	// its own message bus never lets go: so it stops for the night, not
	// between two huddles of a day.
	rests = 3 * time.Hour
)

func random() string {
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// free is a port nobody listens at now, of TCP, or of UDP on every address
// of this computer's, or its own alone (here).
func free(network string, here bool) (int, error) {
	if network == "udp" {
		every := "0.0.0.0:0"
		if here {
			every = "127.0.0.1:0"
		}
		conn, err := net.ListenPacket("udp4", every)
		if err != nil {
			return 0, err
		}
		defer conn.Close()
		return conn.LocalAddr().(*net.UDPAddr).Port, nil
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

// again is how long after it failed to start it is tried once more.
const again = time.Minute

// Ready starts LiveKit's server when it isn't, before someone is let into a
// huddle: its first start may take longer than the huddle waits for them.
func (server *Server) Ready() { _, _ = server.ready() }

// ready starts LiveKit's server when it isn't; anew, once no huddle goes on,
// where others reach the server since it started for this computer alone.
func (server *Server) ready() (*running, error) {
	here := server.OnlyHere != nil && server.OnlyHere()
	server.mu.Lock()
	defer server.mu.Unlock()
	server.asked = time.Now()
	if run := server.started; run != nil && run.here && !here {
		if empty, err := run.empty(); err == nil && empty {
			server.started = nil
			close(run.over)
			run.stop()
		}
	}
	if server.started != nil {
		server.started.open()
		return server.started, nil
	}
	if server.failed != nil && time.Since(server.failedAt) < again {
		return nil, server.failed
	}
	started, err := start(here)
	if err != nil {
		server.failed, server.failedAt = err, time.Now()
		return nil, err
	}
	server.started, server.failed = started, nil
	guard.Go("huddle media watched", func() { server.watch(started) })
	return started, nil
}

// watch closes LiveKit's door and then stops it, once it has had no room for
// a while and nobody was given a place meanwhile.
func (server *Server) watch(run *running) {
	used := time.Now()
	for {
		select {
		case <-run.over:
			return
		case <-time.After(server.look):
		}
		if empty, err := run.empty(); err != nil || !empty {
			used = time.Now()
		}
		server.mu.Lock()
		if server.started != run {
			server.mu.Unlock()
			return
		}
		resting := min(time.Since(used), time.Since(server.asked))
		if resting >= server.shut {
			run.closed()
		}
		rested := resting >= server.rest
		if rested {
			server.started = nil
		}
		server.mu.Unlock()
		if rested {
			run.stop()
			return
		}
	}
}

// empty says whether there is no room.
func (run *running) empty() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	token, err := auth.NewAccessToken(run.key, run.secret).SetVideoGrant(&auth.VideoGrant{RoomList: true}).SetValidFor(time.Minute).ToJWT()
	if err != nil {
		return false, err
	}
	if ctx, err = withWord(ctx, token); err != nil {
		return false, err
	}
	rooms, err := run.rooms.ListRooms(ctx, &livekit.ListRoomsRequest{})
	return err == nil && len(rooms.Rooms) == 0, err
}

// stop ends LiveKit's server and the door to it.
func (run *running) stop() {
	run.end()
	run.server.Stop(true)
}

var countersOnce sync.Once

func start(here bool) (*running, error) {
	port, err := free("tcp", true)
	if err != nil {
		return nil, err
	}
	udp, err := free("udp", here)
	if err != nil {
		return nil, err
	}
	run := &running{here: here, media: udp, key: "leafen", secret: random(), turnSecret: random(), over: make(chan struct{})}
	// Its address is this computer's own, said beside those of its network:
	// told none, it would ask servers on the internet what its address is.
	// It is the IPv6 one, for LiveKit says it of each of its ports of that
	// family too: told 127.0.0.1, it would say that of its port on the
	// network as well, keep whichever came first by chance as it started,
	// and answer nobody who comes by the door, where 127.0.0.1 is reached.
	// Of TCP it opens no port of its own, whose number would be the same in
	// every LiveKit: who can't reach the one for UDP comes by the door.
	addresses := ""
	if here {
		addresses = `ips: { includes: ["127.0.0.1/32", "::1/128"] }`
	}
	conf, err := config.NewConfig(fmt.Sprintf(`
port: %d
bind_addresses: ["127.0.0.1"]
keys: { %s: %s }
logging: { level: error, pion_level: error }
rtc:
  udp_port: %d
  tcp_port: 0
  use_external_ip: false
  node_ip: "::1"
  advertise_internal_ip: true
  enable_loopback_candidate: true
  stun_servers: []
  allow_tcp_fallback: false
  congestion_control: { enabled: true, allow_pause: true }
  %s
room:
  auto_create: true
  empty_timeout: 60
  departure_timeout: 20
  max_participants: %d
`, port, run.key, run.secret, udp, addresses, most), true, nil, nil)
	if err != nil {
		return nil, err
	}
	config.InitLoggerFromConfig(&conf.Logging)
	node, err := routing.NewLocalNode(conf)
	if err != nil {
		return nil, err
	}
	var counted error
	countersOnce.Do(func() { counted = prometheus.Init(string(node.NodeID()), livekit.NodeType_SERVER) })
	if counted != nil {
		return nil, counted
	}
	if run.server, err = service.InitializeServer(conf, node); err != nil {
		return nil, err
	}
	ended := make(chan error, 1)
	guard.Go("huddle media", func() {
		// A panic starting it is its failure, not the server's end.
		err := errors.New("media: the media server stopped on a defect")
		guard.Run("huddle media started", func() { err = run.server.Start() })
		ended <- err
	})
	for until := time.Now().Add(10 * time.Second); !run.server.IsRunning(); time.Sleep(20 * time.Millisecond) {
		select {
		case err := <-ended:
			return nil, errors.Join(err, errors.New("media: LiveKit ended as it started"))
		default:
		}
		if time.Now().After(until) {
			run.server.Stop(true)
			return nil, errors.New("media: LiveKit didn't start")
		}
	}
	address := &url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", fmt.Sprint(port))}
	run.signal = httputil.NewSingleHostReverseProxy(address)
	run.signal.ErrorHandler = func(response http.ResponseWriter, _ *http.Request, _ error) {
		http.Error(response, "service_unavailable", http.StatusBadGateway)
	}
	run.rooms = livekit.NewRoomServiceProtobufClient(address.String(), &http.Client{Timeout: 10 * time.Second})
	if err := run.openDoor(); err != nil {
		run.server.Stop(true)
		return nil, err
	}
	return run, nil
}

// most is how many people a room takes; the huddle's own count comes first.
const most = 60

// A place is taken at once: LiveKit hands whoever is in a room a word anew as
// long as they are. The way to it is asked for again for as long as a huddle
// goes on.
const (
	placeLife = 10 * time.Minute
	wayLife   = 24 * time.Hour
)

// Join is a person's place in a huddle's room, reached at the server's
// address as their browser has it (origin).
func (server *Server) Join(room, person, name, origin string) (Place, error) {
	run, err := server.ready()
	if err != nil {
		return Place{}, err
	}
	grant := &auth.VideoGrant{RoomJoin: true, Room: room}
	grant.SetCanPublish(true)
	grant.SetCanSubscribe(true)
	grant.SetCanPublishData(false)
	token, err := auth.NewAccessToken(run.key, run.secret).SetVideoGrant(grant).SetIdentity(person).SetName(name).SetValidFor(placeLife).ToJWT()
	if err != nil {
		return Place{}, err
	}
	place := Place{Token: token, Ways: []Way{}}
	if address := doorOf(origin); address != "" {
		name, word, err := turn.GenerateLongTermTURNRESTCredentials(run.turnSecret, person, wayLife)
		if err != nil {
			return Place{}, err
		}
		place.Ways = append(place.Ways, Way{URLs: []string{address}, Username: name, Credential: word})
	}
	return place, nil
}

// doorOf is the server's address as a TURN server's.
func doorOf(origin string) string {
	address, err := url.Parse(origin)
	if err != nil || address.Hostname() == "" {
		return ""
	}
	scheme, port := "turn", address.Port()
	if address.Scheme == "https" {
		scheme = "turns"
	}
	if port == "" {
		port = map[string]string{"turn": "80", "turns": "443"}[scheme]
	}
	return scheme + ":" + net.JoinHostPort(address.Hostname(), port) + "?transport=tcp"
}

// asAdministrator is a word LiveKit takes from this server alone.
func (run *running) asAdministrator(ctx context.Context, room string) (context.Context, error) {
	token, err := auth.NewAccessToken(run.key, run.secret).SetVideoGrant(&auth.VideoGrant{RoomAdmin: true, RoomCreate: true, Room: room}).SetValidFor(time.Minute).ToJWT()
	if err != nil {
		return nil, err
	}
	return withWord(ctx, token)
}

func (server *Server) now() *running {
	server.mu.Lock()
	defer server.mu.Unlock()
	return server.started
}

// Leave takes a person out of a room.
func (server *Server) Leave(ctx context.Context, room, person string) {
	run := server.now()
	if run == nil {
		return
	}
	if ctx, err := run.asAdministrator(ctx, room); err == nil {
		_, _ = run.rooms.RemoveParticipant(ctx, &livekit.RoomParticipantIdentity{Room: room, Identity: person})
	}
}

// End closes a room: its huddle is over, or goes on by its own lines.
func (server *Server) End(ctx context.Context, room string) {
	run := server.now()
	if run == nil {
		return
	}
	if ctx, err := run.asAdministrator(ctx, room); err == nil {
		_, _ = run.rooms.DeleteRoom(ctx, &livekit.DeleteRoomRequest{Room: room})
	}
}

// Handler hands what a browser arranges on to LiveKit's server: its
// websocket and the question beside it alone, by the place's word. prefix is
// the messenger's path for it.
func (server *Server) Handler(prefix string) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		run, path := server.now(), strings.TrimPrefix(request.URL.Path, prefix)
		if run == nil || path != "rtc" && !strings.HasPrefix(path, "rtc/") {
			http.NotFound(response, request)
			return
		}
		inner := request.Clone(request.Context())
		inner.URL.Path, inner.URL.RawPath, inner.RequestURI = "/"+path, "", ""
		// Nothing of who is signed in at the messenger goes along.
		inner.Header.Del("Cookie")
		run.signal.ServeHTTP(response, inner)
	})
}

// openDoor takes TURN's connections where the pages come in and relays them
// to LiveKit's port of this computer, and nowhere else.
func (run *running) openDoor() error {
	door := &handed{conns: make(chan net.Conn), ended: make(chan struct{})}
	// Whoever came over IPv6 — by Tailscale's public address for one — is
	// relayed to the same port, which is IPv4's, unless they ask otherwise:
	// told nothing, the relay would open an IPv6 one for them, and can't.
	relays, err := turn.NewServer(turn.ServerConfig{Realm: "leafen", AuthHandler: turn.LongTermTURNRESTAuthHandler(run.turnSecret, nil), StrictAddressFamily: true,
		ListenerConfigs: []turn.ListenerConfig{{Listener: door, PermissionHandler: func(_ net.Addr, peer net.IP) bool { return peer.IsLoopback() },
			RelayAddressGenerator: &toMedia{RelayAddressGeneratorStatic: turn.RelayAddressGeneratorStatic{RelayAddress: net.IPv4(127, 0, 0, 1), Address: "127.0.0.1"}, port: run.media}}}})
	if err != nil {
		return err
	}
	take := func(conn net.Conn) {
		select {
		case door.conns <- conn:
		case <-door.ended:
			_ = conn.Close()
		}
	}
	let := func() {}
	run.closed = func() { let() }
	run.open = func() {
		let()
		let = mediadoor.Open(take)
	}
	run.end = func() {
		run.closed()
		_ = relays.Close()
	}
	run.open()
	return nil
}

// handed is a listener whose connections are handed to it.
type handed struct {
	conns chan net.Conn
	ended chan struct{}
	once  sync.Once
}

func (door *handed) Accept() (net.Conn, error) {
	select {
	case conn := <-door.conns:
		return conn, nil
	case <-door.ended:
		return nil, net.ErrClosed
	}
}

func (door *handed) Close() error {
	door.once.Do(func() { close(door.ended) })
	return nil
}

func (door *handed) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }

// toMedia relays to one port of this computer, whatever port is asked for:
// the rest of what listens here is nobody's to reach.
type toMedia struct {
	turn.RelayAddressGeneratorStatic
	port int
}

func (relay *toMedia) AllocatePacketConn(conf turn.AllocateListenerConfig) (net.PacketConn, net.Addr, error) {
	conn, address, err := relay.RelayAddressGeneratorStatic.AllocatePacketConn(conf)
	if err != nil {
		return nil, nil, err
	}
	return &mediaOnly{conn, relay.port}, address, nil
}

func (relay *toMedia) AllocateListener(turn.AllocateListenerConfig) (net.Listener, net.Addr, error) {
	return nil, nil, errors.New("media: packets alone are relayed")
}

func (relay *toMedia) AllocateConn(turn.AllocateConnConfig) (net.Conn, error) {
	return nil, errors.New("media: packets alone are relayed")
}

type mediaOnly struct {
	net.PacketConn
	port int
}

func (conn *mediaOnly) WriteTo(packet []byte, to net.Addr) (int, error) {
	if at, ok := to.(*net.UDPAddr); !ok || at.Port != conn.port || !at.IP.IsLoopback() {
		return len(packet), nil
	}
	return conn.PacketConn.WriteTo(packet, to)
}
