package outbound

import (
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
)

// The addresses a service's login goes by are Leafen's to ask for an app, and
// not the app's own: with a registration anyone can read (PublicClient) an app
// that asked them itself would have a person's tokens in its hands, or a code
// to have them type in. So no call of an app's goes to the hosts people log in
// at with the services most apps reach, nor to where a login it carries trades
// its codes, but for two: what stands there for anyone to read, and a token a
// program asks for itself with a secret or a key of its own, no person in it —
// asked in one spelling alone, for a service may read what Leafen would take
// for something else.

// loginHosts are where people log in at those services, and where the codes
// they come back with are traded, by each name of theirs that answers.
var loginHosts = []string{"accounts.google.com", "oauth2.googleapis.com", "oauth2.mtls.googleapis.com",
	"login.microsoftonline.com", "login.microsoftonline.us", "login-us.microsoftonline.com", "login.usgovcloudapi.net", "login.microsoftonline.de",
	"login.partner.microsoftonline.cn", "login.chinacloudapi.cn", "login.microsoft.com", "login.windows.net", "sts.windows.net", "login.live.com"}

// googleAPIs is the domain a calendar's and other services' APIs are asked at,
// and where codes were traded before oauth2.googleapis.com, which answers
// still: at /oauth2/v3/token and v4, by any name under the domain.
const (
	googleAPIs       = "googleapis.com"
	googleAPIsHost   = "www." + googleAPIs
	googleTokensRoot = "/oauth2/"
)

// earlierGoogleTokens says whether an address is one of those: the rest of the
// host is its services', and an app's to ask.
func earlierGoogleTokens(target *url.URL) bool {
	host := plainHost(target.Hostname())
	rest, under := strings.CutPrefix(plainPath(target), googleTokensRoot)
	return under && path.Base(rest) == "token" && (host == googleAPIs || strings.HasSuffix(host, "."+googleAPIs))
}

// Logins are what Leafen keeps to itself of the logins of an app's: TokenURLs
// are where those it carries trade their codes.
type Logins struct{ TokenURLs []string }

// programGrants are how a program asks for a token of its own, in the two ways
// a form writes them.
var programGrants = []string{"client_credentials", "urn:ietf:params:oauth:grant-type:jwt-bearer", "urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Ajwt-bearer"}

const grantType = "grant_type"

// LoginHost says whether a host is one people log in at.
func LoginHost(host string) bool { return slices.Contains(loginHosts, plainHost(host)) }

// keeps says whether an address is Leafen's to ask.
func (logins *Logins) keeps(target *url.URL) bool {
	if logins == nil {
		return false
	}
	if LoginHost(target.Hostname()) || earlierGoogleTokens(target) {
		return true
	}
	return slices.ContainsFunc(logins.TokenURLs, func(kept string) bool {
		own, err := url.Parse(kept)
		return err == nil && plainHost(own.Hostname()) == plainHost(target.Hostname()) && Port(own) == Port(target) && plainPath(own) == plainPath(target)
	})
}

// keepsHost says whether a socket's address is of a login Leafen keeps to
// itself: what goes through a socket isn't read, so the host decides alone.
func (logins *Logins) keepsHost(host string) bool {
	if logins == nil {
		return false
	}
	return LoginHost(host) || plainHost(host) == googleAPIsHost || slices.ContainsFunc(logins.TokenURLs, func(kept string) bool {
		own, err := url.Parse(kept)
		return err == nil && plainHost(own.Hostname()) == plainHost(host)
	})
}

// plainPath is an address's path however it is written.
func plainPath(address *url.URL) string {
	return strings.ToLower(strings.TrimSuffix(path.Clean("/"+address.Path), "/"))
}

// lets says why a request to such an address doesn't go, "" where it may.
func (logins *Logins) lets(target *url.URL, method string, headers http.Header, body []byte, sentOn bool) string {
	if !logins.keeps(target) {
		return ""
	}
	const own = "Leafen alone asks a login's own address (network.oauth); an app asks it only for a token of a program's own, "
	if sentOn {
		return own + "and is never sent on to it"
	}
	if target.RawQuery != "" || target.ForceQuery {
		return own + "with nothing after a ? in the address"
	}
	if (method == http.MethodGet || method == http.MethodHead) && len(body) == 0 {
		return ""
	}
	if method != http.MethodPost {
		return own + "by POST"
	}
	kind, params, err := mime.ParseMediaType(headers.Get("Content-Type"))
	charset, named := params["charset"]
	if err != nil || kind != "application/x-www-form-urlencoded" || len(params) > 1 || len(params) == 1 && !named || named && !strings.EqualFold(charset, "utf-8") ||
		headers.Get("Content-Encoding") != "" {
		return own + "in a form (application/x-www-form-urlencoded)"
	}
	if !asksAsProgram(string(body)) {
		return own + "with one grant_type: client_credentials or urn:ietf:params:oauth:grant-type:jwt-bearer"
	}
	return ""
}

// asksAsProgram reads a form strictly: one grant_type, written plainly, and
// one of programGrants; nothing that another reader might part otherwise.
func asksAsProgram(form string) bool {
	if strings.ContainsFunc(form, func(letter rune) bool { return letter <= ' ' || letter > '~' || letter == ';' }) {
		return false
	}
	grants := 0
	for pair := range strings.SplitSeq(form, "&") {
		name, value, _ := strings.Cut(pair, "=")
		read, err := url.QueryUnescape(name)
		if err != nil {
			return false
		}
		if name == grantType {
			if grants++; !slices.Contains(programGrants, value) {
				return false
			}
			continue
		}
		// Written another way it is still what a service may take for it.
		if strings.Contains(strings.ToLower(read), grantType) {
			return false
		}
	}
	return grants == 1
}
