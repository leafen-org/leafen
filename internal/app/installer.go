package app

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	setupOpenModeEnvironment = "LEAFEN_SETUP_OPEN_MODE"
	setupOpenModeBackground  = "background"
	setupOpenModePrint       = "print"
	errorCodeSetupToken      = "LEAFEN_SETUP_TOKEN_FAILED"
)

func nativeInstaller(configuredMode string) func(core.App, *core.Record, string) error {
	mode := normalizedSetupOpenMode(configuredMode)

	return func(app core.App, _ *core.Record, baseURL string) error {
		configured, err := administratorConfigured(app)
		if err != nil {
			return fmt.Errorf("%s: %w", errorCodeSetupToken, err)
		}
		if configured {
			return nil
		}

		setupURL := setupLinkAt(app, baseURL)
		setupKeeperOf(app).servedAt(baseURL)
		opened := mode == setupOpenModeBackground && openSetupURLWithoutFocus(setupURL)

		if opened {
			fmt.Println("\nLeafen first-run setup opened in the background.")
		} else {
			fmt.Println("\nOpen the Leafen first-run setup URL in a browser:")
		}
		fmt.Println(setupURL)
		if elsewhere := setupLinkElsewhere(setupURL); elsewhere != "" {
			fmt.Println(elsewhere)
		}
		return nil
	}
}

// setupLinkElsewhere is the line that goes under a link naming this
// computer's loopback — the setup link of a server that listens on every
// interface with no public address (thisMachineURL), as the Docker image
// does, and the address a device code opens until the server has one of its
// own or knows its network's (setUpLinkAddress): how another computer or a
// phone opens it. A NAS's or a server's log
// and commands are mostly read on another computer — a container manager's
// log screen in a browser, a terminal over SSH — where 127.0.0.1 is that
// computer itself, and the server can't tell the address others reach it
// at (in a container it sees its own little network, not its host's): the
// line says which part to change, and nobody has to set an address for it.
// The server's log, `leafen setup link`, `leafen setup status` and
// `leafen account device-code` all give it. From the network of a server
// outside a container the setup asks no code; in a container that holds
// only in its first hours (setup_same_network.go). "" for a link at any
// other address, and in the desktop app's own commands, whose server is
// this computer's and the person's window on it.
func setupLinkElsewhere(link string) string {
	parsed, err := url.Parse(link)
	if err != nil || setupApp != nil {
		return ""
	}
	if ip := net.ParseIP(parsed.Hostname()); ip == nil || !ip.IsLoopback() {
		return ""
	}
	words := "From another computer or a phone, put this server's name or IP address in place of " + parsed.Hostname() + "."
	if strings.Contains(link, "/setup#code=") && !runningInContainer() {
		words += " From the same network it opens with no code."
	}
	return words
}

// setUpLinkAddress is the address a set-up server's links for a person's
// browser name — `leafen setup link`'s "log in at", the link of
// `leafen account device-code`, the import screen `leafen setup notion`
// gives: where address is this computer's loopback, which setupLinkElsewhere
// puts its line under, it is network, the address on the server's own
// network an administrator's browser last opened it at (setupNetworkAddress)
// — a NAS's LAN address, which phones and the other computers there open as
// it is, as a container's own host does — and with none, address, with its
// line. The setup link before the first administrator keeps this computer's:
// no administrator has opened the server anywhere yet.
func setUpLinkAddress(address, network string) string {
	if network == "" || setupLinkElsewhere(address) == "" {
		return address
	}
	return strings.TrimRight(network, "/")
}

// setupLinkAt is the setup link of a server serving at serveURL: the one it
// prints as it starts and the one `leafen setup link` prints
// (setup_link_command.go), the code after "#code=" where one is asked.
func setupLinkAt(app core.App, serveURL string) string {
	return strings.TrimRight(setupBaseURL(serveURL), "/") + "/setup" + setupLinkFragment(app)
}

// publishedPortEnvironment is the host side of a container's port mapping
// ("8091" or "127.0.0.1:8091"), which compose.yaml and run-self-hosted.sh
// pass in: the setup address is printed there, not at the port inside.
const publishedPortEnvironment = "LEAFEN_PUBLISHED_PORT"

// setupBaseURL is the address a person opens to set the server up: the
// public address the operator configured, as behind a reverse proxy or a
// NAS's port mapping; otherwise the address it serves on, as this machine
// opens it.
func setupBaseURL(serveURL string) string {
	if origin := configuredPublicOrigin(); origin != "" {
		return origin
	}
	return thisMachineURL(serveURL)
}

// thisMachineURL is the address the server serves on as this machine opens
// it: a server listening on every interface (0.0.0.0, as the Docker image
// does) is reached at 127.0.0.1, at the port it is published on when a
// container says so. The setup address, `leafen setup status`, the MCP
// address for agents here and device codes' links all take it, so they say
// the same port (2026-11-17: with LEAFEN_PORT=19030 the log said 19030 and
// setup status 8090, the port inside the container).
func thisMachineURL(serveURL string) string {
	parsed, err := url.Parse(serveURL)
	if err != nil || parsed.Host == "" {
		return serveURL
	}
	if ip := net.ParseIP(parsed.Hostname()); parsed.Hostname() == "" || (ip != nil && ip.IsUnspecified()) {
		host, port := "127.0.0.1", parsed.Port()
		if published := strings.TrimSpace(os.Getenv(publishedPortEnvironment)); published != "" {
			if mappedHost, mappedPort, splitErr := net.SplitHostPort(published); splitErr == nil {
				if mapped := net.ParseIP(mappedHost); mapped != nil && !mapped.IsUnspecified() {
					host = mappedHost
				}
				port = mappedPort
			} else if _, numberErr := strconv.Atoi(published); numberErr == nil {
				port = published
			}
		}
		if port != "" {
			parsed.Host = net.JoinHostPort(host, port)
		} else {
			parsed.Host = host
		}
	}
	return parsed.String()
}

func normalizedSetupOpenMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case setupOpenModeBackground:
		return setupOpenModeBackground
	case setupOpenModePrint:
		return setupOpenModePrint
	default:
		return setupOpenModePrint
	}
}

func openSetupURLWithoutFocus(setupURL string) bool {
	// macOS `open -g` was observed activating the default browser, and the
	// other supported platforms expose no portable app/window/tab-preserving
	// primitive. Keep the capability fail-closed until a platform-specific
	// implementation passes the exact focus guard.
	_ = setupURL
	return false
}
