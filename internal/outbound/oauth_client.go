package outbound

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// An app may carry a registration of its own with a login's service, so that
// no administrator registers one: a public client (RFC 8252 8.4), which
// proves nothing of who uses it. Its ID, and the "secret" some services give a
// desktop program beside it, stand in the app's package for anyone to read,
// so such a login goes by PKCE and by addresses on the person's own computer
// alone, and only where the address its people log in at and the one that
// trades their code are of one service: with no secret to give, whoever is
// sent a code and its verifier has the account.

// PublicClient is the registration a login of an app's carries.
type PublicClient struct {
	ID string `json:"id"`
	// PublicSecret is what some services give a desktop program beside its ID
	// and ask back, though it is no secret: it is in the package too.
	PublicSecret string `json:"publicSecret,omitempty"`
	// Loopback is the name of the person's own computer the registration has:
	// 127.0.0.1 (the default), or localhost for a service that takes any port
	// of that name alone.
	Loopback string `json:"loopback,omitempty"`
}

// The names of the person's own computer a registration may have.
const (
	LoopbackIP   = "127.0.0.1"
	LoopbackName = "localhost"
)

// loginServices are services whose login has hosts of more than one domain.
// Hosts of one domain (publicsuffix) are one service without it.
var loginServices = [][]string{
	{"accounts.google.com", "oauth2.googleapis.com"},
}

// saysWho are the hosts that say in each answer whose it is (RFC 9207), so
// one that says nothing isn't theirs.
var saysWho = []string{"accounts.google.com"}

// OneService says whether two hosts are of one service's login: one host, two
// of one registered domain, or two of a service named in loginServices.
func OneService(a, b string) bool {
	a, b = plainHost(a), plainHost(b)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	for _, hosts := range loginServices {
		if slices.Contains(hosts, a) && slices.Contains(hosts, b) {
			return true
		}
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(a)
	other, otherErr := publicsuffix.EffectiveTLDPlusOne(b)
	return err == nil && otherErr == nil && domain == other
}

func plainHost(host string) string { return strings.ToLower(strings.TrimSuffix(host, ".")) }

// checkClient says what is wrong with the registration a login carries.
func checkClient(provider Provider) []string {
	client, problems := *provider.Client, []string{}
	add := func(format string, values ...any) {
		problems = append(problems, fmt.Sprintf("network.oauth %q "+format, append([]any{provider.Key}, values...)...))
	}
	printed := func(value string, most int) bool {
		return len(value) <= most && !strings.ContainsFunc(value, func(letter rune) bool { return letter <= ' ' || letter > '~' })
	}
	if client.ID == "" || !printed(client.ID, 255) {
		add("client.id is the ID the service gave the app's registration, up to 255 characters")
	}
	if !printed(client.PublicSecret, 255) {
		add("client.publicSecret is up to 255 characters")
	}
	if client.Loopback != "" && client.Loopback != LoopbackIP && client.Loopback != LoopbackName {
		add("client.loopback is %s or %s, as the registration has it", LoopbackIP, LoopbackName)
	}
	login, loginErr := url.Parse(provider.AuthorizeURL)
	token, tokenErr := url.Parse(provider.TokenURL)
	if loginErr == nil && tokenErr == nil && !OneService(login.Hostname(), token.Hostname()) {
		add("carries its registration (client), so its tokenUrl is of the service people log in at (authorizeUrl): %s and %s aren't one", login.Hostname(), token.Hostname())
	}
	if loginErr == nil && strings.Trim(plainHost(login.Hostname()), "abcdefghijklmnopqrstuvwxyz0123456789.-") != "" {
		// It is the end of the address the login comes back to.
		add("authorizeUrl's host is written in the letters a to z, digits, dots and hyphens")
	}
	for _, name := range []string{"request", "request_uri", "response_mode"} {
		if _, set := provider.AuthorizeParams[name]; set {
			add("authorizeParams %q isn't for a login that carries its registration", name)
		}
	}
	if slices.Contains(strings.Fields(strings.ToLower(provider.AuthorizeParams["prompt"])), "none") {
		add("authorizeParams prompt can't be none for a login that carries its registration: its person sees who logs in")
	}
	return problems
}

// Client is the registration a login goes by, and its tokens came from: they
// are renewed with that one too.
type Client struct {
	ID string `json:"id"`
	// Carried is the app's own, with the secret that is none (PublicClient);
	// otherwise it is one the administrator gave, whose secret stays among the
	// app's secrets.
	Carried bool   `json:"carried,omitempty"`
	Secret  string `json:"secret,omitempty"`
	// TokenURL is where its codes and tokens are traded, and nowhere else.
	TokenURL string `json:"tokenUrl"`
}

// CarriedClient is the registration a login carries, as its tokens keep it.
func (provider Provider) CarriedClient() Client {
	return Client{ID: provider.Client.ID, Carried: true, Secret: provider.Client.PublicSecret, TokenURL: provider.TokenURL}
}

// LoopbackHost is the name of the person's computer the registration has.
func (client PublicClient) LoopbackHost() string {
	if client.Loopback == LoopbackName {
		return LoopbackName
	}
	return LoopbackIP
}

// Asking is a login as its service is asked for it by the registration it
// carries: unless the app says otherwise, its person chooses the account, so
// none is connected with nothing shown.
func (provider Provider) Asking() Provider {
	if provider.AuthorizeParams["prompt"] != "" {
		return provider
	}
	params := map[string]string{"prompt": "select_account"}
	for name, value := range provider.AuthorizeParams {
		if value != "" {
			params[name] = value
		}
	}
	provider.AuthorizeParams = params
	return provider
}

var errAnotherAnswered = errors.New("another service answered the login")

// Answered checks who a login's answer says it is from (iss, RFC 9207): the
// service its person was sent to; and one that always says so has said it.
func (provider Provider) Answered(iss string) error {
	login, err := url.Parse(provider.AuthorizeURL)
	if err != nil {
		return err
	}
	if iss == "" {
		if slices.Contains(saysWho, plainHost(login.Hostname())) {
			return errAnotherAnswered
		}
		return nil
	}
	from, err := url.Parse(iss)
	if err != nil || from.Scheme != "https" || !OneService(from.Hostname(), login.Hostname()) {
		return errAnotherAnswered
	}
	return nil
}
