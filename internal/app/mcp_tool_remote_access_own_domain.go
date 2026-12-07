package app

import (
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// leafen_remote_access's own_domain: what is left for an https address of
// the person's own domain whose certificate the server gets itself — the DNS
// record and the router's port forward — with the values this server
// measured, as the hand-off text the screen copies says it (web
// ownDomainPrompt.ts): the goal, the values, what to keep, the end check
// and the usual ways round when stuck, never a router's steps, so an agent
// finds its way on whatever router and network the person has.

// leafenMCPOwnDomain answers the guide for the address given or chosen.
func leafenMCPOwnDomain(ctx context.Context, app core.App, input leafenMCPRemoteAccessInput) (*mcp.CallToolResult, leafenMCPRemoteAccessOutput, error) {
	settings, err := loadServerTunnelSettings(app)
	if err != nil {
		return nil, leafenMCPRemoteAccessOutput{}, err
	}
	tunnel := serverTunnelOf(app)
	reach := measureServerReach(ctx, tunnel, false)
	facts := ownDomainFactsOf(tunnel, reach, settings)
	if domain := hostOf(strings.TrimSpace(input.Address)); domain != "" {
		facts.Domain = domain
	}
	status := tunnel.status(settings)
	return nil, leafenMCPRemoteAccessOutput{Mode: status.Mode, State: status.State, Stage: status.Stage, Address: status.URL,
		AddressCheck: status.AddressCheck, AddressCertificate: status.AddressCertificate, AddressForwardPort: facts.Port,
		AddressPortHeld: status.AddressPortHeld, OwnDomain: &facts, Instructions: ownDomainGuide(facts, reach.Internet)}, nil
}

// ownDomainGuide is the guide in the agent's words (English, as every answer is).
func ownDomainGuide(facts ownDomainFacts, internet bool) string {
	if !internet {
		return "This server doesn't reach the internet, so Let's Encrypt can't check the name: use the company's certificate " +
			"(set_address with certificate and key) or its own ACME authority, with the IT team."
	}
	domain := firstNonEmpty(facts.Domain, "the person's domain (ask them for it)")
	local := "this computer's local IP " + firstNonEmpty(facts.LocalIPv4, "(unknown: read it on the router's list of connected devices)")
	if facts.Container {
		local = "the host computer's local IP (this server runs in a container; read it on the host)"
	}
	lines := []string{
		"Goal: https://" + strings.TrimPrefix(domain, "https://") + " opens from anywhere on the internet at this Leafen server. The server gets and renews " +
			"its certificate itself from " + acmeIssuerShown() + "; two things are left: the domain's DNS record and the router's port forward.",
		"Values, as this server measured them: the public IPv4 " + firstNonEmpty(facts.PublicIPv4, "(unknown)") +
			ifSaid(facts.IPv6, ", the global IPv6 "+facts.IPv6) + "; " + local +
			fmt.Sprintf("; outside TCP 443 goes to port %d of it", facts.Port) +
			ifSaid(facts.PortHolder, fmt.Sprintf(" (443 here is held by %s, so port %d — give set_address port %d)", facts.PortHolder, facts.Port, facts.Port)) +
			"; the router: " + routerSaid(facts) + ".",
		"DNS: one A record for the domain with the public IPv4 (an AAAA record only with the global IPv6 above; remove one that points elsewhere). " +
			"On Cloudflare, turn the record's proxy off (DNS only): proxied, the certificate's check can't pass.",
		"Router: one port-forward rule, outside TCP 443 to that address and port. Whatever the router, find its port forwarding " +
			"(also called virtual server or NAT rule) on its admin page as it is; there is no list of steps to follow.",
		"Keep: the person logs in to the router and the DNS provider themselves — never take their passwords. Touch no other DNS " +
			"record, forwarding rule, firewall or setting. At the end say exactly what you changed; if you stop, remove what you added.",
		"End check: call this tool with action set_address, the address and automatic_certificate true" + ifSaid(portGiven(facts.Port), " and port "+portGiven(facts.Port)) +
			", then status until state is on — its failure and instructions say what is still wrong (the name, Cloudflare's proxy, the port forward). " +
			"Last, have the person open it on a phone on mobile data.",
		"When stuck — the usual cases; judge the rest: one router: forward on it, the person only logs in; a carrier modem in front of " +
			"the router (double NAT): forward on both, or put the modem in bridge mode — the person chooses; the carrier's shared address " +
			"(CGNAT): no forward reaches it — offer " + ownDomainWaysRound(facts) + "; a company or " +
			"school network run by IT: change nothing, write the request to IT with the values above and why; no browser tool: give the " +
			"person the values and what to do, in their words; the line blocks inbound 443 (the certificate keeps failing though the " +
			"forward is right): the carrier, or " + ownDomainWaysRound(facts) + ". Anything else: find a way within the goal and what to " +
			"keep, and ask the person only what you can't decide.",
	}
	return strings.Join(lines, "\n")
}

// routerSaid is what the router's outside address tells, in the guide's words.
func routerSaid(facts ownDomainFacts) string {
	switch facts.Router {
	case ownDomainRouterPublic:
		return "it holds the public IPv4 itself (its WAN address " + facts.RouterExternalIP + "), so one forward on it is enough"
	case ownDomainRouterDouble:
		return "its WAN address is " + facts.RouterExternalIP + ", a private one: a modem or another router is in front (double NAT)"
	case ownDomainRouterCarrier:
		return "its WAN address " + facts.RouterExternalIP + " is in the carrier's shared range (100.64.0.0/10): CGNAT, which no port forward gets through"
	case ownDomainRouterDiffers:
		return "its WAN address " + facts.RouterExternalIP + " isn't the public IPv4: the carrier's NAT (CGNAT), or this computer goes through a VPN"
	}
	return "unknown — it answered neither NAT-PMP nor UPnP; compare the WAN address on its admin page with the public IPv4: the same is one " +
		"router, a private one (192.168., 10., 172.16–31.) is double NAT, 100.64–127. is CGNAT"
}

// portGiven is the port set_address needs said, "" for 443 and a
// container's own port (the default there).
func portGiven(port int) string {
	if port == 443 || runningInContainer() {
		return ""
	}
	return fmt.Sprint(port)
}

func ifSaid(value, said string) string {
	if value == "" {
		return ""
	}
	return said
}
