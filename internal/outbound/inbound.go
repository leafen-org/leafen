package outbound

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Incoming webhooks: an outside service calls an app's hook at an address the
// administrator gives it, proving itself with the hook's secret — a token in
// the address or a header, or an HMAC signature of the body, Leafen's own with
// a timestamp or the common X-Hub-Signature-256. The same delivery is taken
// once. Page plugins and apps on the app platform check a call the same way.

const (
	// HookVerifyToken and HookVerifyHMAC are how a hook's caller proves itself.
	HookVerifyToken = "token"
	HookVerifyHMAC  = "hmac-sha256"
	// HookWindow is how far a signed call's timestamp may be from now.
	HookWindow = 5 * time.Minute
	// HookKeep is how long what arrived is kept for the worker.
	HookKeep = 7 * 24 * time.Hour
	// HookBodyBytes bounds what a call carries.
	HookBodyBytes = 1 << 20
)

// VerifyHook says a call carries the hook's secret the way the hook takes
// it, and answers the delivery that names the call: the sender's own, or a
// signed call's signature, "" for one that names none.
func VerifyHook(request *http.Request, body []byte, verify, secret string, now time.Time) (string, bool) {
	delivery := FirstHeader(request, "X-Leafen-Delivery", "X-GitHub-Delivery", "Idempotency-Key")
	switch verify {
	case HookVerifyToken:
		given := request.URL.Query().Get("token")
		if given == "" {
			given = request.Header.Get("X-Leafen-Token")
		}
		return delivery, secret != "" && subtle.ConstantTimeCompare([]byte(given), []byte(secret)) == 1
	case HookVerifyHMAC:
		signature, ok := hookSignatureValid(request, body, secret, now)
		if ok && delivery == "" {
			// A signed request seen before is the same request again.
			delivery = "sig:" + signature
		}
		return delivery, ok && secret != ""
	}
	return "", false
}

// hookSignatureValid checks Leafen's timestamped signature or the common
// body signature, and returns the signature that identifies the request.
func hookSignatureValid(request *http.Request, body []byte, secret string, now time.Time) (string, bool) {
	sign := func(message []byte) []byte {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(message)
		return mac.Sum(nil)
	}
	matches := func(given string, want []byte) bool {
		decoded, err := hex.DecodeString(given)
		return err == nil && hmac.Equal(decoded, want)
	}
	if given := request.Header.Get("X-Leafen-Signature"); given != "" {
		seconds, err := strconv.ParseInt(request.Header.Get("X-Leafen-Timestamp"), 10, 64)
		if err != nil || now.Sub(time.Unix(seconds, 0)).Abs() > HookWindow {
			return "", false
		}
		want := sign(append([]byte(strconv.FormatInt(seconds, 10)+"."), body...))
		for _, part := range strings.Split(given, ",") {
			if value, ok := strings.CutPrefix(strings.TrimSpace(part), "v1="); ok && matches(value, want) {
				return value, true
			}
		}
		return "", false
	}
	if given, ok := strings.CutPrefix(request.Header.Get("X-Hub-Signature-256"), "sha256="); ok && matches(given, sign(body)) {
		return given, true
	}
	return "", false
}

// FirstHeader is the first of the headers a request carries.
func FirstHeader(request *http.Request, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(request.Header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

// Endpoints: a program outside Leafen — a file manager on WebDAV, a password
// manager's extension — reaches an app at an address under Leafen's own,
// signing in with its person's app password, and every path and method below
// goes to the app's worker, which answers the status, headers and body.
// Nothing it answers can act as a page of Leafen's.

// InnerHeaders begins the name of a header the server writes in a request for
// itself once it is in, as who it settled the request comes from (internal/app
// client_address.go): it goes to no app.
const InnerHeaders = "Leafen-Inner-"

// EndpointHeaders are a request's headers as the app's worker is told them:
// what the program sent, without a cookie, nor its login where that is the
// server's to read, and nothing the server wrote for itself. loginToo is a
// public endpoint's, whose callers sign in to the app.
func EndpointHeaders(header http.Header, loginToo bool) map[string]string {
	told := map[string]string{}
	for name, values := range header {
		switch lower := strings.ToLower(name); {
		case lower == "cookie" || lower == "proxy-authorization" || strings.HasPrefix(lower, strings.ToLower(InnerHeaders)):
		case lower == "authorization" && !loginToo:
		default:
			told[lower] = strings.Join(values, ", ")
		}
	}
	return told
}

// EndpointAnswerHeaders are the headers a worker's answer may carry; Leafen sets its own others.
var EndpointAnswerHeaders = []string{"Accept-Ranges", "Allow", "Cache-Control", "Content-Disposition", "Content-Language",
	"Content-Range", "Content-Type", "DAV", "ETag", "Expires", "Last-Modified", "Location", "Lock-Token", "MS-Author-Via",
	"Retry-After", "Vary", "X-OC-Mtime"}

// EndpointLocationAllowed says a worker's Location stays under its endpoint's address.
func EndpointLocationAllowed(location, prefix string) bool {
	parsed, err := url.Parse(location)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil {
		return false
	}
	return strings.HasPrefix(parsed.Path, prefix) && !strings.Contains(parsed.Path, "/../") && !strings.HasSuffix(parsed.Path, "/..")
}

// SealAnswer keeps what an endpoint answers from acting as a page of
// Leafen's: sandboxed, never sniffed, sending no referrer and setting no cookie.
func SealAnswer(header http.Header) {
	header.Del("Set-Cookie")
	header.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
}
