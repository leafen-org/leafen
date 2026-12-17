package app

import (
	"context"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The way to an address from anywhere that the network's measure sends a
// first open to is one decision, the server's (serverAddressWay): the
// address screen goes by it (web RemoteAddressChoice reads the measure's
// way), and so does every text an agent is given for it — setup status's
// next step on the command line, and what leafen_remote_access says of a
// quick tunnel's lasting address. A company's server is offered its own
// address first, a closed network an address on the company's network, a
// server where Tailscale can't be used an address of the person's own made
// with an agent; elsewhere the person's own Tailscale, recommended — as also
// where no measure came (the screen's check cut or failed).

const (
	serverAddressWayTailscale = "tailscale"
	serverAddressWayCompany   = "company"
	serverAddressWayClosed    = "closed"
	serverAddressWayOwn       = "own"
)

// serverAddressWay is the way a measure, its Company read for the person
// asking, sends a first open to.
func serverAddressWay(reach serverReach) string {
	switch {
	case reach.Situation == reachSituationClosed:
		return serverAddressWayClosed
	case reach.Situation == reachSituationTailscale:
		return serverAddressWayOwn
	case reach.Company:
		return serverAddressWayCompany
	}
	return serverAddressWayTailscale
}

// serverAddressWayFor is that way for a person: the measure its texts go by
// (addressWayReach), and whether the server looks like a company's to them.
func serverAddressWayFor(ctx context.Context, app core.App, userID string) string {
	reach := addressWayReach(ctx, app)
	reach.Company = companyServer(app, accountEmailOf(app, userID))
	return serverAddressWay(reach)
}

// addressWayReach is the measure the way's texts for an agent go by: the
// last one, however old, at once — one older than a minute is taken again
// behind it for the next answer — and a new one waited for only where none
// was taken yet. The way changes only as the server's network does, and an
// answer that waited out the router's replies (some three seconds) once a
// minute slowed every command asked over the address step. The address
// screen measures for itself (readServerReachRoute): it lays its choices
// out once by the measure it is given.
func addressWayReach(ctx context.Context, app core.App) serverReach {
	if last, measured := lastServerReach(); measured {
		measureServerReachBehind(serverTunnelOf(app))
		return last
	}
	return measureServerReach(ctx, serverTunnelOf(app), false)
}

// accountEmailOf is an account's email; "" where it can't be read, the
// server then taken for a person's unless a company domain is verified.
func accountEmailOf(app core.App, userID string) string {
	// dropped read: the way an address step suggests only; unread, the server is taken for a person's
	if user, err := app.FindRecordById("users", userID); err == nil {
		return user.GetString("email")
	}
	return ""
}

// setupAddressFacts are what setup status's address step goes by.
type setupAddressFacts struct {
	// AddressWay is the way the network's measure sends a first open to,
	// while the address step is left and the network was measured; ""
	// without a measure.
	AddressWay string `json:"addressWay,omitempty"`
	// AddressTailscaleProblem is why Tailscale can't be used, where it can't.
	AddressTailscaleProblem string `json:"addressTailscaleProblem,omitempty"`
}

// setupAddressFactsFor reads them for the setup person, from the last
// measure, never waiting on one under way: the command's request measures
// first where none was taken (measureForAddressStep).
func setupAddressFactsFor(app core.App, owner string, stepsLeft []string) setupAddressFacts {
	if !slices.Contains(stepsLeft, "address") {
		return setupAddressFacts{}
	}
	reach, measured := lastServerReach()
	if !measured {
		return setupAddressFacts{}
	}
	reach.Company = companyServer(app, accountEmailOf(app, owner))
	facts := setupAddressFacts{AddressWay: serverAddressWay(reach)}
	if facts.AddressWay == serverAddressWayOwn {
		facts.AddressTailscaleProblem = reach.TailscaleProblem
	}
	return facts
}

// lastServerReach is the last measure, however old, without waiting on one
// under way; a server whose outside connections are off measures nothing
// and is on a closed network at once.
func lastServerReach() (serverReach, bool) {
	if outwardConnectionsOff() {
		return measureServerReach(context.Background(), nil, false), true
	}
	if last := reachLast.Load(); last != nil {
		return *last, true
	}
	return serverReach{}, false
}

// measureForAddressStep keeps the network measured while the setup person's
// address step is left, so the facts a command's answer carries say its way
// (addressWayReach): only the first measure is waited for.
func (keeper *setupKeeper) measureForAddressStep(app core.App, state setupState) {
	if state.SetupBy != "" && slices.Contains(state.stepsLeft(), "address") {
		addressWayReach(context.Background(), app)
	}
}

// measureWhileAsked measures, beside the answer, while a start's name waits
// for its person's yes, so that by then the address step it leads to has
// its way: the start said done on the yes doesn't wait out the router's
// replies (some three seconds where a router answers neither way).
func (keeper *setupKeeper) measureWhileAsked(app core.App) {
	measureServerReachBehind(serverTunnelOf(app))
}

// measuringForAddressStep is that measure beside a start's other work,
// waited for as the start is said done.
func (keeper *setupKeeper) measuringForAddressStep(app core.App) (wait func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runGuarded(app, "address step measure", func() { keeper.measureForAddressStep(app, keeper.read()) })
	}()
	return func() { <-done }
}

// setupAddressNext is setup status's next step while the address step is
// left, by the way the measure sends a first open to, as the screen offers
// it, each command named as it is typed here.
func setupAddressNext(facts setupAddressFacts) string {
	anywhere := "ask whether Leafen should open from anywhere (phones, people they work with and AI chat apps on the internet " +
		"reach it by an address of its own; for this computer alone it can wait). "
	address, later := leafenCommand("address --address https://…"), "  Later: "+leafenCommand("setup skip address")
	switch facts.AddressWay {
	case serverAddressWayCompany:
		return anywhere + "This looks like a company's server (a company mail domain, or an organization's domain verified here), so the " +
			"company's own address comes first: its domain and certificate, worked out with them (or the company's IT) where it fits in " +
			"the company's network, then: " + address + " (--cert and --key for the company's certificate). Tailscale works here too " +
			"(its free plan isn't for business use): " + leafenCommand("tailscale") + "." + later
	case serverAddressWayClosed:
		return "ask whether Leafen should open for people at the company (this server doesn't reach the internet, so it is on a closed " +
			"network: devices on the company's network reach it by an address of its own there; for this computer alone it can wait). " +
			"It takes a company address and the company's certificate — an internal DNS name, and a reverse proxy the IT team runs or " +
			"Leafen serving HTTPS itself with that certificate: " + address + " (--cert and --key for the certificate)." + later
	case serverAddressWayOwn:
		return anywhere + "Tailscale can't be used here (" + tailscaleProblemWords(facts.AddressTailscaleProblem) + "), so the address " +
			"is one of their own, made together: their own Cloudflare tunnel, a small VPS with frp, or their domain with the router's " +
			"port forward (--automatic-certificate has the server get its certificate). Weigh with them what each costs, exposes and " +
			"how long it lasts, ask before each change to their network, then: " + address + later
	}
	return anywhere + "Tailscale, recommended: " + leafenCommand("tailscale") + ". Their own domain: " + address + later
}

// tailscaleProblemWords says why Tailscale can't be used, as the address
// screen says it (web tailscaleReason).
func tailscaleProblemWords(problem string) string {
	switch problem {
	case "dns":
		return "Tailscale's name doesn't resolve"
	case "timeout":
		return "connecting to Tailscale timed out"
	case "intercepted":
		return "something in between intercepts the encrypted connection, such as a company proxy"
	case "refused":
		return "the connection is refused"
	case "answer":
		return "Tailscale answers unexpectedly"
	case "", "unreachable":
		return "Tailscale can't be reached"
	}
	return "Tailscale's login fails: " + problem
}

// quickTunnelAddressNote says what a quick tunnel's address is, as every
// screen showing one says it beside it (web QuickAddressNote): a temporary
// address, never a lasting one, and where one that stays comes from, by the
// way the network's measure sends a first open to.
func quickTunnelAddressNote(way string) string {
	lasting := "give the server the built-in Tailscale (action tailscale) or an https address of its own (set_address)"
	switch way {
	case serverAddressWayCompany:
		lasting = "give the server the company's own https address (set_address), as a company's server is offered first; the " +
			"built-in Tailscale (action tailscale) works too"
	case serverAddressWayClosed:
		lasting = "give the server an https address on the company's network (set_address)"
	case serverAddressWayOwn:
		lasting = "give the server an https address of its own (set_address): the person's own Cloudflare tunnel, a small VPS with frp, " +
			"or their domain with a port forward (action own_domain says what that takes here) — Tailscale can't be used here"
	}
	return "The address is a quick tunnel's, a temporary one: it changes each time Leafen starts again (after an " +
		"update or a restart) and when the tunnel is turned off and on, and agents, phones and links that use it then stop working. For an " +
		"address that stays, " + lasting + "."
}
