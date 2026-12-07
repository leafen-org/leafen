package app

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/portmap"
)

// What is left, with the certificate the server gets itself
// (server_address_acme.go), for an address of the person's own domain to
// open: the domain's DNS record and the router's port forward, which stay
// the person's or their agent's. The server measures what it can for them —
// its public and local addresses, the port outside 443 goes to and who holds
// 443 here, and what the router says its own outside address is, which
// tells a router holding the public address from one behind a modem (double
// NAT) or the carrier's shared address (CGNAT), where no port forward
// reaches it — and, once the address is set, says from its check which of
// the two is still wrong. The agent hand-off text (web
// ownDomainPrompt.ts) and leafen_remote_access's own_domain answer carry the
// same facts. Nothing here opens a port or binds one: the reads are a
// lookup of the port's listener and the router's own answers.

const (
	ownDomainRouterPublic  = "public"
	ownDomainRouterDouble  = "double"
	ownDomainRouterCarrier = "carrier"
	ownDomainRouterDiffers = "differs"
	ownDomainRouterUnknown = "unknown"
)

// ownDomainFacts are the values an own domain's DNS record and port forward
// take, as this server measured them.
type ownDomainFacts struct {
	// Domain is the address chosen, when one is.
	Domain     string `json:"domain,omitempty"`
	PublicIPv4 string `json:"publicIPv4,omitempty"`
	IPv6       string `json:"ipv6,omitempty"`
	// LocalIPv4 is this computer's address on its network; in a container
	// it is the container's, so none is said: the host's own is the one.
	LocalIPv4 string `json:"localIPv4,omitempty"`
	// RouterExternalIP is the outside address the router says it has, and
	// Router what that tells: "public" (it holds the public address: one
	// router), "double" (a private one: a modem or another router in front),
	// "carrier" (100.64.0.0/10: the carrier's shared address), "differs"
	// (another public one: the carrier's NAT, or a VPN on this computer),
	// "unknown" (it answered neither NAT-PMP nor UPnP).
	RouterExternalIP string `json:"routerExternalIP,omitempty"`
	Router           string `json:"router"`
	// Port is this computer's port outside TCP 443 is sent to; PortHolder
	// the program holding 443 here when another does, Port then a free one.
	Port       int    `json:"port"`
	PortHolder string `json:"portHolder,omitempty"`
	Container  bool   `json:"container,omitzero"`
	// TailscaleUnusable says the measure found Tailscale can't be used here
	// (its control unreachable, or its sign-in failing): the ways round a
	// carrier's shared address or a line that blocks inbound 443 then leave
	// it out and name the ones left (ownDomainWaysRound).
	TailscaleUnusable bool `json:"tailscaleUnusable,omitzero"`
}

// ownDomainWaysRound are the ways round a port forward that can't work — the
// carrier's shared address (CGNAT), a line that blocks inbound 443 — as the
// measure leaves them: the built-in Tailscale where it can be used, the
// person's own Cloudflare tunnel, and a small VPS with frp where Tailscale
// can't (the web's hand-off text says the same, ownDomainPrompt.ts).
func ownDomainWaysRound(facts ownDomainFacts) string {
	if facts.TailscaleUnusable {
		return "the person's own Cloudflare tunnel or a small VPS with frp (Tailscale can't be used here)"
	}
	return "the built-in Tailscale (action tailscale) or the person's own Cloudflare tunnel"
}

// measureOwnDomainFacts reads the facts beside a reach measure: the public
// addresses it found, and the router's outside address from its probe.
func measureOwnDomainFacts(reach serverReach, routerExternalIP string) ownDomainFacts {
	facts := ownDomainFacts{PublicIPv4: reach.PublicIPv4, IPv6: reach.IPv6, RouterExternalIP: routerExternalIP,
		Router: routerKind(routerExternalIP, reach.PublicIPv4), Container: reach.Container}
	if !reach.Container {
		facts.LocalIPv4 = portmap.LocalIPv4()
	}
	facts.Port, facts.PortHolder = ownDomainPort()
	return facts
}

// routerKind tells what the router's outside address says of the network.
func routerKind(routerIP, publicIP string) string {
	router, err := netip.ParseAddr(routerIP)
	if err != nil {
		return ownDomainRouterUnknown
	}
	switch {
	case netip.MustParsePrefix("100.64.0.0/10").Contains(router):
		return ownDomainRouterCarrier
	case router.IsPrivate() || router.IsLinkLocalUnicast():
		return ownDomainRouterDouble
	case publicIP != "" && router.String() != publicIP:
		return ownDomainRouterDiffers
	}
	return ownDomainRouterPublic
}

// ownDomainPort is the port of this computer outside 443 goes to for the
// certificate the server gets itself — the published one in a container;
// 443, or a free one beside it when another program holds 443 — and that
// program. It reads who listens there, binding nothing (a bind would ask
// Windows's firewall on the first run).
func ownDomainPort() (int, string) {
	if runningInContainer() {
		return addressForwardPort(0), ""
	}
	holder := portHolderOf(443)
	if holder.PID == 0 && holder.Program == "" || holder.PID == os.Getpid() {
		return 443, ""
	}
	for _, port := range []int{8443, 9443, 10443, 18443} {
		if other := portHolderOf(port); other.PID == 0 && other.Program == "" {
			return port, holder.String()
		}
	}
	return 8443, holder.String()
}

// ownDomainFactsOf are the facts for the settings' own address: measured,
// with its domain and, when it is served here already, its port.
func ownDomainFactsOf(tunnel *serverTunnel, reach serverReach, settings serverTunnelSettings) ownDomainFacts {
	facts := reach.OwnDomain
	if settings.Mode == serverTunnelOwnAddress {
		facts.Domain = hostOf(settings.Address)
		if port := tunnel.ownAddressTLSPort(settings); port > 0 {
			facts.Port, facts.PortHolder = addressForwardPort(port), ""
		}
	}
	return facts
}

// cloudflareProxyRanges are Cloudflare's published IPv4 ranges: a name that
// resolves there has its record proxied, which the authority's check can't
// pass (the record must be DNS only).
var cloudflareProxyRanges = []string{"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
	"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22"}

func cloudflareProxied(addresses []string) bool {
	for _, address := range addresses {
		ip, err := netip.ParseAddr(address)
		if err != nil {
			continue
		}
		for _, prefix := range cloudflareProxyRanges {
			if netip.MustParsePrefix(prefix).Contains(ip) {
				return true
			}
		}
	}
	return false
}

// ownDomainDiagnosis is what the server's check of the address says is left
// to do, for an agent finishing the DNS record and the port forward while
// the address doesn't open or its certificate wasn't got (failed); "" when
// nothing it can tell.
func ownDomainDiagnosis(check *serverAddressCheck, facts ownDomainFacts, failed bool) string {
	if check == nil {
		return ""
	}
	forward := fmt.Sprintf("outside TCP 443 to port %d of this computer", facts.Port)
	if facts.LocalIPv4 != "" {
		forward = fmt.Sprintf("outside TCP 443 to %s", net.JoinHostPort(facts.LocalIPv4, strconv.Itoa(facts.Port)))
	}
	switch {
	case check.Problem == "dns":
		return "The name doesn't resolve yet: add its A record with " + firstNonEmpty(facts.PublicIPv4, "this network's public IPv4") +
			" (DNS only, not proxied), then set the address again."
	case cloudflareProxied(check.Resolves):
		return "The name resolves to Cloudflare's proxy (" + strings.Join(check.Resolves, ", ") + "): turn the record's proxy off (DNS only) — " +
			"the certificate's check can't pass through it."
	case facts.PublicIPv4 != "" && !slices.Contains(check.Resolves, facts.PublicIPv4):
		return "The name resolves to " + strings.Join(check.Resolves, ", ") + ", not this server's public IPv4 " + facts.PublicIPv4 +
			": change its A record (and remove an AAAA record that points elsewhere)."
	case check.Problem == "unreachable" || check.Problem == "" && failed:
		if facts.Router == ownDomainRouterCarrier {
			return "The name points here, but the network is behind the carrier's shared address (CGNAT): no port forward reaches " +
				"it from outside. Use " + ownDomainWaysRound(facts) + " instead."
		}
		line := "The name points here; check the router's port forward (" + forward + ")"
		if facts.Router == ownDomainRouterDouble {
			line += ", on the modem in front too (double NAT), or put the modem in bridge mode"
		}
		return line + ", and that the line lets inbound 443 through."
	}
	return ""
}
