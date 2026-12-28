package outbound

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/idna"

	"leafen.org/leafen/internal/netproxy"
)

// Addresses the server's administrators write in a list of an app's, one by
// one (internal/platform/addresses.go), for an app that can't know them
// beforehand or how many there are. An app reaches one only as they let it at
// that very address: to read there, to send there, or to look whether its port
// takes connections. They may write one on the server's own network, or one of
// plain http, which no manifest names by itself; and where it led as they wrote
// it is kept with it, so that one outside the network never comes to lead
// inside later, whoever has its name then. This server itself, and a cloud's
// metadata address, are none they can write, and none that is called.

// What an administrator lets an app do at an address of a list.
const (
	MayRead = "read"
	MaySend = "send"
	MayPort = "port"
)

// Mays are all of those, in the order they are said.
var Mays = []string{MayRead, MaySend, MayPort}

// Listed is an address as an administrator writes it in a list.
type Listed struct {
	// Address is it as it is kept: "https://nas.example/backup/" for a site's,
	// or "db.example:5432" for one whose port alone is looked at.
	Address    string
	host, port string
}

// ErrListed is what an administrator wrote where it isn't an address.
var ErrListed = errors.New("an address is a site's, such as https://git.example.com/, or a host and a port, such as db.example.com:5432")

// ReadListed reads an address an administrator writes: a site's, of https or
// http, with a path where only what is under it is meant, or a host and a port.
func ReadListed(value string) (Listed, error) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > WebAddress || strings.ContainsAny(value, "*{}") {
		return Listed{}, ErrListed
	}
	if !strings.Contains(value, "://") {
		host, port, err := net.SplitHostPort(value)
		if host = listedHost(host); err != nil || host == "" || !isPort(port) {
			return Listed{}, ErrListed
		}
		return Listed{Address: net.JoinHostPort(host, port), host: host, port: port}, nil
	}
	at, err := url.Parse(value)
	if err != nil || at.User != nil || at.RawQuery != "" || at.ForceQuery || at.Fragment != "" || at.Opaque != "" {
		return Listed{}, ErrListed
	}
	at.Scheme = strings.ToLower(at.Scheme)
	host, port := listedHost(at.Hostname()), Port(at)
	if at.Scheme != "https" && at.Scheme != "http" || host == "" || !isPort(port) || strings.HasSuffix(at.Host, ":") {
		return Listed{}, ErrListed
	}
	at.Host = host
	if strings.Contains(host, ":") {
		at.Host = "[" + host + "]"
	}
	if port != map[string]string{"http": "80", "https": "443"}[at.Scheme] {
		at.Host += ":" + port
	}
	if at.Path == "" {
		at.Path = "/"
	}
	// A path that walks back up is under none, its own among them.
	if _, under := EntryFor([]Entry{{URL: at.String()}}, at); !under {
		return Listed{}, ErrListed
	}
	return Listed{Address: at.String(), host: host, port: port}, nil
}

// Site says an address is a site's, which may be read and sent to; any other is a port.
func (at Listed) Site() bool { return strings.Contains(at.Address, "://") }

// listedHost is a host as names are looked up, in small letters whatever its
// script, "" for none: a number that isn't written as an address is none, as
// some read one in it.
func listedHost(host string) string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if address, err := netip.ParseAddr(host); err == nil {
		if address.Zone() != "" {
			return ""
		}
		return address.Unmap().String()
	}
	host, err := idna.Lookup.ToASCII(host)
	if err != nil || !settingHostPattern.MatchString(host) {
		return ""
	}
	last := host[strings.LastIndexByte(host, '.')+1:]
	if _, err := strconv.ParseUint(last, 0, 64); err == nil || strings.Trim(last, "0123456789") == "" {
		return ""
	}
	return host
}

func isPort(port string) bool {
	number, err := strconv.Atoi(port)
	return err == nil && number > 0 && number < 65536 && strconv.Itoa(number) == port
}

// Leads is where an address led as an administrator wrote it.
type Leads struct {
	// Inside says it is on the server's network, and Here that it is the
	// server's own machine, by its address there.
	Inside, Here bool
}

// Why an address isn't one a list takes.
const (
	// UnlistedSelf is the server's own machine as it names itself alone, and
	// UnlistedLeafen this very server.
	UnlistedSelf     = "self"
	UnlistedLeafen   = "leafen"
	UnlistedMetadata = "metadata"
	// UnlistedNowhere is a link-local address, or one set aside.
	UnlistedNowhere = "nowhere"
	// UnlistedUnfound is a name this server finds no address by, and
	// UnlistedClosed one outside its network while it keeps to that.
	UnlistedUnfound = "unfound"
	UnlistedClosed  = "closed"
)

// Unlisted is why an address isn't one a list takes.
type Unlisted struct{ Why string }

func (no *Unlisted) Error() string {
	switch no.Why {
	case UnlistedSelf:
		return "this is the server's own machine as it calls itself: write its address on the network instead"
	case UnlistedLeafen:
		return "this is Leafen itself, which apps reach through its API"
	case UnlistedMetadata:
		return "this is a cloud's metadata address, which apps may never reach"
	case UnlistedUnfound:
		return "this server finds no address by that name"
	case UnlistedClosed:
		return "the server's outside connections are off, so it reaches its own network alone"
	}
	return "this is an address no app may reach"
}

// Leads looks where an address leads now, for the administrator who writes it.
// A name of no address here is one of its proxy's to find, where the server
// goes out by one.
func (at Listed) Leads(ctx context.Context) (Leads, *Unlisted) {
	if UnreachableHost(at.host) == unreachableSelf {
		return Leads{}, &Unlisted{Why: UnlistedSelf}
	}
	if atLeafen(at.host, at.port) {
		return Leads{}, &Unlisted{Why: UnlistedLeafen}
	}
	if err := netproxy.Guard(ctx, at.host); err != nil {
		return Leads{}, &Unlisted{Why: UnlistedClosed}
	}
	addresses := []netip.Addr{}
	if literal, err := netip.ParseAddr(at.host); err == nil {
		addresses = append(addresses, literal)
	} else if addresses, err = found(ctx, at.host); err != nil || len(addresses) == 0 {
		if proxy, err := netproxy.ForURL(&url.URL{Scheme: "https", Host: at.host}); err == nil && proxy != nil {
			return Leads{}, nil
		}
		return Leads{}, &Unlisted{Why: UnlistedUnfound}
	}
	leads := Leads{}
	for _, address := range addresses {
		switch placeOf(address) {
		case placePublic, placePrivate, placeShared:
		case placeLoopback:
			return Leads{}, &Unlisted{Why: UnlistedSelf}
		case placeMetadata:
			return Leads{}, &Unlisted{Why: UnlistedMetadata}
		default:
			if judged(address).IsUnspecified() {
				return Leads{}, &Unlisted{Why: UnlistedSelf}
			}
			return Leads{}, &Unlisted{Why: UnlistedNowhere}
		}
		if isOwnPort(address, at.port) {
			return Leads{}, &Unlisted{Why: UnlistedLeafen}
		}
		here, _ := onThisMachine(address)
		leads.Inside, leads.Here = leads.Inside || !Public(address), leads.Here || here
	}
	return leads, nil
}

// atLeafen says a name at one of a site's ports is where people open this
// server: by its own address, and not another program's of its machine at another.
func atLeafen(host, port string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	own := ownName.Load()
	return own != nil && (port == "443" || port == "80" || port == strconv.Itoa(int(ownPort.Load()))) && (*own)(host)
}

// listed says an entry is an address of an administrator's list.
func (entry Entry) listed() bool { return entry.May != nil }

// keeps is why a call isn't one an administrator let at an address of a list
// of theirs, "" where it is, and for an entry of the manifest's.
func (entry Entry) keeps(target *url.URL, method string, body []byte) string {
	if !entry.listed() {
		return ""
	}
	may := MaySend
	if (method == http.MethodGet || method == http.MethodHead) && len(body) == 0 {
		may = MayRead
	}
	if atLeafen(strings.ToLower(target.Hostname()), Port(target)) {
		return listedLeafen
	}
	return entry.lets(may, method)
}

// lets is why an administrator doesn't let an app do a thing at an address of
// a list, "" where they do.
func (entry Entry) lets(may, what string) string {
	if slices.Contains(entry.May, may) {
		return ""
	}
	return "the server's administrator lets the app do no more at this address than " + cmp.Or(strings.Join(entry.May, " and "), "nothing") + ", and this is to " + may + " (" + what + ")"
}

const listedLeafen = "this address is Leafen itself, which apps reach through its API instead"

// endsAt says a redirect at an address of a list is the call's own answer: one
// that leads out of what the administrator let. The app hears where to, and
// goes there itself where it may.
func (entry Entry) endsAt(from *url.URL, response *http.Response, method string, body []byte) bool {
	if !entry.listed() {
		return false
	}
	next, err := from.Parse(response.Header.Get("Location"))
	if err != nil {
		return true
	}
	if turnsToGet(method, response.StatusCode) {
		method, body = http.MethodGet, nil
	}
	_, under := EntryFor([]Entry{entry}, next)
	return !under || entry.keeps(next, method, body) != ""
}

// movedInside is why an address written as one outside the server's network is
// called no more.
const movedInside = "the address doesn't lead outside this server's network any more, as it did when the administrator wrote it down: nothing goes there until they write it again"

// unsafe is why an entry doesn't reach where its address leads now.
func (entry Entry) unsafe(err error) string {
	if entry.listed() && !entry.PrivateNetwork {
		return movedInside
	}
	reason := "a place apps may not reach"
	if refused := new(UnreachableError); errors.As(err, &refused) {
		reason = refused.Reason
	}
	return "the address reaches " + reason
}
