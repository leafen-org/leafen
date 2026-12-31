package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// leafen_remote_access lets an agent of the server's administrator see how
// remote access stands, turn on the built-in Tailscale (answering where the
// person signs in and allows it), and make an https address the server's own
// once the agent and the person made it reach the server — for an install
// whose screen hasn't been opened. Only an admin connection of a server
// administrator may use it.

type leafenMCPRemoteAccessInput struct {
	Action string `json:"action,omitempty" jsonschema:"status (the default) to see how remote access stands; tailscale to give the server a free public address with the person's own Tailscale account (answers where they log in and allow it); own_domain for what is left to open an https address of the person's own domain with the certificate the server gets itself — its DNS record and the router's port forward — with the values this server measured (its public and local addresses, the port, whether the router is behind a modem or the carrier's shared address) and what to keep; set_address, once you and the person have made an https address reach this server, to make it the server's address (with automatic_certificate, or certificate and key, when the server should take HTTPS itself) — the server checks it."`
	// For set_address.
	Address     string `json:"address,omitempty" jsonschema:"For set_address: the https address, such as https://wiki.example.com."`
	Certificate string `json:"certificate,omitempty" jsonschema:"For set_address: the address's certificate chain (PEM) when the server takes HTTPS itself; leave it out when your proxy does."`
	Key         string `json:"key,omitempty" jsonschema:"For set_address: the certificate's private key (PEM)."`
	Port        int    `json:"port,omitzero" jsonschema:"For set_address with a certificate or automatic_certificate: the port the server takes HTTPS on, 443 by default (in a container, for automatic_certificate, the server's own published port)."`
	// For set_address: the certificate the server gets and renews itself.
	AutomaticCertificate bool `json:"automatic_certificate,omitzero" jsonschema:"For set_address: true to have the server get and renew the address's certificate itself from Let's Encrypt (ACME, its TLS-ALPN challenge on the HTTPS port) and take HTTPS on port, with no certificate files: the name's DNS record must point at this server's public address and outside port 443 reach the port addressForwardPort names — the router's port forwarding and DNS stay yours and the person's; the server changes neither. Leave it out behind your own proxy."`
}

type leafenMCPRemoteAccessOutput struct {
	Mode  string `json:"mode"`
	State string `json:"state"`
	// What remote access waits for now, as the screen says it (server_tunnel_stage.go).
	Stage   string `json:"stage"`
	Address string `json:"address,omitempty"`
	// Off: the outside addresses the server was opened at all the same.
	ReachedFrom []serverReachedFrom `json:"reachedFrom,omitempty"`
	// Down or held: why, its kind and since when (server_tunnel_failure.go).
	Failure     string `json:"failure,omitempty"`
	FailureKind string `json:"failureKind,omitempty"`
	Since       int64  `json:"since,omitempty"`
	// Tailscale: where the person signs in and allows the public address
	// while the server waits, and the address once it's up.
	AddressCheck     *serverAddressCheck `json:"addressCheck,omitempty"`
	TailscaleLogin   string              `json:"tailscaleLogin,omitempty"`
	TailscaleAllow   string              `json:"tailscaleAllow,omitempty"`
	TailscaleAddress string              `json:"tailscaleAddress,omitempty"`
	// Your own address: how its certificate comes ("automatic", "own" or
	// none), the port of this computer outside port 443 goes to for it, and
	// a port it needed that another program holds.
	AddressCertificate string           `json:"addressCertificate,omitempty"`
	AddressForwardPort int              `json:"addressForwardPort,omitzero"`
	AddressPortHeld    *addressPortHeld `json:"addressPortHeld,omitempty"`
	// How live connections go at the address: by WebSockets, by plain requests
	// where a proxy stops those, or not at all (server_address_live.go).
	LiveConnections *serverLiveConnections `json:"liveConnections,omitempty"`
	// own_domain: the values the DNS record and the port forward take.
	OwnDomain    *ownDomainFacts `json:"ownDomain,omitempty"`
	Instructions string          `json:"instructions"`
}

func registerMCPRemoteAccessTool(server *mcp.Server, app core.App) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "leafen_remote_access", Title: "See and set remote access",
		Description: "For the server's administrator, on an agent connection as all the server's administration is (not an MCP token): how " +
			"remote access stands; the built-in Tailscale's free public address, with the addresses " +
			"to show the person to log in and allow it; or an https address you and the person made reach this server, which the server then checks.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input leafenMCPRemoteAccessInput) (*mcp.CallToolResult, leafenMCPRemoteAccessOutput, error) {
		authority, err := mcpAuthorityFromContext(ctx)
		if err != nil {
			return nil, leafenMCPRemoteAccessOutput{}, err
		}
		administrator, err := isAdministrator(app, authority.owner())
		if err != nil {
			return nil, leafenMCPRemoteAccessOutput{}, failedBecause(errMCPToolFailed, err)
		}
		if !administrator || authority.Scope < userKeyScopeAdmin {
			return nil, leafenMCPRemoteAccessOutput{}, errors.New("remote access is for the server's administrator, on a connection whose tools and organizations leave it everything")
		}
		return leafenMCPRemoteAccess(ctx, app, authority, input)
	})
}

func leafenMCPRemoteAccess(ctx context.Context, app core.App, authority mcpAuthority, input leafenMCPRemoteAccessInput) (*mcp.CallToolResult, leafenMCPRemoteAccessOutput, error) {
	settings, err := loadServerTunnelSettings(app)
	if err != nil {
		return nil, leafenMCPRemoteAccessOutput{}, err
	}
	if input.Action == "tailscale" {
		return leafenMCPTailscale(ctx, app)
	}
	if input.Action == "set_address" {
		next := serverTunnelSettings{Mode: serverTunnelOwnAddress, Address: strings.TrimRight(strings.TrimSpace(input.Address), "/")}
		if err := toolGoesOutside(ctx, app, authority, tunnelGoesTo(settings, next, "")...); err != nil {
			return nil, leafenMCPRemoteAccessOutput{}, err
		}
		return leafenMCPSetAddress(ctx, app, input)
	}
	if input.Action == "own_domain" {
		return leafenMCPOwnDomain(ctx, app, input)
	}
	tunnel := serverTunnelOf(app)
	status := tunnel.status(settings)
	if status.liveToLookAt() {
		tunnel.lookAtLiveConnections(ctx, status.LiveConnections.Address)
		status = tunnel.status(settings)
	}
	if status.Mode == serverTunnelTailscale {
		return nil, tailscaleMCPOutput(status), nil
	}
	output := leafenMCPRemoteAccessOutput{Mode: status.Mode, State: status.State, Stage: status.Stage, Address: status.URL, AddressCheck: status.AddressCheck,
		ReachedFrom: status.ReachedFrom, Failure: status.Failure, FailureKind: status.FailureKind, Since: status.Since,
		AddressCertificate: status.AddressCertificate, AddressForwardPort: status.AddressForwardPort, AddressPortHeld: status.AddressPortHeld,
		LiveConnections: status.LiveConnections,
		Instructions:    "Remote access is set in " + mcpScreen(mcpCallScreenLanguage(ctx, app), "serverAdmin", "serverRemoteAccess") + "."}
	if down := remoteAccessDownLine(status); down != "" {
		output.Instructions = down + " " + output.Instructions
	}
	if status.Mode == serverTunnelOff {
		output.Instructions = remoteAccessOffInstructions(status.ReachedFrom, status.Platform, status.Configured) + " " + output.Instructions
	}
	if status.Mode == serverTunnelQuick && status.URL != "" {
		// Where an address that stays comes from, by the network's measure (setup_address_way.go).
		way := serverAddressWayTailscale
		if authority, err := mcpAuthorityFromContext(ctx); err == nil {
			way = serverAddressWayFor(ctx, app, authority.owner())
		}
		output.Instructions = quickTunnelAddressNote(way) + " " + output.Instructions
	}
	output.Instructions = withLiveConnectionsNote(withOwnDomainDiagnosis(ctx, app, status, settings, output.Instructions), status.LiveConnections)
	// The address agents anywhere are given, as the screens show it.
	published := configuredPublicOrigin()
	if published == "" {
		published = status.URL
	}
	output.Instructions = withClaudeConnectorPortNote(output.Instructions, published)
	output.Instructions = withPlainAddressNote(output.Instructions, published, mcpScreen(mcpCallScreenLanguage(ctx, app), "serverAdmin", "serverRemoteAccess"))
	return nil, output, nil
}

// withClaudeConnectorPortNote adds to an answer what a Claude connector
// can't do at the address, if anything (connector_reach.go).
func withClaudeConnectorPortNote(instructions, address string) string {
	if note := claudeConnectorPortNote(address); note != "" {
		return instructions + " " + note
	}
	return instructions
}

// leafenMCPTailscale turns remote access to Tailscale and answers, within a
// few seconds, where the person signs in or allows the public address.
func leafenMCPTailscale(ctx context.Context, app core.App) (*mcp.CallToolResult, leafenMCPRemoteAccessOutput, error) {
	tunnel := serverTunnelOf(app)
	settings, err := loadServerTunnelSettings(app)
	if err != nil {
		return nil, leafenMCPRemoteAccessOutput{}, err
	}
	if settings.Mode != serverTunnelTailscale {
		settings.Mode, settings.Updated = serverTunnelTailscale, time.Now().UnixMilli()
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_server_tunnel}} ([[id]], [[mode]], [[updated]]) VALUES ('tunnel', 'tailscale', {:updated})
			ON CONFLICT ([[id]]) DO UPDATE SET [[mode]] = 'tailscale', [[updated]] = excluded.[[updated]]
		`).Bind(dbx.Params{"updated": settings.Updated}).Execute(); err != nil {
			return nil, leafenMCPRemoteAccessOutput{}, err
		}
		_ = tunnel.apply(settings)
	}
	status := tunnel.status(settings)
	for wait := 0; wait < 20 && status.TailscaleLogin == "" && status.TailscaleAllow == "" && status.State != serverTunnelStateOn; wait++ {
		select {
		case <-ctx.Done():
			return nil, tailscaleMCPOutput(status), nil
		case <-time.After(500 * time.Millisecond):
		}
		status = tunnel.status(settings)
	}
	return nil, tailscaleMCPOutput(status), nil
}

// tailscaleSeenByStatus is how the agent learns a Tailscale step is done:
// the server notices it, so the agent asks the server rather than the person.
const tailscaleSeenByStatus = "Don't wait for them to tell you: call this tool with status every few seconds, or read GET " +
	"/admin/tunnel through leafen_call with wait_seconds, which answers at the next stage — the server notices each step by itself — " +
	"and go on from what it answers."

func tailscaleMCPOutput(status serverTunnelStatus) leafenMCPRemoteAccessOutput {
	output := leafenMCPRemoteAccessOutput{Mode: status.Mode, State: status.State, Stage: status.Stage, Address: status.URL,
		TailscaleLogin: status.TailscaleLogin, TailscaleAllow: status.TailscaleAllow, TailscaleAddress: status.TailscaleAddress,
		Failure: status.Failure, FailureKind: status.FailureKind, Since: status.Since}
	switch down := remoteAccessDownLine(status); {
	case down != "":
		output.Instructions = down
	case status.State == serverTunnelStateOn:
		output.Instructions = "The server answers at its Tailscale address. Connections pass Tailscale but are decrypted on this server."
	case status.TailscaleLogin != "":
		// The agent opens Tailscale's pages itself and goes through them
		// (agent_outside_steps.go: every task goes through MCP, and the answer
		// had left a browserless agent asking them to
		// sign in and connect the server): one yes covers adding the server
		// and its public address, the next step's allowing; the person's
		// hand is signing in alone, said as that one step; and the agent
		// sees it done through status, the server noticing it, never
		// waiting to be told.
		output.Instructions = "Open tailscaleLogin " + agentInTheirBrowser + " — any browser works, their phone's too. " +
			"With a browser tool, left to do first: one question for a yes, in their language, carrying that this server joins their Tailscale " +
			"network and gets a public address (HTTPS and Funnel, the step after this one); then the one step left them is logging in to Tailscale " +
			"in your tab (or making an account there): a line carries that it is that one step, the page's buttons quoted as it names them, with " +
			"the place marked on a picture of it where you can, and everything after it you press, such as connecting this server. Without one, " +
			"the page you opened in their browser leaves them that same one step, then Tailscale's own button to connect this server — a line " +
			"carries just that, the same way. " +
			tailscaleSeenByStatus
	case status.TailscaleAllow != "":
		output.Instructions = "Open tailscaleAllow the same way: with a browser tool, allow this server a public address (HTTPS and Funnel) there " +
			"yourself once they've said yes to it (ask once if you haven't yet); without one, the page you opened in their browser leaves them " +
			"one step, its allow button, which you name as the page does. " + tailscaleSeenByStatus
	case status.Failure != "":
		output.Instructions = "Tailscale hasn't come up: " + status.Failure
	case status.Stage == tunnelStageCertificate:
		output.Instructions = "The public address is allowed; the server is getting its certificate from Tailscale. " + tailscaleSeenByStatus
	case status.Stage == tunnelStagePublishing:
		output.Instructions = "The address is open and its name is spreading through the public DNS, which takes a minute or two; " +
			"it is on once the name answers everywhere. " + tailscaleSeenByStatus
	default:
		output.Instructions = "Tailscale is starting. " + tailscaleSeenByStatus
	}
	return output
}

// leafenMCPSetAddress makes an https address the server's own — the last
// step an agent takes with the person when Tailscale can't be used — and
// answers what the server found there; with the certificate the server gets
// itself, once it has it or why it hasn't yet.
func leafenMCPSetAddress(ctx context.Context, app core.App, input leafenMCPRemoteAccessInput) (*mcp.CallToolResult, leafenMCPRemoteAccessOutput, error) {
	tunnel := serverTunnelOf(app)
	settings, err := setOwnAddress(app, input.Address, ownAddressHTTPS{Automatic: input.AutomaticCertificate,
		CertificatePEM: input.Certificate, KeyPEM: input.Key, Port: input.Port})
	if err != nil {
		output := leafenMCPRemoteAccessOutput{Instructions: "The address wasn't set: " + err.Error() + "."}
		if taken, ok := portTakenOf(err); ok {
			tunnel.notePortHeld(taken.Port, taken.Program)
			output.AddressPortHeld = &addressPortHeld{Port: taken.Port, Program: taken.Program}
			output.Instructions += " Nothing was changed; ask the person before stopping that program."
		}
		return nil, output, nil
	}
	_ = tunnel.apply(settings)
	status := tunnel.status(settings)
	// The certificate the server gets itself takes up to a minute or so.
	waits := 30
	if input.AutomaticCertificate {
		waits = 150
	}
	for wait := 0; wait < waits && ownAddressUnsettled(status, input.AutomaticCertificate); wait++ {
		select {
		case <-ctx.Done():
			wait = waits
		case <-time.After(300 * time.Millisecond):
		}
		status = tunnel.status(settings)
	}
	output := leafenMCPRemoteAccessOutput{Mode: status.Mode, State: status.State, Stage: status.Stage, Address: settings.Address,
		AddressCheck: status.AddressCheck, Failure: status.Failure, FailureKind: status.FailureKind,
		AddressCertificate: status.AddressCertificate, AddressForwardPort: status.AddressForwardPort, AddressPortHeld: status.AddressPortHeld,
		LiveConnections: status.LiveConnections,
		Instructions:    "The address is the server's now; it opens from outside, as on their phone (Leafen shows a QR). Left to do: that to the person."}
	switch {
	case status.FailureKind == tunnelFailurePortTaken:
		output.Instructions = "The address is set, but the server didn't take its port: " + status.Failure + " It stays down until that is done."
	case status.FailureKind == tunnelFailureCertificate:
		output.Instructions = "The address is set, but the server hasn't got its certificate yet: " + status.Failure
	case status.Failure != "":
		output.Instructions = "The address is set, but the server couldn't take HTTPS: " + status.Failure
	case status.Stage == tunnelStageCertificate || status.State == serverTunnelStateStarting:
		output.Instructions = "The address is set, and the server is getting its certificate from " + acmeIssuerShown() + ". " +
			"Call this tool with status in a few seconds, or read GET /admin/tunnel through leafen_call with wait_seconds."
	case status.AddressCheck != nil && status.AddressCheck.Problem != "":
		output.Instructions = "The address is set, but the server's check found a problem (" + status.AddressCheck.Problem +
			"): see addressCheck, fix it with the person, and set it again."
	}
	output.Instructions = withLiveConnectionsNote(withOwnDomainDiagnosis(ctx, app, status, settings, output.Instructions), status.LiveConnections)
	output.Instructions = withClaudeConnectorPortNote(output.Instructions, settings.Address)
	return nil, output, nil
}

// withLiveConnectionsNote adds what a proxy in front of the address does to
// live connections, where it stops them (server_address_live.go).
func withLiveConnectionsNote(instructions string, known *serverLiveConnections) string {
	if note := liveConnectionsNote(known); note != "" {
		return instructions + " " + note
	}
	return instructions
}

// withOwnDomainDiagnosis adds to an answer about an address whose
// certificate the server gets itself what its check says is still wrong
// with the DNS record or the port forward (server_address_own_domain.go).
func withOwnDomainDiagnosis(ctx context.Context, app core.App, status serverTunnelStatus, settings serverTunnelSettings, instructions string) string {
	failed := status.FailureKind == tunnelFailureCertificate
	if status.AddressCertificate != "automatic" || status.AddressCheck == nil || !failed && status.AddressCheck.Problem == "" {
		return instructions
	}
	tunnel := serverTunnelOf(app)
	facts := ownDomainFactsOf(tunnel, measureServerReach(ctx, tunnel, false), settings)
	if diagnosis := ownDomainDiagnosis(status.AddressCheck, facts, failed); diagnosis != "" {
		return instructions + " " + diagnosis
	}
	return instructions
}

// ownAddressUnsettled says whether set_address still waits: for the address's
// check, and with the certificate the server gets itself, for it to open or fail.
func ownAddressUnsettled(status serverTunnelStatus, automatic bool) bool {
	if status.Failure != "" {
		return false
	}
	if automatic && status.State != serverTunnelStateOn {
		return true
	}
	return status.AddressCheck == nil
}

// remoteAccessDownLine is what an agent is told while the chosen way doesn't
// answer — since when, why, and whether it comes back by itself — or while
// it waits for this computer's network to start; "" otherwise.
func remoteAccessDownLine(status serverTunnelStatus) string {
	since := ""
	if status.Since > 0 {
		since = " since " + time.UnixMilli(status.Since).UTC().Format("2006-01-02 15:04 UTC")
	}
	switch {
	case status.FailureKind == tunnelFailureOffline && status.State == serverTunnelStateStarting:
		return "Remote access waits" + since + " for this computer's network to start: " + status.Failure
	case status.FailureKind == tunnelFailureCertificateRenewal:
		return "The address is open, but its certificate couldn't be renewed yet: " + status.Failure
	case status.State != serverTunnelStateRetrying:
		return ""
	}
	line := "Remote access is down" + since + ": " + strings.TrimSpace(status.Failure)
	if !strings.HasSuffix(line, ".") {
		line += "."
	}
	switch status.FailureKind {
	case tunnelFailureToken, tunnelFailureCertificateElsewhere, tunnelFailureOutwardOff, tunnelFailurePortTaken:
		return line + " It stays down until that is done."
	case tunnelFailureCertificate:
		// Its words say what to look at and when it is asked again.
		return line
	case tunnelFailureOffline:
		return line + " Nothing needs doing; if it lasts, the server's own network or internet connection is what to look at."
	}
	return line + " The server tries again by itself, at once when its network comes back; if it lasts, look at the server's " +
		"internet connection first."
}
