package outbound

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Sockets: a worker reaches a TCP or TLS address its manifest's
// network.sockets lists — and so the administrator approved — through
// Leafen, which checks where the name resolves as the relay does (public
// only unless the entry was approved for the private network, never
// loopback, link-local, metadata or Leafen's own port) and records each
// connection: where, the bytes each way and how long. The worker reads and
// writes bytes through host functions (leafen_socket_open, _write, _read,
// _close), and a run's sockets close when the run ends. An address each
// server has its own of — a mail server — is named {{setting:KEY}}, and
// opens only once the administrator set it.

const (
	SocketsPerRun = 4
	SocketChunk   = 64 << 10
	SocketWaitMax = 30 * time.Second
	SocketDial    = 10 * time.Second
	// SettingRunes bounds an address an administrator sets.
	SettingRunes = 255
)

var (
	settingPlaceholder = regexp.MustCompile(`^\{\{setting:([a-z][a-zA-Z0-9_-]{0,47})\}\}$`)
	settingHostPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,62}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,62}[A-Za-z0-9])?)*$`)

	// ErrSettingValue is an address an administrator set that isn't one.
	ErrSettingValue = errors.New("an address is a host name or IP address with an optional port")

	// socketRoots are the roots a TLS socket trusts: the system's, or a check's own.
	socketRoots *x509.CertPool
)

// SettingName is the setting a value names as {{setting:KEY}}.
func SettingName(value string) (string, bool) {
	match := settingPlaceholder.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return "", false
	}
	return match[1], true
}

// ParseSettingAddress reads "host" or "host:port" ("[v6]:port").
func ParseSettingAddress(value string, defaultPort int) (string, int, error) {
	value = strings.TrimSpace(value)
	host, port := value, defaultPort
	if strings.HasPrefix(value, "[") || strings.Count(value, ":") == 1 {
		parsedHost, parsedPort, err := net.SplitHostPort(value)
		if err != nil {
			return "", 0, ErrSettingValue
		}
		number, err := strconv.Atoi(parsedPort)
		if err != nil || number < 1 || number > 65535 {
			return "", 0, ErrSettingValue
		}
		host, port = parsedHost, number
	}
	if ip := net.ParseIP(host); ip == nil && !settingHostPattern.MatchString(host) || len(value) > SettingRunes {
		return "", 0, ErrSettingValue
	}
	return strings.ToLower(host), port, nil
}

// CheckSocket says what is wrong with a socket entry as a manifest gives
// it, before anyone approves it: a host name and a port, reaching no place
// apps may never reach. One naming a setting is checked with the settings.
func CheckSocket(host string, port int) []string {
	if _, setting := SettingName(host); setting {
		return nil
	}
	// One that means to name a setting, whose key isn't one: what a key is says it, not that it is no host.
	if strings.HasPrefix(strings.TrimSpace(host), "{{setting:") {
		return []string{fmt.Sprintf("network.sockets host %q names no setting: write it {{setting:KEY}}, KEY the setting's own key, "+
			"which starts with a lowercase letter and goes on with letters, digits, - and _", host)}
	}
	if host == "" || strings.ContainsAny(host, "/:@ ") || port < 1 || port > 65535 {
		return []string{"network.sockets needs a host name and a port 1-65535"}
	}
	if reason := UnreachableHost(host); reason != "" {
		return []string{fmt.Sprintf("network.sockets %q reaches %s, which apps may never reach, even on the private network", host, reason)}
	}
	return nil
}

// SocketEntry is an address a run may open, as approved — and, for one
// naming a setting, at the address the administrator set (Setting names
// it), or none yet (Unset), which opens nowhere.
type SocketEntry struct {
	Host           string
	Port           int
	TLS            bool
	PrivateNetwork bool
	// Credentials are those of the people's credentials it may be written.
	Credentials []string
	Setting     string
	Unset       bool
	// Trust are the certificates the administrator gave for it (trust.go).
	Trust Trust
	// Login is how Leafen logs in there before the run has the socket
	// ("imap", "smtp"; login.go), "" for an address that is only connected to.
	Login string
}

// SocketRecord is what a connection leaves in its app's record.
type SocketRecord struct {
	Address        string
	Opened         time.Time
	Sent, Received int64
	Outcome        string
}

// Sockets are a run's sockets.
type Sockets struct {
	Entries []SocketEntry
	// Credentials fills what a run writes and masks what it reads, nil for
	// a run for no one.
	Credentials *Credentials
	// SettingName is an administrator's setting as the run is told of it.
	SettingName func(key string) string
	// SettingPlace is where the administrator sets such an address, as a
	// run is told when one isn't set yet: the app's outside connections
	// under Server admin › Apps when empty.
	SettingPlace string
	// Record keeps each connection in its app's record, when it ends or is refused.
	Record func(SocketRecord)
	// Owner is whose the sockets are, for what ends those open (Cut), and
	// Stands makes, for one at an address and for each credential it is to
	// carry ("" for the address alone), what says why it may be open no more,
	// nil while it may: made before the credential is read, asked once the
	// socket counts among them, and again as something is closed or given anew
	// (Underway.Shut).
	Owner  string
	Stands func(to SocketEntry, credential string) func() error
	// Logins are the logins Leafen asks for the app itself, nil for an app
	// that may ask them: what a socket carries can't be read, so none opens to
	// a host of theirs.
	Logins *Logins

	open map[int]*socket
	next int
}

type socket struct {
	conn net.Conn
	SocketRecord
	// to is the entry it is at, and credentials those it may be written, of
	// which it carries some already.
	to          SocketEntry
	credentials []string
	carried     []string
	// user is whom Leafen logged in as there, where the run is told.
	user string
	// What it sent that waits, in case it is the start of a secret, or past
	// what the run asked to read at once.
	pending []byte
	// ended is how its stream ended, kept until what waits has gone out.
	ended error
	held  *held
	// cause is who keeps it from opening, "" where none is known.
	cause string
}

type socketRequest struct {
	Socket int    `json:"socket"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	TLS    bool   `json:"tls"`
	// Login names the credential Leafen logs in with, at an entry that says how (login.go).
	Login string `json:"login"`
	Data  string `json:"data"`
	// Measure is data to measure, not send: how many bytes it comes to once
	// its credentials are filled.
	Measure string `json:"measure"`
	Max     int    `json:"max"`
	WaitMs  int    `json:"waitMs"`
}

// SocketTakes is what a call of a socket function may hold.
var SocketTakes = reflect.TypeFor[socketRequest]()

func socketAnswer(value any) ([]byte, error) { return json.Marshal(value) }

// socketNo is a refusal with why, by the names every no of the platform's has (refused.go).
func socketNo(why, message string) ([]byte, error) { return socketNoBy("", why, message) }

// socketNoBy is socketNo with its cause, "" for none.
func socketNoBy(cause, why, message string) ([]byte, error) {
	told := map[string]string{"error": message, "reason": why}
	if cause != "" {
		told["cause"] = cause
	}
	return socketAnswer(told)
}

// Call answers leafen_socket_open, _write, _read and _close.
func (run *Sockets) Call(ctx context.Context, name string, payload []byte) ([]byte, error) {
	request := socketRequest{}
	if err := json.Unmarshal(payload, &request); err != nil {
		return socketNo(WhyRequest, "a socket call takes JSON")
	}
	if name == "leafen_socket_open" {
		return run.openSocket(ctx, request)
	}
	opened := run.open[request.Socket]
	if opened == nil {
		return socketNo(WhyGone, "no such socket")
	}
	switch name {
	case "leafen_socket_write":
		if request.Measure != "" {
			return run.measure(opened, request)
		}
		data, err := base64.StdEncoding.DecodeString(request.Data)
		if why := chunkNo(data, err); why != "" {
			return socketNo(why, "data is base64 of up to 64 KB")
		}
		if Mentions(string(data)) {
			if err := run.carries(opened, namedIn(string(data))...); err != nil {
				return socketNoBy(causeOf(err), whyOf(err, WhyClosed), err.Error())
			}
			filled, err := run.Credentials.Fill(string(data), opened.credentials)
			if err != nil {
				return socketNoBy(causeOf(err), whyOf(err, WhyListed), err.Error())
			}
			data = []byte(filled)
		}
		_ = opened.conn.SetWriteDeadline(by(ctx, SocketDial))
		written, err := opened.conn.Write(data)
		opened.Sent += int64(written)
		if err != nil {
			run.close(request.Socket, "write failed")
			return socketNo(WhyFailed, "the connection broke")
		}
		return socketAnswer(map[string]bool{"ok": true})
	case "leafen_socket_read":
		return run.read(ctx, request)
	case "leafen_socket_close":
		run.close(request.Socket, "closed")
		return socketAnswer(map[string]bool{"ok": true})
	}
	return nil, errors.New("no such socket call")
}

// read hands the run what the other end sent, the secrets it filled never
// among it; what is held back for that goes out first once it may, and the
// socket closes only with the last of what waits.
func (run *Sockets) read(ctx context.Context, request socketRequest) ([]byte, error) {
	opened := run.open[request.Socket]
	size := request.Max
	if size <= 0 || size > SocketChunk {
		size = SocketChunk
	}
	wait := time.Duration(request.WaitMs) * time.Millisecond
	if wait <= 0 || wait > SocketWaitMax {
		wait = SocketWaitMax
	}
	data := []byte(nil)
	if len(opened.pending) > 0 {
		data, opened.pending = run.Credentials.Pass(opened.pending, opened.ended != nil)
	}
	// Bytes held back are not an answer: the read goes on to the one deadline
	// the wait set, and answers once there is something to hand out, the
	// other end closes or the wait ends — so an empty answer always means the
	// wait passed, however small the reads.
	if len(data) == 0 && opened.ended == nil {
		deadline := by(ctx, wait)
		_ = opened.conn.SetReadDeadline(deadline)
		buffer := make([]byte, size)
		for len(data) == 0 && opened.ended == nil {
			read, err := opened.conn.Read(buffer)
			opened.Received += int64(read)
			if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
				opened.ended = err
			}
			data, opened.pending = run.Credentials.Pass(append(opened.pending, buffer[:read]...), opened.ended != nil)
			if errors.Is(err, os.ErrDeadlineExceeded) || !time.Now().Before(deadline) {
				break
			}
		}
	}
	if len(data) > size {
		opened.pending = append(append([]byte(nil), data[size:]...), opened.pending...)
		data = data[:size]
	}
	answer := map[string]any{"data": base64.StdEncoding.EncodeToString(data), "closed": false}
	if opened.ended != nil && len(opened.pending) == 0 {
		answer["closed"] = true
		if errors.Is(opened.ended, io.EOF) {
			run.close(request.Socket, "closed by the other end")
		} else {
			run.close(request.Socket, "read failed")
		}
	}
	return socketAnswer(answer)
}

// by is when a wait is over that begins now, and no later than its run's.
func by(ctx context.Context, wait time.Duration) time.Time {
	over := time.Now().Add(wait)
	if ends, has := ctx.Deadline(); has && ends.Before(over) {
		return ends
	}
	return over
}

// chunkNo is why what a call hands a socket isn't taken: it isn't base64, or it is too long; "" where it is.
func chunkNo(data []byte, unread error) string {
	switch {
	case unread != nil:
		return WhyRequest
	case len(data) > SocketChunk:
		return WhySize
	}
	return ""
}

// measure answers how many bytes a write would send once Leafen fills the
// credentials in it — fields not marked secret only — and sends nothing: a
// protocol that writes a length before the bytes (an IMAP literal) can count
// what it can't see.
func (run *Sockets) measure(opened *socket, request socketRequest) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(request.Measure)
	why := chunkNo(data, err)
	if request.Data != "" {
		why = WhyRequest
	}
	if why != "" {
		return socketNo(why, "measure is base64 of up to 64 KB, with no data")
	}
	length := len(data)
	if Mentions(string(data)) {
		if length, err = run.Credentials.Measure(string(data), opened.credentials); err != nil {
			return socketNoBy(causeOf(err), whyOf(err, WhyListed), err.Error())
		}
	}
	return socketAnswer(map[string]int{"length": length})
}

// openSocket connects to an approved address the way the relay checks it.
func (run *Sockets) openSocket(ctx context.Context, request socketRequest) ([]byte, error) {
	var entry *SocketEntry
	// A worker names an address the administrator sets as {{setting:KEY}}.
	setting, named := SettingName(request.Host)
	for index, candidate := range run.Entries {
		if named && candidate.Setting == setting && candidate.TLS == request.TLS ||
			!candidate.Unset && strings.EqualFold(candidate.Host, strings.TrimSpace(request.Host)) && candidate.Port == request.Port && candidate.TLS == request.TLS {
			entry = &run.Entries[index]
		}
	}
	address := net.JoinHostPort(strings.ToLower(strings.TrimSpace(request.Host)), strconv.Itoa(request.Port))
	if named {
		address = request.Host
	}
	if entry != nil {
		address = net.JoinHostPort(entry.Host, strconv.Itoa(entry.Port))
	}
	if entry == nil {
		run.record(SocketRecord{Address: address, Opened: time.Now(), Outcome: "not approved"})
		return socketNo(WhyListed, "the address isn't among the app's approved sockets")
	}
	// An address the administrator sets but hasn't yet is said so, by its
	// setting's name: the app is fine, and the setting is where to look.
	if entry.Unset {
		run.record(SocketRecord{Address: request.Host, Opened: time.Now(), Outcome: "not set"})
		name := entry.Setting
		if run.SettingName != nil {
			name = run.SettingName(entry.Setting)
		}
		place := run.SettingPlace
		if place == "" {
			place = "Server admin › Apps › the app's outside connections"
		}
		return socketNo(WhyNotSet, fmt.Sprintf("the administrator hasn't set the app's %q yet (%s)", name, place))
	}
	for id, each := range run.open {
		if each.held.wasCut() {
			run.close(id, "closed as it was let no more")
		}
	}
	if len(run.open) >= SocketsPerRun {
		return socketNo(WhyTooMany, "a run keeps at most 4 sockets open")
	}
	opened := &socket{SocketRecord: SocketRecord{Address: address, Opened: time.Now()}, to: *entry, credentials: entry.Credentials}
	if why, says := run.connect(ctx, opened, entry, request.Login); says != "" {
		run.record(opened.SocketRecord)
		return socketNoBy(opened.cause, why, says)
	}
	run.next++
	if run.open == nil {
		run.open = map[int]*socket{}
	}
	run.open[run.next] = opened
	return socketAnswer(struct {
		Socket int    `json:"socket"`
		User   string `json:"user,omitempty"`
	}{run.next, opened.user})
}

func (run *Sockets) close(id int, outcome string) {
	opened := run.open[id]
	if opened == nil {
		return
	}
	delete(run.open, id)
	opened.held.release()
	_ = opened.conn.Close()
	opened.Outcome = outcome
	run.record(opened.SocketRecord)
}

// CloseAll ends what a run left open.
func (run *Sockets) CloseAll() {
	for id := range run.open {
		run.close(id, "closed when the run ended")
	}
}

func (run *Sockets) record(record SocketRecord) {
	if run.Record != nil {
		run.Record(record)
	}
}
