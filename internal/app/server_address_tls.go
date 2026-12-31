package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/mediadoor"
)

// The administrator's own address served here, for when Tailscale can't be
// used: on a closed network with a company certificate, or behind port
// forwarding with no proxy, the server takes HTTPS itself on the chosen port
// — with a certificate and key the administrator gives, or with one it gets
// and renews itself (server_address_acme.go) — and hands the requests on to
// Leafen's own entrance. Without either the address is served by the
// administrator's own proxy (the "address" mode alone), and the server
// takes no port for it: an address saved that way stays that way, the
// certificate the server gets itself being chosen only by name. Set by the
// agent's settings tool, the command line or the screen; the server then
// checks the address — its name resolves, and what certificate answers
// there, until when, and whether this computer trusts it.

const (
	addressTLSFolder  = "address-tls"
	addressTLSPortKey = "port.json"
)

// serverAddressCheck is what the server found at its own address.
type serverAddressCheck struct {
	// Address is the address looked at; a check of another is never shown.
	Address   string   `json:"address"`
	CheckedAt int64    `json:"checkedAt"`
	Resolves  []string `json:"resolves,omitempty"`
	Names     []string `json:"names,omitempty"`
	NotAfter  int64    `json:"notAfter,omitzero"`
	Trusted   bool     `json:"trusted"`
	// Problem names what's wrong first: "dns" (the name doesn't resolve),
	// "unreachable", "name" (the certificate is for another name),
	// "expired", "untrusted" (this computer doesn't trust its issuer),
	// "elsewhere" (something other than this server answers there).
	Problem string `json:"problem,omitempty"`
}

// addressTLSDir is where an address's own certificate is kept, a folder per
// name, so an earlier address keeps its certificate while it forwards
// (server_address_forwarding.go).
func addressTLSDir(app core.App, address string) string {
	return filepath.Join(app.DataDir(), addressTLSFolder, strings.ToLower(hostOf(address)))
}

// addressTLSPort is the port the server takes HTTPS on with an address's
// own certificate, or the one it gets itself, 0 with neither.
func addressTLSPort(app core.App, address string) int {
	if hostOf(address) == "" {
		return 0
	}
	if port, automatic := addressAutomaticPort(app, address); automatic {
		return port
	}
	dir := addressTLSDir(app, address)
	if _, err := os.Stat(filepath.Join(dir, "cert.pem")); err != nil {
		return 0
	}
	kept := struct {
		Port int `json:"port"`
	}{}
	if data, err := os.ReadFile(filepath.Join(dir, addressTLSPortKey)); err == nil {
		_ = json.Unmarshal(data, &kept)
	}
	if kept.Port <= 0 || kept.Port > 65535 {
		return 443
	}
	return kept.Port
}

// addressCertificateKind says how an address's certificate comes:
// "automatic" (the server gets it), "own" (the administrator's files) or
// "" (their proxy serves it).
func addressCertificateKind(app core.App, address string) string {
	if _, automatic := addressAutomaticPort(app, address); automatic {
		return "automatic"
	}
	if addressTLSPort(app, address) > 0 {
		return "own"
	}
	return ""
}

// ownAddressHTTPS is how HTTPS is served at the administrator's own
// address: by their own proxy (neither of the two), with a certificate and
// key (PEM) they give, or with one the server gets itself (Automatic).
type ownAddressHTTPS struct {
	Automatic              bool
	CertificatePEM, KeyPEM string
	// Port is the port the server takes HTTPS on; 0 is 443, or for a
	// certificate the server gets itself in a container, the server's own
	// port (defaultAutomaticPort).
	Port int
}

// setOwnAddress makes an https address the server's own, served as https
// says. It refuses a certificate that doesn't cover the address's name, has
// expired or doesn't match its key, a certificate given with the automatic
// one, and a port another program holds (errPortTaken).
func setOwnAddress(app core.App, address string, https ownAddressHTTPS) (serverTunnelSettings, error) {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Path != "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return serverTunnelSettings{}, errors.New("give the address as https://your-domain")
	}
	if https.Port < 0 || https.Port > 65535 {
		return serverTunnelSettings{}, errors.New("give the port as a number from 1 to 65535")
	}
	dir := addressTLSDir(app, parsed.String())
	files := map[string][]byte{}
	switch {
	case https.Automatic && strings.TrimSpace(https.CertificatePEM) != "":
		return serverTunnelSettings{}, errors.New("give either a certificate and key, or the automatic certificate, not both")
	case https.Automatic:
		if net.ParseIP(parsed.Hostname()) != nil {
			return serverTunnelSettings{}, fmt.Errorf("%s gives certificates to domain names: give the address as https://your-domain", acmeIssuerName)
		}
		// Chosen again with no port (the screen gives none), it keeps the
		// port it was given before.
		port, kept := https.Port, addressAutomatic{Port: -1}
		if data, err := os.ReadFile(filepath.Join(dir, addressAutomaticFile)); err == nil && json.Unmarshal(data, &kept) == nil && port == 0 && kept.Port >= 0 {
			port = kept.Port
		} else if port == 0 {
			port = defaultAutomaticPort()
		}
		if err := ownAddressPortFree(app, port); err != nil {
			return serverTunnelSettings{}, err
		}
		files[addressAutomaticFile], _ = json.Marshal(addressAutomatic{Port: port})
	case strings.TrimSpace(https.CertificatePEM) != "":
		pair, err := tls.X509KeyPair([]byte(https.CertificatePEM), []byte(https.KeyPEM))
		if err != nil {
			return serverTunnelSettings{}, fmt.Errorf("the certificate and key don't go together: %w", err)
		}
		leaf, err := x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return serverTunnelSettings{}, err
		}
		if err := leaf.VerifyHostname(parsed.Hostname()); err != nil {
			return serverTunnelSettings{}, fmt.Errorf("the certificate isn't for %s", parsed.Hostname())
		}
		if time.Now().After(leaf.NotAfter) {
			return serverTunnelSettings{}, errors.New("the certificate has expired")
		}
		port := https.Port
		if port == 0 {
			port = 443
		}
		if err := ownAddressPortFree(app, port); err != nil {
			return serverTunnelSettings{}, err
		}
		files["cert.pem"], files["key.pem"] = []byte(https.CertificatePEM), []byte(https.KeyPEM)
		files[addressTLSPortKey], _ = json.Marshal(map[string]int{"port": port})
	}
	if len(files) > 0 {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return serverTunnelSettings{}, err
		}
	}
	for _, name := range []string{"cert.pem", "key.pem", addressTLSPortKey, addressAutomaticFile} {
		if data, ok := files[name]; ok {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
				return serverTunnelSettings{}, err
			}
		} else if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return serverTunnelSettings{}, err
		}
	}
	updated := time.Now().UnixMilli()
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_server_tunnel}} ([[id]], [[mode]], [[address]], [[updated]]) VALUES ('tunnel', 'address', {:address}, {:updated})
		ON CONFLICT ([[id]]) DO UPDATE SET [[mode]] = 'address', [[address]] = excluded.[[address]], [[updated]] = excluded.[[updated]]
	`).Bind(dbx.Params{"address": parsed.String(), "updated": updated}).Execute(); err != nil {
		return serverTunnelSettings{}, err
	}
	return loadServerTunnelSettings(app)
}

// ownAddressPortFree refuses a port another program holds; the server's own
// port (0, or the one it serves on), and one the address served now already
// takes, are the server's.
func ownAddressPortFree(app core.App, port int) error {
	if port == 0 || int64(port) == serverOwnPortNumber.Load() {
		return nil
	}
	current, err := loadServerTunnelSettings(app)
	if err != nil {
		return err
	}
	if current.Mode == serverTunnelOwnAddress && addressTLSPort(app, current.Address) == port {
		return nil
	}
	err = portTakenElsewhere(port)
	// A Leafen program holding it is this server, or one forwarding an
	// earlier address of it there: the running server takes it over.
	if taken, ok := portTakenOf(err); ok && strings.Contains(strings.ToLower(taken.Holder), "leafen") {
		return nil
	}
	return err
}

// runOwnAddressTLS takes HTTPS on the address's port until the tunnel ends,
// saying why it stopped — with the certificate the server gets itself, open
// once it has one, and down while it can't get it, asking again on its own.
func (tunnel *serverTunnel) runOwnAddressTLS(ctx context.Context, settings serverTunnelSettings) tunnelFailure {
	port := addressTLSPort(tunnel.app, settings.Address)
	host := strings.ToLower(hostOf(settings.Address))
	_, automatic := addressAutomaticPort(tunnel.app, settings.Address)
	// Earlier addresses forwarding on the same port answer here too, picked by name.
	var certificates *addressCertificates
	certificates, err := loadAddressCertificates(tunnel.app, append([]string{settings.Address}, forwardingAddresses(port)...), port,
		tunnel.acmeEventsFor(settings.Address, port, func() bool { return certificates != nil && certificates.acme != nil && certificates.acme.ready(host) }))
	if err != nil {
		return failedTunnel(tunnelFailureOwnAddress, "The address's certificate couldn't be read: "+err.Error())
	}
	defer certificates.stop()
	listener, failure, held := tunnel.listenAddressTLS(port, certificates.tlsConfig())
	if !failure.empty() {
		if held {
			// Down until the address is applied again or another way is chosen.
			tunnel.set(serverTunnelStateRetrying, "", failure)
			<-ctx.Done()
		}
		return failure
	}
	local, err := url.Parse(tunnel.localURL)
	if err != nil {
		listener.Close()
		return failedTunnel(tunnelFailureOwnAddress, err.Error())
	}
	server := &http.Server{Handler: ownAddressProxy(local), ReadHeaderTimeout: 30 * time.Second}
	mediadoor.Secured(server)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	switch {
	case !automatic:
		tunnel.set(serverTunnelStateOn, settings.Address, noTunnelFailure)
	default:
		if err := certificates.manage(ctx); err != nil {
			_ = server.Close()
			return failedTunnel(tunnelFailureCertificate, acmeFailureText(host, err, port))
		}
		if certificates.acme.ready(host) {
			tunnel.set(serverTunnelStateOn, settings.Address, noTunnelFailure)
		}
	}
	select {
	case <-ctx.Done():
		_ = server.Close()
		return failedTunnel(tunnelFailureOwnAddress, "The address stopped.")
	case err := <-served:
		return failedTunnel(tunnelFailureOwnAddress, "HTTPS on the address stopped: "+err.Error())
	}
}

// acmeEventsFor follows the certificate the server gets itself for its
// address: one kept from before opens it as it is taken up, getting one
// shows as its stage, getting it opens the address and
// checks it again, and not getting it says why — the address down while no
// certificate serves it, open with the failure beside it while the one it
// has still does.
func (tunnel *serverTunnel) acmeEventsFor(address string, port int, ready func() bool) acmeEvents {
	host := strings.ToLower(hostOf(address))
	return acmeEvents{
		cached: func(names []string) {
			if slices.Contains(names, host) && ready() {
				tunnel.set(serverTunnelStateOn, address, noTunnelFailure)
			}
		},
		obtaining: func(name string) {
			if name == host {
				tunnel.setFetchingCertificate(true)
			}
		},
		obtained: func(name string) {
			if name != host {
				return
			}
			tunnel.setFetchingCertificate(false)
			// What was checked before it came is gone: the address is checked again with it.
			tunnel.mu.Lock()
			tunnel.addressCheck = nil
			tunnel.mu.Unlock()
			tunnel.set(serverTunnelStateOn, address, noTunnelFailure)
			tunnel.checkAddressSoon(address)
		},
		failed: func(name string, renewal bool, err error) {
			if name != host {
				return
			}
			tunnel.setFetchingCertificate(false)
			if ready() {
				tunnel.set(serverTunnelStateOn, address, failedTunnel(tunnelFailureCertificateRenewal, acmeFailureText(host, err, port)))
				return
			}
			tunnel.set(serverTunnelStateRetrying, "", failedTunnel(tunnelFailureCertificate, acmeFailureText(host, err, port)))
		},
	}
}

// setFetchingCertificate says the address's certificate is being got, for its stage.
func (tunnel *serverTunnel) setFetchingCertificate(fetching bool) {
	tunnel.mu.Lock()
	changed := tunnel.addressCertificateFetching != fetching
	tunnel.addressCertificateFetching = fetching
	tunnel.mu.Unlock()
	if changed {
		noteServerSettingsChangedSoon(tunnel.app)
	}
}

func hostOf(address string) string {
	if parsed, err := url.Parse(address); err == nil {
		return parsed.Hostname()
	}
	return ""
}

// ownAddressProxy hands requests taken on the address to Leafen's entrance
// with the person's own address (server_tunnel_door.go).
func ownAddressProxy(local *url.URL) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(local)
	proxy.FlushInterval, proxy.Transport = -1, entranceTransport
	base := proxy.Director
	proxy.Director = func(request *http.Request) {
		client := ""
		if host, _, err := net.SplitHostPort(request.RemoteAddr); err == nil {
			client = host
		}
		base(request)
		request.Header.Set("X-Forwarded-Proto", "https")
		request.Header.Del(tunnelClientAddressHeader)
		request.Header.Del("Cf-Connecting-Ip")
		if client != "" {
			request.Header.Set(tunnelClientAddressHeader, client)
		}
		request.Header.Set(tunnelDoorHeader, tunnelDoorSecret)
	}
	return proxy
}

// checkOwnAddress looks at the address from here: whether its name
// resolves, the certificate that answers on its port, and — given this
// server's data epoch — whether it is this server that answers there. A
// certificate alone isn't the address working: Cloudflare's edge holds one
// for a name whose tunnel isn't connected and answers it with its own error
// (2026-12-02: an own domain read "checked" while it answered 530).
func checkOwnAddress(ctx context.Context, address, epoch string) serverAddressCheck {
	check := serverAddressCheck{Address: address, CheckedAt: time.Now().UnixMilli()}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" {
		check.Problem = "dns"
		return check
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupHost(ctx, parsed.Hostname())
	if err != nil || len(addresses) == 0 {
		check.Problem = "dns"
		return check
	}
	check.Resolves = addresses
	port := parsed.Port()
	if port == "" {
		port = "443"
	}
	dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 8 * time.Second},
		Config: &tls.Config{ServerName: parsed.Hostname(), InsecureSkipVerify: true}}
	conn, err := outwardDial(dialer.DialContext)(ctx, "tcp", net.JoinHostPort(parsed.Hostname(), port))
	if err != nil {
		check.Problem = "unreachable"
		return check
	}
	defer conn.Close()
	certificates := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certificates) == 0 {
		check.Problem = "unreachable"
		return check
	}
	leaf := certificates[0]
	check.Names, check.NotAfter = leaf.DNSNames, leaf.NotAfter.UnixMilli()
	intermediates := x509.NewCertPool()
	for _, certificate := range certificates[1:] {
		intermediates.AddCert(certificate)
	}
	_, verifyErr := leaf.Verify(x509.VerifyOptions{DNSName: parsed.Hostname(), Intermediates: intermediates})
	check.Trusted = verifyErr == nil
	switch {
	case leaf.VerifyHostname(parsed.Hostname()) != nil:
		check.Problem = "name"
	case time.Now().After(leaf.NotAfter):
		check.Problem = "expired"
	case !check.Trusted:
		check.Problem = "untrusted"
	case epoch != "":
		// Its own error page, another program behind the proxy, a sign-in in
		// front of it: whatever answers isn't this server. Nothing answering
		// the request at all is left unsaid, as the certificate came.
		if reaches, known := addressAnswersAs(ctx, address, epoch); known && !reaches {
			check.Problem = "elsewhere"
		}
	}
	return check
}

// checkAddressSoon checks the own address a moment after it applies, for
// the screen and the agent's tool, and again while its name doesn't resolve,
// it doesn't answer or another answers — a server started before its network
// was there finds it once the network is (server_tunnel_retry.go), a tunnel
// connected later once it is — until it does or another address applies.
func (tunnel *serverTunnel) checkAddressSoon(address string) {
	tunnel.mu.Lock()
	tunnel.addressCheckRound++
	round := tunnel.addressCheckRound
	tunnel.mu.Unlock()
	look := func(ctx context.Context) {
		wait, network := time.Second, lookTunnelNetwork()
		for {
			cameBack, ended := waitTunnelRetry(ctx, wait, network)
			if ended {
				return
			}
			epoch := ""
			if tunnel.app != nil {
				epoch = currentDataEpoch(tunnel.app)
			}
			check := checkOwnAddress(ctx, address, epoch)
			// Said together: a proxy may answer there and stop live connections.
			if tunnel.app != nil && check.answers() {
				tunnel.lookAtLiveConnections(ctx, address)
			}
			tunnel.mu.Lock()
			current := tunnel.addressCheckRound == round
			turned := current && (tunnel.addressCheck == nil || tunnel.addressCheck.Problem != check.Problem)
			if current {
				tunnel.addressCheck = &check
			}
			tunnel.mu.Unlock()
			// An administrator's open remote access says what it found (server_settings_follow.go).
			if turned {
				noteServerSettingsChangedSoon(tunnel.app)
			}
			// A name that doesn't resolve, an address that doesn't answer or
			// answers as another may be the network's, or a tunnel or proxy
			// still being set up; what answered as this server stands.
			if !current || check.answers() {
				return
			}
			if wait = min(max(wait*2, tunnelRetryFirst), tunnelRetryMost); cameBack {
				wait = tunnelRetryFirst
			}
			network = lookTunnelNetwork()
		}
	}
	if tunnel.app == nil {
		go runGuarded(nil, "own address check", func() { look(context.Background()) })
		return
	}
	serverBackgroundOf(tunnel.app).run("own address check", look)
}

// ownAddressTLSPort is the port the server takes HTTPS on for its own
// address, 0 behind the administrator's proxy or in another mode.
func (tunnel *serverTunnel) ownAddressTLSPort(settings serverTunnelSettings) int {
	if settings.Mode != serverTunnelOwnAddress || tunnel.app == nil {
		return 0
	}
	return addressTLSPort(tunnel.app, settings.Address)
}

// addressCheckOf is the check of the address the settings name — the
// administrator's own, or their own Cloudflare tunnel's once it connects —
// none while another address's check is all there is (the screen may read a
// setting the server hasn't applied yet).
func (tunnel *serverTunnel) addressCheckOf(settings serverTunnelSettings) *serverAddressCheck {
	if settings.Mode != serverTunnelOwnAddress && settings.Mode != serverTunnelToken ||
		tunnel.addressCheck == nil || tunnel.addressCheck.Address != settings.Address {
		return nil
	}
	return tunnel.addressCheck
}
