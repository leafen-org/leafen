package app

import (
	"encoding/hex"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// A server in a container behind a port mapping that passes no address on —
// Docker's own proxy, Synology's Container Manager, Docker Desktop, Colima,
// rootless Podman — sees every visitor come from its container network's
// gateway (the default route's next hop: 172.17.0.1 on Docker's own
// network, 172.18.0.1 on a Compose network; on Docker Desktop its relay's,
// 192.168.65.1, which is no route's), with nothing written of who
// they are: a person at the next desk and a visitor from the internet
// through a forwarded port look the same. Such a request's person's address
// is hidden: the address lists and approvals say so beside the gateway's
// address, and the request limits count each browser behind it on its own
// (request_limits.go), so that one person's tries don't stop the office's.
// So it is where a proxy names an address no visitor has, the same for
// everyone who comes (container_network_address.go).
// A proxy on the host — DSM's reverse proxy, a Caddy — connects from the
// gateway too, but names the person in X-Forwarded-For, and then the person's
// address is the one read (client_address.go). The first setup's
// same-network rule reads the gateway more strictly (setup_same_network.go):
// a port mapping passes on whatever headers anyone wrote, so there a header
// proves nothing, and a proxy that names the gateway as its visitor names
// nobody (container_network_address.go).

// containerGatewayReread is how long a read of the container's routes
// stands: they change only when its network does.
const containerGatewayReread = 30 * time.Second

type containerGatewaysRead struct {
	at        time.Time
	gateways  []netip.Addr
	container bool
	// The networks the server is on: containers' own, and a home's (containerInterfaceNetworks).
	networks, homes []netip.Prefix
}

var containerGatewaysLast atomic.Pointer[containerGatewaysRead]

// readContainerGateways is the default routes' gateways of the container the
// server runs in, none outside a container, and the networks it is on.
func readContainerGateways() *containerGatewaysRead {
	if read := containerGatewaysLast.Load(); read != nil && time.Since(read.at) < containerGatewayReread {
		return read
	}
	read := &containerGatewaysRead{at: time.Now(), container: runningInContainer()}
	if read.container {
		if routes, err := os.ReadFile("/proc/net/route"); err == nil {
			read.gateways = append(read.gateways, defaultRouteGatewaysIPv4(string(routes))...)
		}
		if routes, err := os.ReadFile("/proc/net/ipv6_route"); err == nil {
			read.gateways = append(read.gateways, defaultRouteGatewaysIPv6(string(routes))...)
		}
	}
	read.networks, read.homes = containerInterfaceNetworks(read.container)
	containerGatewaysLast.Store(read)
	return read
}

// containerGatewayAddress says whether an address is the container network's
// gateway, which every visitor through a port mapping comes from: the default
// route's, or, in a container, one Docker has by itself (hidingGateway) —
// Docker Desktop's relay is on no route of the container's.
func containerGatewayAddress(address netip.Addr) bool {
	if !address.IsValid() {
		return false
	}
	address = address.WithZone("").Unmap()
	read := readContainerGateways()
	return slices.Contains(read.gateways, address) || read.container && hidingGateway(address)
}

// clientAddressHidden says whether an address a request was written down
// with is the container network's gateway, or another that only Docker's
// networks have (addressOfNoVisitor): the person's own address was hidden
// from the server. The loopback is this computer's, and written as it is.
func clientAddressHidden(written string) bool {
	address := forwardedAddress(written)
	return containerGatewayAddress(address) || addressOfNoVisitor(address) && !address.IsLoopback()
}

// requestThroughContainerGateway says whether a request's connection comes
// from the container network's gateway, not through Leafen's own tunnels,
// whatever its headers say.
func requestThroughContainerGateway(request *http.Request) bool {
	if passed, _ := request.Context().Value(tunnelDoorPassedKey{}).(bool); passed {
		return false
	}
	return containerGatewayAddress(forwardedAddress(request.RemoteAddr))
}

// requestAddressHidden says whether a request's person's address is hidden:
// it came through the container network's gateway, and no proxy named whom
// for, or the address read for it is one no visitor has (addressOfNoVisitor)
// — what a proxy named, or, where none named any, its own. One whose headers
// disagree is not: it counts as the proxy's, with whoever else writes such
// headers, so that nobody is counted more lightly for writing them.
func requestAddressHidden(request *http.Request) bool {
	if requestThroughContainerGateway(request) && len(forwardedOriginalAddresses(request.Header)) == 0 {
		return true
	}
	client, agreed := clientAddressOf(request)
	return agreed && addressOfNoVisitor(client)
}

// defaultRouteGatewaysIPv4 reads /proc/net/route's default routes' gateways:
// a destination and mask of 00000000, the gateway in hexadecimal, its bytes
// in the machine's order (little-endian on every machine Leafen ships for).
func defaultRouteGatewaysIPv4(routes string) []netip.Addr {
	gateways := []netip.Addr{}
	for _, line := range strings.Split(routes, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		raw, err := hex.DecodeString(fields[2])
		if err != nil || len(raw) != 4 {
			continue
		}
		gateway := netip.AddrFrom4([4]byte{raw[3], raw[2], raw[1], raw[0]})
		if !gateway.IsUnspecified() {
			gateways = append(gateways, gateway)
		}
	}
	return gateways
}

// defaultRouteGatewaysIPv6 reads /proc/net/ipv6_route's default routes'
// next hops: a destination of all zeros with a prefix of 00.
func defaultRouteGatewaysIPv6(routes string) []netip.Addr {
	gateways := []netip.Addr{}
	for _, line := range strings.Split(routes, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != strings.Repeat("0", 32) || fields[1] != "00" {
			continue
		}
		raw, err := hex.DecodeString(fields[4])
		if err != nil || len(raw) != 16 {
			continue
		}
		gateway := netip.AddrFrom16([16]byte(raw))
		if !gateway.IsUnspecified() {
			gateways = append(gateways, gateway)
		}
	}
	return gateways
}

// writtenAddressPlace is where a request came from as an approval says it
// to a person: its address and the address's country, or, where a
// container's port mapping hid the person's address, the gateway's address
// saying so — an approval naming 172.18.0.1 as where a request came from
// would read as a place.
func writtenAddressPlace(written, language string) string {
	if written == "" {
		return "?"
	}
	return writtenAddressSaid(written).in(language)
}

// writtenAddressSaid is that for a notice, which says it in each language.
func writtenAddressSaid(written string) saidWords {
	if clientAddressHidden(written) {
		return saysAddressHidden(saidText(written))
	}
	if country := deviceCountry(written); country != "" {
		return saidText(written + " (" + country + ")")
	}
	return saidText(written)
}

// hiddenAddressMarked is an address as a notice writes it: as written, or
// a container network's gateway saying so.
func hiddenAddressMarked(written, language string) string {
	if !clientAddressHidden(written) {
		return written
	}
	return saysAddressHidden(saidText(written)).in(language)
}
