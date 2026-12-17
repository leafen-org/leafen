package app

import (
	"net"
	"net/netip"
	"runtime"
	"slices"
	"strings"
)

// A proxy in front names its visitor by the address its own connection came
// from, and that can be an address no visitor has, the same for everyone who
// comes: where a port mapping hides addresses (container_gateway_address.go),
// a proxy in a container — Caddy or Traefik in a Compose project — names its
// network's gateway; behind a tunnel's container it names that container,
// taking nothing the tunnel said of the visitor unless it is told to trust
// it; behind a tunnel of bytes on its own computer it names the loopback.
// Such an address says as little of who visits as none at all: the first
// setup reads it so (visitorNamed, setup_same_network.go), and so do the
// request limits and the lists that show where a request came from
// (requestAddressHidden, clientAddressHidden, container_gateway_address.go).

// hidingGateway says whether an address is a gateway Docker's networks have
// unless someone chose others: the first address of 172.17.0.0/16 and of each
// after it to 172.31.0.0/16, which it gives its networks first, and Docker
// Desktop's, whose relay every visitor of a published port comes through. A
// proxy's network need not be one the server is on, nor the server in a
// container, so these are known by themselves; a home's devices have none of
// them.
func hidingGateway(address netip.Addr) bool {
	if address == dockerDesktopGateway {
		return true
	}
	if !address.Is4() {
		return false
	}
	bytes := address.As4()
	return bytes[0] == 172 && bytes[1] >= 17 && bytes[1] <= 31 && bytes[2] == 0 && bytes[3] == 1
}

var dockerDesktopGateway = netip.AddrFrom4([4]byte{192, 168, 65, 1})

// addressOfNoVisitor says whether an address a proxy named its visitor by —
// or, where it named none, the proxy's own — is one no visitor has: the
// proxy's own computer's loopback, a container
// network's gateway, or another container on one the server is on. The
// gateway of a home's own network, which a container on it as a device of its
// own or on the host's network has, is a visitor's as ever: a router that
// takes someone at home back in at the server's public name names itself so.
func addressOfNoVisitor(address netip.Addr) bool {
	if !address.IsValid() {
		return false
	}
	address = address.WithZone("").Unmap()
	if address.IsLoopback() || hidingGateway(address) {
		return true
	}
	within := func(networks []netip.Prefix) bool {
		return slices.ContainsFunc(networks, func(network netip.Prefix) bool { return network.Contains(address) })
	}
	read := readContainerGateways()
	return within(read.networks) || slices.Contains(read.gateways, address) && !within(read.homes)
}

// containerInterfaceNetworks is the networks on the server's interfaces: the
// containers' own — in a container, those reached through one end of a pair
// whose other end is the host's (veth, containerInterfacePairs); on the host,
// or in a container on its network, those of Docker's bridges — and the rest,
// a home's, which a container that is a device of its own there (macvlan) is
// on beside people's devices too. A system container (Proxmox's LXC) reaches
// the home's network through such a pair, so outside Docker's and Podman's a
// pair says nothing. A link-local network is neither's: every
// link has the same one.
func containerInterfaceNetworks(container bool) (containers, homes []netip.Prefix) {
	// Docker's networks are on no interface of a Mac or Windows computer.
	if !container && runtime.GOOS != "linux" {
		return nil, nil
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, nil
	}
	pairs := map[int]bool{}
	if container {
		pairs = containerInterfacePairs()
	}
	for _, each := range interfaces {
		addresses, err := each.Addrs()
		if err != nil || each.Flags&net.FlagLoopback != 0 {
			continue
		}
		for _, written := range addresses {
			network, err := netip.ParsePrefix(written.String())
			if err != nil || network.Addr().IsLinkLocalUnicast() {
				continue
			}
			if pairs[each.Index] || dockerBridgeName(each.Name) {
				containers = append(containers, network.Masked())
			} else {
				homes = append(homes, network.Masked())
			}
		}
	}
	return containers, homes
}

// dockerBridgeName says whether an interface is the host's side of one of
// Docker's networks, as Docker names them: docker0, and br- with the first
// twelve digits of the network's ID.
func dockerBridgeName(name string) bool {
	id, bridge := strings.CutPrefix(name, "br-")
	return name == "docker0" || bridge && len(id) == 12 && strings.Trim(id, "0123456789abcdef") == ""
}
