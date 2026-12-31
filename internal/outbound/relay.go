package outbound

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

// The relay's bounds (docs/apps.md "Reaching outside"): 1 MB a request, 5 MB
// an answer, 30 seconds, three redirects each checked again.
const (
	MaxRequestBytes  = 1 << 20
	MaxResponseBytes = 5 << 20
	Timeout          = 30 * time.Second
	MaxRedirects     = 3
)

var (
	secretPattern = regexp.MustCompile(`\{\{secret:([A-Z][A-Z0-9_]{0,63})\}\}`)
	oauthPattern  = regexp.MustCompile(`\{\{oauth:(` + namedKey + `(?:` + nameApart + namedAs + `)?)\}\}`)
	// droppedHeaders are the headers a relay never passes, either way.
	droppedHeaders = map[string]bool{
		"host": true, "connection": true, "content-length": true, "transfer-encoding": true, "upgrade": true,
		"keep-alive": true, "te": true, "trailer": true, "forwarded": true, "proxy-authorization": true,
		"proxy-connection": true, "set-cookie": true,
	}

	// Lookups and dials, replaceable where a check needs a synthetic network.
	lookup = net.DefaultResolver.LookupNetIP
	dial   = (&net.Dialer{Timeout: 10 * time.Second}).DialContext // outward: only what DialContext let through
	// tlsConfig is the relay's TLS, replaceable where a check serves its own certificate.
	tlsConfig *tls.Config
)

// Entry is one address an app's manifest lists to reach through Leafen, and
// the administrator approved with the app: scheme, host (or "*." and a
// domain, for a service that gives each customer a site of its own), port
// and a path prefix; the secrets, sign-ins and credentials it may carry;
// and whether it may reach the private network.
type Entry struct {
	URL            string
	Secrets        []string
	OAuth          []string
	Credentials    []string
	PrivateNetwork bool
	// Setting is the address of the administrator's it is at, "" for the
	// manifest's own, and Trust the certificates given for it (trust.go).
	Setting string
	Trust   Trust
	// May is what an administrator lets be done at an address of a list of
	// theirs (listed.go), nil for any other, where a call does all it can.
	May []string
	// Emails says people's email addresses may go to it (people.go).
	Emails bool
}

// Request is what an app asks the relay to send.
type Request struct {
	Method     string            `json:"method"`
	URL        string            `json:"url"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       string            `json:"body,omitempty"`
	BodyBase64 bool              `json:"bodyBase64,omitzero"`
	// TimeoutSeconds is how long the call may take, 1 to Timeout, nil for as
	// long as any may; and Redirects false answers a redirect as it is,
	// rather than what is where it leads.
	TimeoutSeconds *int  `json:"timeoutSeconds,omitempty"`
	Redirects      *bool `json:"redirects,omitempty"`
	// People are those whose email addresses Leafen writes where the body
	// mentions them, by their IDs (people.go).
	People []string `json:"people,omitempty"`
}

// lasts is how long a call may take.
func (asked Request) lasts(call Call) time.Duration {
	_, lasts := call.bounds()
	if asked.TimeoutSeconds != nil {
		return min(lasts, time.Duration(*asked.TimeoutSeconds)*time.Second)
	}
	return lasts
}

// stays says a redirect is the call's answer: one that carries people's
// addresses goes where it was sent and no further.
func (asked Request) stays() bool {
	return asked.Redirects != nil && !*asked.Redirects || len(asked.People) > 0
}

// Response is what the relay answers the app, its secrets masked. Beside an
// error it holds the URL alone.
type Response struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	BodyBase64 bool              `json:"bodyBase64"`
	// URL is the address that answered: the one asked, or the last the call was sent on to (answered_at.go).
	URL string `json:"url"`
	// TookMS is how long the call took, its redirects with it, in
	// milliseconds, as its record says (Record.Took).
	TookMS int64 `json:"tookMs"`
	// CertificateUntil is when the certificate of the address that answered
	// runs out, in RFC 3339, as this server was shown it; "" for one of http.
	CertificateUntil string `json:"certificateUntil,omitempty"`
	// Secure is false for an answer read of the web by http, or sent on by it
	// (web_plain.go): it could be read and changed on its way. Nothing says so
	// of any other.
	Secure *bool `json:"secure,omitempty"`
}

// Record is what a call leaves in its app's record: where it went (its path
// with what may be a secret hidden, KeptPath), how it ended ("ok", "denied",
// "failed", "certificate", "limited", "dlp") and the bytes each way.
type Record struct {
	Method, Host, Path, Outcome, RequestType string
	Status, RequestBytes, ResponseBytes      int
	Took                                     time.Duration
	// at is the last address the call was at or was sent to, nil for one that
	// doesn't read, and masked what is hidden in it: nothing in the one the app
	// wrote itself, or a call refused as often as it likes would say which of
	// its guesses is a secret.
	at     *url.URL
	masked map[string]string
	// way is how the call went, nothing for one refused before it did.
	way Way
}

// Errors are the refusals a caller answers its apps with, by kind: a call
// the entries or the bounds don't allow, one that failed on its way, and one
// past the minute's or the app's calls at once.
type Errors struct{ Denied, Failed, Limited error }

// Call is one call through the relay and what fills it.
type Call struct {
	// Entries are the app's approved addresses.
	Entries []Entry
	// Agent is the name the call goes by where it arrives (Agent); "" is the relay's alone.
	Agent  string
	Errors Errors
	// Secrets are the app's secrets by name, as its administrator set them:
	// each fills {{secret:NAME}} for an entry that names it, and every one is
	// masked where it comes back.
	Secrets map[string]string
	// SignIn is an outside sign-in's token, renewed first when it ran out.
	SignIn func(ctx context.Context, key string) (string, error)
	// Credential fills a header that names {{credential:…}} with what the
	// person gave, for an entry that names those credentials; Credentials
	// are all the values it may fill, which are masked in the answer.
	Credential  func(value string, allowed []string) (string, error)
	Credentials func() []string
	// Mentions says a header value names a credential (Credential fills it).
	Mentions func(value string) bool
	// People are the email addresses of those a call names, by their IDs, all of
	// them or a refusal (people.go); nil for an app that sends no one's.
	People func(ctx context.Context, ids []string) (map[string]string, error)
	// Leaving checks what leaves before it does (an organization's data
	// rules): the address, the headers as the app wrote them, its content
	// type and the body. Its refusal is the call's, the record's outcome
	// "denied" for the caller to name otherwise.
	Leaving func(target *url.URL, headers map[string]string, contentType string, body []byte) error
	// Admit counts the call against its limits; the returned release ends it.
	Admit func() (func(), bool)
	// RequestType keeps the request's content type in the record.
	RequestType bool
	// Web says the app reads the web too: any public address, under none of
	// the entries (web.go).
	Web bool
	// WebHTTP says it reads addresses of http too, at fewer places (web_plain.go).
	WebHTTP bool
	// Owner is whose the call is, for what ends those under way (Cut), and
	// Closed why it goes out no more by the way it goes, nil while it may: asked
	// once the call counts among them, again at each place it is sent on to, and
	// as something is closed while it is on its way (Underway.Shut).
	Owner  string
	Closed func(Way) error
	// Large is set for a call that carries a file (large.go).
	Large *Large
	// Logins are the logins Leafen asks for the app itself, nil for an app
	// that may ask them (login_addresses.go).
	Logins *Logins
}

// Do sends one request for an app and answers it, masked, with the record
// of the call — which the caller keeps whatever came of it.
func Do(ctx context.Context, call Call, input Request) (Response, Record, error) {
	started := time.Now()
	record := Record{Method: strings.ToUpper(input.Method), Outcome: "denied"}
	answer, err := do(ctx, call, input, &record)
	err = call.ended(err, record.way)
	record.Took = time.Since(started)
	answer.TookMS = record.Took.Milliseconds()
	if err != nil {
		answer = Response{}
		if record.at != nil {
			answer.URL = answeredAt(record.at, record.masked)
		}
	}
	return answer, record, err
}

func do(ctx context.Context, call Call, input Request, record *Record) (Response, error) {
	denied, failed := call.Errors.Denied, call.Errors.Failed
	target, err := url.Parse(input.URL)
	if err != nil || record.Method == "" {
		return Response{}, refuse(denied, WhyRequest, "a method and an address")
	}
	record.at = target
	if err := Sent(record.Method); err != nil {
		return Response{}, refuse(denied, WhyRequest, "%v", err)
	}
	record.goes(target, nil)
	if most := int(Timeout / time.Second); input.TimeoutSeconds != nil && (*input.TimeoutSeconds < 1 || *input.TimeoutSeconds > most) {
		return Response{}, refuse(denied, WhyRequest, "timeoutSeconds is 1 to %d", most)
	}
	body := []byte(input.Body)
	if input.BodyBase64 {
		if body, err = base64.StdEncoding.DecodeString(input.Body); err != nil {
			return Response{}, refuse(denied, WhyRequest, "the body isn't base64")
		}
	}
	if why := input.peopleAsked(call, body); why != "" {
		return Response{}, refuse(denied, WhyRequest, "%s", why)
	}
	if strings.Contains(input.URL, "{{") || bytes.Contains(body, []byte("{{secret:")) || bytes.Contains(body, []byte("{{oauth:")) ||
		bytes.Contains(body, []byte("{{credential:")) {
		return Response{}, refuse(denied, WhyRequest, "secrets go only into headers")
	}
	if call.Large != nil && call.Large.Body != nil {
		// A file goes as it is: nothing it holds is read as a secret's name.
		if len(body) > 0 {
			return Response{}, refuse(denied, WhyRequest, "a call sends a file or a body, not both")
		}
		body = call.Large.Body
	}
	record.RequestBytes = len(body)
	most, _ := call.bounds()
	if len(body) > most {
		return Response{}, refuse(denied, WhySize, "the body is larger than %d bytes", most)
	}
	entry, ok := EntryFor(call.Entries, target)
	if len(input.People) > 0 && (call.People == nil || !takesEmails(call.Entries, target)) {
		return Response{}, refuse(denied, WhyListed, "%s isn't among the addresses people's emails may go to", keptAddress(target, nil))
	}
	if !ok && call.Web {
		return readWeb(ctx, call, input, target, record)
	}
	if !ok {
		return Response{}, caused(leftOut(call.Entries, target), refuse(denied, WhyListed, "%s isn't under the app's approved relay addresses", keptAddress(target, nil)))
	}
	if why := entry.keeps(target, record.Method, body); why != "" {
		return Response{}, refuse(denied, WhyClosed, "%s", why)
	}
	masked := maps.Clone(call.Secrets)
	if masked == nil {
		masked = map[string]string{}
	}
	// Sign-in tokens the request carries are masked in the answer as secrets are.
	signIn := func(key string) (string, error) {
		if call.SignIn == nil {
			return "", fmt.Errorf("%w: the app takes no outside logins", denied)
		}
		token, err := call.SignIn(ctx, key)
		if err == nil {
			masked["oauth:"+key] = token
		}
		return token, err
	}
	secret := func(name string) (string, bool) {
		value, set := call.Secrets[name]
		return value, set
	}
	// A person's credentials go only to an address that names them; what is
	// filled is masked in the answer as secrets are.
	raw := input.Headers
	filledCredential := map[string]bool{}
	for name, value := range input.Headers {
		if call.Mentions == nil || !call.Mentions(value) {
			continue
		}
		if len(filledCredential) == 0 {
			raw = maps.Clone(input.Headers)
		}
		filled, err := call.Credential(value, entry.Credentials)
		if err != nil {
			return Response{}, caused(causeOf(err), refuse(denied, whyOf(err, WhyListed), "%v", err))
		}
		raw[name] = filled
		filledCredential[http.CanonicalHeaderKey(strings.ToLower(strings.TrimSpace(name)))] = true
	}
	if call.Credentials != nil {
		for index, value := range call.Credentials() {
			masked[fmt.Sprintf("credential:%d", index)] = value
		}
	}
	headers, carrying, err := Headers(raw, entry, secret, signIn, denied)
	if err != nil {
		return Response{}, err
	}
	for name := range filledCredential {
		carrying[name] = true
	}
	if why := call.Logins.lets(target, record.Method, headers, body, false); why != "" {
		return Response{}, refuse(denied, WhyListed, "%s", why)
	}
	if len(input.People) > 0 {
		// Written in here alone: the record counts the body as the app wrote it.
		if body, err = input.withPeople(ctx, call, body, headers.Get("Content-Type")); err != nil {
			return Response{}, err
		}
		markPeople(headers)
	}
	if call.RequestType {
		record.RequestType = strings.ToLower(strings.TrimSpace(strings.Split(headers.Get("Content-Type"), ";")[0]))
	}
	if call.Leaving != nil {
		if err := call.Leaving(target, input.Headers, headers.Get("Content-Type"), body); err != nil {
			return Response{}, err
		}
	}
	if call.Admit != nil {
		release, admitted := call.Admit()
		if !admitted {
			record.Outcome = "limited"
			return Response{}, call.Errors.Limited
		}
		defer release()
	}
	ctx, cancel := context.WithTimeout(ctx, input.lasts(call))
	defer cancel()
	ctx, under := call.held(ctx)
	defer under.over()
	by, method := entry, record.Method
	record.way = Way{To: target, Entry: &by}
	for redirects := 0; ; redirects++ {
		if err := under.goes(record.way, target.Hostname()); err != nil {
			return Response{}, err
		}
		response, err := send(ctx, entry, method, target, headers, body, call.Agent, call.Errors)
		if err != nil {
			record.Outcome = "failed"
			switch {
			case errors.Is(err, denied):
				record.Outcome = "denied"
			case whyOf(err, "") == WhyCertificate:
				record.Outcome = OutcomeCertificate
			}
			return Response{}, err
		}
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode > 399 || location == "" || input.stays() || entry.endsAt(target, response, method, body) {
			defer response.Body.Close()
			return call.answer(response, target, masked, record)
		}
		_ = response.Body.Close()
		if redirects >= MaxRedirects {
			record.Outcome, record.Status = "failed", response.StatusCode
			return Response{}, caused(CauseRedirects, refuse(failed, WhyFailed, "more than %d redirects", MaxRedirects))
		}
		next, err := target.Parse(location)
		if err != nil {
			record.Outcome = "failed"
			return Response{}, caused(CauseRedirects, refuse(failed, WhyFailed, "a redirect without an address"))
		}
		record.at, record.masked = next, masked
		nextEntry, ok := EntryFor(call.Entries, next)
		if !ok {
			return Response{}, caused(leftOut(call.Entries, next), refuse(denied, WhyListed, "a redirect to %s, outside the approved addresses", keptAddress(next, masked)))
		}
		if why := call.Logins.lets(next, method, headers, body, true); why != "" {
			return Response{}, refuse(denied, WhyListed, "%s", why)
		}
		// Filled secrets stay with the address they were meant for.
		if next.Scheme != target.Scheme || next.Host != target.Host {
			for name := range carrying {
				headers.Del(name)
			}
		}
		if turnsToGet(method, response.StatusCode) {
			// The body stays behind, and with it what said of what kind it was.
			method, body = "GET", nil
			for _, name := range []string{"Content-Type", "Content-Encoding", "Content-Language", "Content-Location"} {
				headers.Del(name)
			}
		}
		target, entry = next, nextEntry
		record.way = Way{To: next, Entry: &nextEntry}
		record.goes(target, masked)
	}
}

// turnsToGet says a redirect of a status goes on as a GET, with no body.
func turnsToGet(method string, status int) bool {
	return status == http.StatusSeeOther && method != http.MethodHead ||
		methodOf(method).turns && (status == http.StatusMovedPermanently || status == http.StatusFound)
}

// EntryFor finds the approved entry an address falls under: same scheme,
// host and port, and a path under the entry's, with no user or path that walks
// back up. A fragment is the asker's own, never sent, and says nothing of it.
func EntryFor(entries []Entry, target *url.URL) (Entry, bool) {
	if target.User != nil || target.Host == "" || target.Opaque != "" {
		return Entry{}, false
	}
	clean := target.EscapedPath()
	if clean == "" {
		clean = "/"
	}
	if decoded, err := url.PathUnescape(clean); err != nil || path.Clean(decoded) != strings.TrimSuffix(decoded, "/") && path.Clean(decoded) != decoded {
		return Entry{}, false
	}
	for _, entry := range entries {
		approved, err := url.Parse(entry.URL)
		if err != nil || !strings.EqualFold(approved.Scheme, target.Scheme) ||
			!HostMatches(approved.Hostname(), target.Hostname()) || Port(approved) != Port(target) {
			continue
		}
		prefix := strings.TrimSuffix(approved.EscapedPath(), "/")
		if prefix == "" || clean == prefix || strings.HasPrefix(clean, prefix+"/") {
			return entry, true
		}
	}
	return Entry{}, false
}

// leftOut is the cause an address is under none of the entries for, where one
// of them would take it by https rather than http, or at the entry's own port.
func leftOut(entries []Entry, target *url.URL) string {
	secure := *target
	if strings.EqualFold(target.Scheme, "http") {
		secure.Scheme = "https"
		if secure.Port() == "80" {
			secure.Host = strings.TrimSuffix(secure.Host, ":80")
		}
		if _, ok := EntryFor(entries, &secure); ok {
			return CauseHTTP
		}
	}
	for _, entry := range entries {
		approved, err := url.Parse(entry.URL)
		if err != nil {
			continue
		}
		moved, host := *target, target.Hostname()
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		moved.Host = host + ":" + Port(approved)
		if _, ok := EntryFor([]Entry{entry}, &moved); ok {
			return CausePort
		}
	}
	return ""
}

// HostMatches reports whether a host is the approved one, or — for an
// approved "*.example.com" — one name more under it: "acme.example.com", not
// "example.com" or "a.b.example.com".
func HostMatches(approved, host string) bool {
	approved, host = strings.ToLower(approved), strings.ToLower(host)
	if domain, wildcard := strings.CutPrefix(approved, "*."); wildcard {
		name, under := strings.CutSuffix(host, "."+domain)
		return under && name != "" && !strings.Contains(name, ".")
	}
	return approved == host
}

// Port is an address's port, its scheme's when it names none.
func Port(address *url.URL) string {
	if port := address.Port(); port != "" {
		return port
	}
	if strings.EqualFold(address.Scheme, "http") {
		return "80"
	}
	return "443"
}
