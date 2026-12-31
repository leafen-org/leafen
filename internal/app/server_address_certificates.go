package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/mediadoor"
	"leafen.org/leafen/internal/sendroom"
)

// addressCertificates answers the handshakes of one HTTPS listener of the
// administrator's own addresses: the current address first, then earlier
// ones forwarding on the same port (server_address_forwarding.go), each by
// its kept certificate files or by the certificate the server got itself
// (server_address_acme.go), picked by the name the client asks for.
type addressCertificates struct {
	files []tls.Certificate
	// currentFile: the current address is served from its files, files[0];
	// currentAutomatic: it is served with the certificate the server gets
	// itself, by that name.
	currentFile      bool
	currentAutomatic string
	automatic        []string
	acme             *acmeManager
	// served is the certificate last served for the automatic names, kept
	// for the server's identity as it is renewed (server_identity_signing.go).
	served atomic.Pointer[x509.Certificate]
}

// loadAddressCertificates reads what the addresses are served with; the
// current one's files that can't be read stop it, an earlier one's are left out.
func loadAddressCertificates(app core.App, addresses []string, port int, events acmeEvents) (*addressCertificates, error) {
	certificates := &addressCertificates{}
	for index, address := range addresses {
		host := strings.ToLower(hostOf(address))
		if _, automatic := addressAutomaticPort(app, address); automatic {
			if index == 0 {
				certificates.currentAutomatic = host
			}
			if !slices.Contains(certificates.automatic, host) {
				certificates.automatic = append(certificates.automatic, host)
			}
			continue
		}
		dir := addressTLSDir(app, address)
		certificate, err := tls.LoadX509KeyPair(filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem"))
		if err == nil && certificate.Leaf == nil && len(certificate.Certificate) > 0 {
			certificate.Leaf, err = x509.ParseCertificate(certificate.Certificate[0])
		}
		if err != nil {
			if index == 0 {
				return nil, err
			}
			continue
		}
		if index == 0 {
			certificates.currentFile = true
			rememberServedCertificate(host, certificate.Certificate[0])
		}
		certificates.files = append(certificates.files, certificate)
	}
	if len(certificates.automatic) > 0 {
		manager, err := newACMEManager(app, certificates.automatic, port, events)
		if err != nil {
			return nil, err
		}
		certificates.acme = manager
	}
	return certificates, nil
}

func (certificates *addressCertificates) tlsConfig() *tls.Config {
	protocols := []string{"h2", "http/1.1"}
	if certificates.acme != nil {
		// The authority's challenge comes as its own protocol (RFC 8737).
		protocols = append(protocols, "acme-tls/1")
	}
	// A call's sound and pictures come by the same port (mediadoor).
	protocols = append(protocols, mediadoor.TURN)
	return &tls.Config{GetCertificate: certificates.certificateFor, NextProtos: protocols, MinVersion: tls.VersionTLS12}
}

// certificateFor picks the certificate for the name asked; one that asks
// for none, or for a name served here by neither way, is given the current
// address's, as a listener with certificates answers.
func (certificates *addressCertificates) certificateFor(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	if certificates.acme != nil && acmeChallengeHello(hello) {
		return certificates.acme.getCertificate(hello)
	}
	name := strings.ToLower(strings.TrimSuffix(hello.ServerName, "."))
	if name != "" {
		for index := range certificates.files {
			if certificates.files[index].Leaf.VerifyHostname(name) == nil {
				return &certificates.files[index], nil
			}
		}
	}
	if certificates.acme != nil && (slices.Contains(certificates.automatic, name) || !certificates.currentFile) {
		certificate, err := certificates.acme.getCertificate(hello)
		if err == nil && certificate != nil && certificate.Leaf != nil && certificates.served.Swap(certificate.Leaf) != certificate.Leaf {
			served := name
			if !slices.Contains(certificates.automatic, served) {
				served = certificates.automatic[0]
			}
			rememberServedCertificate(served, certificate.Certificate[0])
		}
		return certificate, err
	}
	if len(certificates.files) > 0 {
		return &certificates.files[0], nil
	}
	return nil, errors.New("no certificate is served here for " + name)
}

// manage gets and renews the certificate the server gets itself for the
// current address; an earlier address's, kept from when it was current, is
// served and renewed while it forwards, never got anew — an address that
// never got one had nobody reach it over HTTPS there.
func (certificates *addressCertificates) manage(ctx context.Context) error {
	if certificates.acme == nil {
		return nil
	}
	for _, name := range certificates.automatic {
		if name != certificates.currentAutomatic {
			go runGuarded(nil, "address certificate", func() { _, _ = certificates.acme.config.CacheManagedCertificate(ctx, name) })
		}
	}
	if certificates.currentAutomatic == "" {
		return nil
	}
	return certificates.acme.config.ManageAsync(ctx, []string{certificates.currentAutomatic})
}

func (certificates *addressCertificates) stop() {
	if certificates.acme != nil {
		certificates.acme.stop()
	}
}

// listenAddressTLS takes HTTPS on a port: on the server's own port through
// its listener (server_shared_port.go), on another by listening there on
// every interface — never one another program holds, which is said with
// the program (server_address_port_holder.go). held: that program isn't
// Leafen's own (an earlier address forwarding there, the server before an
// update), so the port isn't tried again by itself — taken the moment the
// other let it go, the other couldn't take it back.
func (tunnel *serverTunnel) listenAddressTLS(port int, config *tls.Config) (listener net.Listener, failure tunnelFailure, held bool) {
	listener, err := takeTLSPort(port, config)
	if err == nil {
		tunnel.notePortHeld(0, "")
		return listener, noTunnelFailure, false
	}
	if addressInUse(err) {
		holder := portHolderOf(port)
		tunnel.notePortHeld(port, holder.known())
		failure := failedTunnel(tunnelFailurePortTaken, (&errPortTaken{Port: port, Holder: holder.String()}).Error()+".")
		return nil, failure, !strings.Contains(strings.ToLower(holder.Program), "leafen")
	}
	return nil, failedTunnel(tunnelFailureOwnAddress, fmt.Sprintf("HTTPS couldn't be taken on port %d: %v", port, err)), false
}

// takeTLSPort listens for HTTPS on a port: the server's own through its
// listener, another on every interface.
func takeTLSPort(port int, config *tls.Config) (net.Listener, error) {
	if own := serverOwnPortNumber.Load(); own > 0 && int64(port) == own {
		conns, err := serverSharedPort.takeTLS(&net.TCPAddr{Port: port})
		if err != nil {
			return nil, err
		}
		return mediadoor.Split(tls.NewListener(conns, config)), nil
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("", strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	return mediadoor.Split(tls.NewListener(sendroom.Keep(listener), config)), nil
}

// addressPortHeld is a port another program holds, which the address
// needed, as the remote access screen says it: the program's name and pid,
// "" when they can't be read.
type addressPortHeld struct {
	Port    int    `json:"port"`
	Program string `json:"program"`
}

// notePortHeld keeps the port the address needed and the program holding
// it ("" when it can't be read), or forgets it (port 0).
func (tunnel *serverTunnel) notePortHeld(port int, program string) {
	tunnel.mu.Lock()
	defer tunnel.mu.Unlock()
	if port == 0 {
		tunnel.portHeld = nil
		return
	}
	tunnel.portHeld = &addressPortHeld{Port: port, Program: program}
}

// forwardingAddresses are the earlier addresses forwarding on a port with
// a certificate served here, for the listener there to answer too.
func forwardingAddresses(port int) []string {
	active := forwardingActive.Load()
	if active == nil {
		return nil
	}
	addresses := []string{}
	for _, forward := range *active {
		if forward.Kind == forwardKindTLS && forward.Port == port {
			addresses = append(addresses, forward.From)
		}
	}
	return addresses
}
