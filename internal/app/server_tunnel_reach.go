package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/portmap"
)

// What the server measures of its network when Tailscale can't be used:
// whether it reaches the
// internet at all (a closed network uses a company address), whether it
// reaches Tailscale's control and why not, its public IPv4 and global IPv6,
// and whether its router opens ports by itself (only asked, nothing opened).
// The address choice changes its layout by these, and the text an agent is
// given carries them, so the agent starts from facts. A server whose outside
// connections are off (outward_connections.go) is on a closed network by its
// own setting and measures nothing: it says so at once (OutwardOff).

const (
	// reachInternetEnv and reachTailscaleEnv point the measures elsewhere,
	// to stand in a closed network or a blocked Tailscale in development.
	reachInternetEnv  = "LEAFEN_REACH_INTERNET_URLS"
	reachTailscaleEnv = "LEAFEN_REACH_TAILSCALE_URL"
	reachCacheFor     = time.Minute
	reachTimeout      = 6 * time.Second

	reachSituationClosed    = "closed"
	reachSituationTailscale = "tailscale"
	reachSituationOK        = "ok"
)

var defaultReachInternet = []string{"https://www.cloudflare.com/cdn-cgi/trace", "https://1.1.1.1/cdn-cgi/trace", "https://www.google.com/generate_204"}

const defaultReachTailscale = "https://controlplane.tailscale.com/key?v=88"

type serverReach struct {
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	Container  bool   `json:"container"`
	Internet   bool   `json:"internet"`
	PublicIPv4 string `json:"publicIPv4,omitempty"`
	IPv6       string `json:"ipv6,omitempty"`
	Tailscale  bool   `json:"tailscale"`
	// TailscaleProblem says why Tailscale can't be used: "dns", "timeout",
	// "intercepted" (someone in between answers TLS), "refused", "answer",
	// "unreachable", or the failure Tailscale's sign-in reported.
	TailscaleProblem string `json:"tailscaleProblem,omitempty"`
	NATPMP           bool   `json:"natpmp"`
	UPnP             bool   `json:"upnp"`
	Situation        string `json:"situation"`
	CheckedAt        int64  `json:"checkedAt"`
	// The server looks like a company's, which is offered its own address
	// first (server_tunnel_company.go); not part of the measure.
	Company bool `json:"company"`
	// Way is the way the measure sends a first open to, for the person
	// asking (serverAddressWay), which the address screen goes by.
	Way string `json:"way"`
	// OutwardOff says the server's outside connections are off, so nothing
	// was measured: the internet and Tailscale it may not reach, and its
	// router's port mapping, a way in from outside, isn't one it takes.
	OutwardOff bool `json:"outwardOff,omitzero"`
	// What an own domain's DNS record and port forward take, and what the
	// router's own outside address tells (server_address_own_domain.go).
	OwnDomain ownDomainFacts `json:"ownDomain"`
}

// reachLook is a measure under way: whoever asks for one meanwhile waits for
// it and goes by it.
type reachLook struct {
	done  chan struct{} // closed once reach is measured
	reach serverReach
}

// reachUnderWay, held by reachMu, is the one measure under way, or nil;
// reachLast, the last measure, is read without it, so an answer that goes by
// the last measure never waits on one under way.
var (
	reachMu       sync.Mutex
	reachUnderWay *reachLook
	reachLast     atomic.Pointer[serverReach]
)

func registerServerTunnelReachRoute(event *core.ServeEvent) {
	event.Router.GET(apiRoot+serverTunnelPath+"/reach", readServerReachRoute)
}

func readServerReachRoute(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	// The network answers in its own time; nothing is kept but in memory.
	giveTurnsBack(event.Request)
	reach := measureServerReach(event.Request.Context(), serverTunnelOf(event.App), event.Request.URL.Query().Get("fresh") == "1")
	if user, ok := authenticatedUser(event); ok {
		reach.Company = companyServer(event.App, user.GetString("email"))
	}
	reach.Way = serverAddressWay(reach)
	return event.JSON(http.StatusOK, reach)
}

// measureServerReach measures, or answers the measure of the last minute, or
// — a fresh one asked for too — the one under way: taken one after another,
// each of twelve people looking again at once on a network that didn't answer
// waited out the looks before theirs, half of them over half a minute. A
// measure under way goes on when whoever asked for it leaves, for those who
// wait for it with them.
//
// With the server's outside connections off it answers a closed network at
// once: measuring would only meet its own refusals and wait out the router's
// replies, some seconds the first run's address step showed as "Checking
// the network…" before it offered the company address.
func measureServerReach(ctx context.Context, tunnel *serverTunnel, fresh bool) serverReach {
	if outwardConnectionsOff() {
		return serverReach{OS: runtime.GOOS, Arch: runtime.GOARCH, Container: runningInContainer(), IPv6: portmap.GlobalIPv6(),
			TailscaleProblem: "unreachable", Situation: reachSituationClosed, CheckedAt: time.Now().UnixMilli(), OutwardOff: true}
	}
	if last := reachLast.Load(); !fresh && last != nil && time.Since(time.UnixMilli(last.CheckedAt)) < reachCacheFor {
		return *last
	}
	look := serverReachLook(tunnel)
	select {
	case <-look.done:
		return look.reach
	case <-ctx.Done():
		// Whoever asked left.
		if last := reachLast.Load(); last != nil {
			return *last
		}
		return serverReach{}
	}
}

// serverReachLook is the measure under way, or a new one begun.
func serverReachLook(tunnel *serverTunnel) *reachLook {
	reachMu.Lock()
	defer reachMu.Unlock()
	if reachUnderWay != nil {
		return reachUnderWay
	}
	look := &reachLook{done: make(chan struct{})}
	reachUnderWay = look
	go func() {
		defer func() {
			reachMu.Lock()
			reachUnderWay = nil
			reachMu.Unlock()
			close(look.done)
		}()
		runGuarded(nil, "reach measure", func() {
			look.reach = takeServerReach(tunnel)
			reachLast.Store(&look.reach)
		})
	}()
	return look
}

// takeServerReach looks at the network: at the internet, Tailscale and the
// router at once, reachTimeout at most.
func takeServerReach(tunnel *serverTunnel) serverReach {
	ctx, cancel := context.WithTimeout(context.Background(), reachTimeout)
	defer cancel()
	reach := serverReach{OS: runtime.GOOS, Arch: runtime.GOARCH, Container: runningInContainer(), IPv6: portmap.GlobalIPv6()}
	routerIP := ""
	var wait sync.WaitGroup
	wait.Add(3)
	// A defect in one look reads as not reached (panic_guard.go).
	go func() {
		defer wait.Done()
		runGuarded(nil, "internet reach", func() { reach.Internet, reach.PublicIPv4 = reachInternet(ctx) })
	}()
	go func() {
		defer wait.Done()
		runGuarded(nil, "Tailscale reach", func() { reach.Tailscale, reach.TailscaleProblem = reachTailscale(ctx) })
	}()
	go func() {
		defer wait.Done()
		runGuarded(nil, "router reach", func() { reach.NATPMP, reach.UPnP, routerIP = portmap.PortMapper{}.Probe(ctx) })
	}()
	wait.Wait()
	reach.OwnDomain = measureOwnDomainFacts(reach, routerIP)
	// Tailscale reached but its sign-in failing counts as not usable.
	if reach.Tailscale && tunnel != nil {
		tunnel.mu.Lock()
		failure, state := tunnel.failure.text, tunnel.state
		tunnel.mu.Unlock()
		if settings := serverTunnelChosen.Load(); settings != nil && settings.Mode == serverTunnelTailscale && state == serverTunnelStateRetrying && failure != "" {
			reach.Tailscale, reach.TailscaleProblem = false, failure
		}
	}
	reach.OwnDomain.TailscaleUnusable = !reach.Tailscale
	switch {
	case !reach.Internet:
		reach.Situation = reachSituationClosed
	case !reach.Tailscale:
		reach.Situation = reachSituationTailscale
	default:
		reach.Situation = reachSituationOK
	}
	reach.CheckedAt = time.Now().UnixMilli()
	return reach
}

// measureServerReachBehind takes a new measure behind whatever asked, for
// what answers next, unless the last is of the last minute or one is under
// way.
func measureServerReachBehind(tunnel *serverTunnel) {
	if last := reachLast.Load(); outwardConnectionsOff() || last != nil && time.Since(time.UnixMilli(last.CheckedAt)) < reachCacheFor {
		return
	}
	serverReachLook(tunnel)
}

func runningInContainer() bool {
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(mark); err == nil {
			return true
		}
	}
	return false
}

func reachURLs(env string, fallback []string) []string {
	urls := []string{}
	for _, part := range strings.Split(os.Getenv(env), ",") {
		if part = strings.TrimSpace(part); part != "" {
			urls = append(urls, part)
		}
	}
	if len(urls) == 0 {
		return fallback
	}
	return urls
}

// reachInternet says whether any of the well-known addresses answers over
// HTTPS, with the public IPv4 Cloudflare's trace names.
func reachInternet(ctx context.Context) (bool, string) {
	client := &http.Client{Timeout: reachTimeout}
	for _, address := range reachURLs(reachInternetEnv, defaultReachInternet) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			continue
		}
		response, err := client.Do(request)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		response.Body.Close()
		if response.StatusCode >= 500 {
			continue
		}
		ip := ""
		for _, line := range strings.Split(string(body), "\n") {
			if value, found := strings.CutPrefix(strings.TrimSpace(line), "ip="); found {
				if parsed := net.ParseIP(value); parsed != nil && parsed.To4() != nil {
					ip = parsed.String()
				}
			}
		}
		return true, ip
	}
	return false, ""
}

// reachTailscale says whether Tailscale's control answers, and why not.
func reachTailscale(ctx context.Context) (bool, string) {
	client := &http.Client{Timeout: reachTimeout}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(firstNonEmpty(os.Getenv(reachTailscaleEnv), defaultReachTailscale)), nil)
	if err != nil {
		return false, "unreachable"
	}
	response, err := client.Do(request)
	if err != nil {
		var dnsError *net.DNSError
		var unknownAuthority x509.UnknownAuthorityError
		var hostnameError x509.HostnameError
		var certificateError *tls.CertificateVerificationError
		var netError net.Error
		switch {
		case errors.As(err, &dnsError):
			return false, "dns"
		case errors.As(err, &unknownAuthority), errors.As(err, &hostnameError), errors.As(err, &certificateError):
			return false, "intercepted"
		case errors.As(err, &netError) && netError.Timeout():
			return false, "timeout"
		case strings.Contains(err.Error(), "refused") || strings.Contains(err.Error(), "reset"):
			return false, "refused"
		}
		return false, "unreachable"
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false, "answer"
	}
	return true, ""
}
