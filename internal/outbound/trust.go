package outbound

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
)

// A server of one's own often has a certificate no one known signed: one it
// made itself, or its company's. The administrator gives it for the one
// address it is at, and Leafen trusts it there beside those the server's
// system trusts: at no other address, nor where that address sends a call on
// to, nor for the proxy on the way. Everything else about a certificate holds
// as ever — its dates, and the address it is for —, and nothing turns the
// check off.

// Trust are certificates one address is trusted by beside the known ones, nil for none.
type Trust []*x509.Certificate

const (
	// TrustBytes and trustMost are the most of a certificate's text taken, and of certificates in it.
	TrustBytes = 48 << 10
	trustMost  = 10
)

// Why what an administrator gave as a certificate isn't taken.
const (
	TrustNone    = "none"    // there is no certificate in it that can be read
	TrustSecret  = "secret"  // there is a private key in it
	TrustSize    = "size"    // it is longer, or holds more, than is taken
	TrustExpired = "expired" // it ran out
	TrustEarly   = "early"   // it isn't valid yet
	TrustNames   = "names"   // it is a server's, for other addresses
)

// Untrusted is why a certificate isn't one to give for an address: Dates are
// when it ran out or begins, Names what it is for.
type Untrusted struct {
	Why   string
	Date  time.Time
	Names []string
}

func (no *Untrusted) Error() string {
	switch no.Why {
	case TrustSecret:
		return "there is a private key in it, which stays with the server it is of: give the certificate alone (-----BEGIN CERTIFICATE-----)"
	case TrustSize:
		return fmt.Sprintf("a certificate is at most %d KB of text, with up to %d certificates in it", TrustBytes>>10, trustMost)
	case TrustExpired:
		return "the certificate ran out on " + dated(no.Date)
	case TrustEarly:
		return "the certificate isn't valid before " + dated(no.Date)
	case TrustNames:
		return "the certificate " + isFor(no.Names)
	}
	return "there is no certificate in it: it is text that begins with -----BEGIN CERTIFICATE-----"
}

// ReadTrust reads the certificates of a PEM text, each once.
func ReadTrust(text string) (Trust, *Untrusted) {
	if len(text) > TrustBytes {
		return nil, &Untrusted{Why: TrustSize}
	}
	trust, rest := Trust{}, []byte(text)
	for {
		block, after := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = after
		if strings.Contains(block.Type, "PRIVATE KEY") {
			return nil, &Untrusted{Why: TrustSecret}
		}
		if block.Type != "CERTIFICATE" && block.Type != "TRUSTED CERTIFICATE" && block.Type != "X509 CERTIFICATE" {
			continue
		}
		certificate, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, &Untrusted{Why: TrustNone}
		}
		if !slices.ContainsFunc(trust, certificate.Equal) {
			trust = append(trust, certificate)
		}
	}
	switch {
	// One that doesn't read as PEM may still be a key pasted whole or in part.
	case strings.Contains(text, "PRIVATE KEY-----"):
		return nil, &Untrusted{Why: TrustSecret}
	case len(trust) == 0:
		return nil, &Untrusted{Why: TrustNone}
	case len(trust) > trustMost:
		return nil, &Untrusted{Why: TrustSize}
	}
	return trust, nil
}

// Text is the certificates as PEM, and nothing else that came with them.
func (trust Trust) Text() string {
	text := bytes.Buffer{}
	for _, certificate := range trust {
		_ = pem.Encode(&text, &pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw})
	}
	return text.String()
}

// Fits is why none of the certificates can vouch for a host now, nil where
// one can: an authority's says nothing of whose servers it signs (signs), and
// a server's own is for the addresses it names.
func (trust Trust) Fits(host string, now time.Time) *Untrusted {
	first := (*Untrusted)(nil)
	for _, certificate := range trust {
		no := (*Untrusted)(nil)
		switch {
		case now.After(certificate.NotAfter):
			no = &Untrusted{Why: TrustExpired, Date: certificate.NotAfter}
		case now.Before(certificate.NotBefore):
			no = &Untrusted{Why: TrustEarly, Date: certificate.NotBefore}
		case !signs(certificate) && certificate.VerifyHostname(host) != nil:
			no = &Untrusted{Why: TrustNames, Names: certificateNames(certificate)}
		}
		if no == nil {
			return nil
		}
		if first == nil {
			first = no
		}
	}
	return first
}

// signs says a certificate is an authority's, which signs those of servers. A
// server's own that openssl made with its defaults is marked as one too: it
// names the server's addresses, and doesn't say it signs any.
func signs(certificate *x509.Certificate) bool {
	return certificate.IsCA && (certificate.KeyUsage&x509.KeyUsageCertSign != 0 || len(certificateNames(certificate)) == 0)
}

// Shown is a certificate as an administrator reads it: whom it is of, who
// signed it where that is someone else, its last day, and its SHA-256, by
// which they tell it from another.
type Shown struct {
	Name        string    `json:"name"`
	By          string    `json:"by,omitempty"`
	Until       time.Time `json:"until"`
	Fingerprint string    `json:"fingerprint"`
}

// Shown are the certificates as an administrator reads them.
func (trust Trust) Shown() []Shown {
	shown := []Shown{}
	for _, certificate := range trust {
		sum := sha256.Sum256(certificate.Raw)
		pairs := strings.ToUpper(hex.EncodeToString(sum[:]))
		apart := []string{}
		for at := 0; at < len(pairs); at += 2 {
			apart = append(apart, pairs[at:at+2])
		}
		one := Shown{Name: calledIn(certificate), Until: certificate.NotAfter.UTC(), Fingerprint: strings.Join(apart, ":")}
		if !bytes.Equal(certificate.RawIssuer, certificate.RawSubject) {
			one.By = certificate.Issuer.CommonName
		}
		shown = append(shown, one)
	}
	return shown
}

// calledIn is what a certificate goes by: its own name, or the first address it is for.
func calledIn(certificate *x509.Certificate) string {
	if certificate.Subject.CommonName != "" {
		return certificate.Subject.CommonName
	}
	if names := certificateNames(certificate); len(names) > 0 {
		return names[0]
	}
	return certificate.Subject.String()
}

func certificateNames(certificate *x509.Certificate) []string {
	names := slices.Clone(certificate.DNSNames)
	for _, address := range certificate.IPAddresses {
		names = append(names, address.String())
	}
	return names
}

// by is a TLS set up to trust these certificates beside those it trusts already.
func (trust Trust) by(set *tls.Config) *tls.Config {
	if len(trust) == 0 {
		return set
	}
	if set == nil {
		set = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	set = set.Clone()
	roots := x509.NewCertPool()
	if set.RootCAs != nil {
		roots = set.RootCAs.Clone()
	} else if known, err := x509.SystemCertPool(); err == nil {
		roots = known
	}
	for _, certificate := range trust {
		roots.AddCert(certificate)
	}
	set.RootCAs = roots
	return set
}

// apart is a proxy as a call to an address with certificates of its own goes
// by it: one reached by TLS is met first by itself (met), by the certificates
// everyone's are judged by, and then spoken to as any other. The transport
// has one set of certificates for both.
func (trust Trust) apart(proxy *url.URL) (as *url.URL, met string) {
	if len(trust) == 0 || proxy == nil || proxy.Scheme != "https" {
		return proxy, ""
	}
	plain := *proxy
	plain.Scheme = "http"
	if proxy.Port() == "" {
		plain.Host = net.JoinHostPort(proxy.Hostname(), "443")
	}
	return &plain, proxy.Hostname()
}

// met is a connection to a proxy, by TLS where it is reached so.
func met(ctx context.Context, conn net.Conn, err error, proxy string) (net.Conn, error) {
	if err != nil || proxy == "" {
		return conn, err
	}
	secured := tls.Client(conn, &tls.Config{ServerName: proxy, MinVersion: tls.VersionTLS12})
	if err := secured.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, errors.New("the proxy's certificate isn't one to trust")
	}
	return secured, nil
}

// certificateNo is why a host's certificate wasn't taken, "" where that isn't
// what an error is of. mine says the address is one the administrator gives
// (settings), who can give its certificate too.
func (trust Trust) certificateNo(err error, host string, mine bool) string {
	if wrong := new(tls.CertificateVerificationError); !errors.As(err, &wrong) {
		return ""
	}
	invalid, names := x509.CertificateInvalidError{}, x509.HostnameError{}
	switch now := time.Now(); {
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired && now.Before(invalid.Cert.NotBefore):
		return "the certificate of " + host + " isn't valid before " + dated(invalid.Cert.NotBefore)
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "the certificate of " + host + " ran out on " + dated(invalid.Cert.NotAfter)
	case errors.As(err, &names):
		return "the certificate of " + host + " " + isFor(certificateNames(names.Certificate))
	case len(trust) > 0:
		if no := trust.Fits(host, now); no != nil {
			return "the certificate the administrator gave for " + host + " doesn't hold any more: " + no.Error()
		}
		return "the certificate of " + host + " isn't the one the administrator gave for it, nor signed by it or by anyone this server knows"
	case mine:
		return "no one this server knows signed the certificate of " + host +
			": the administrator can give the one to trust there, in Server admin › Apps › the app's outside connections"
	}
	return "no one this server knows signed the certificate of " + host
}

func dated(at time.Time) string { return at.UTC().Format("2 January 2006") }

// isFor says which addresses a certificate is for, of one that isn't for the address asked.
func isFor(names []string) string {
	switch {
	case len(names) == 0:
		return "names no address it is for (it has no subject alternative name)"
	case len(names) > 5:
		names = append(slices.Clone(names[:5]), "others")
	}
	return "is for " + strings.Join(names, ", ") + ", not for this address"
}
