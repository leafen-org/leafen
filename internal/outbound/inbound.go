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

// HookUnproven says why a call can't carry the hook's secret (HookUnmade and
// the others), by its address and headers alone: whoever knows the address may
// send it a megabyte, which nothing reads of a call that can't be right. "" is
// one its body is to be read of (VerifyHook), or one that carries the secret.
func HookUnproven(request *http.Request, verify, secret string, now time.Time) string {
	if secret == "" {
		return HookUnmade
	}
	switch verify {
	case HookVerifyToken:
		given := request.URL.Query().Get("token")
		if given == "" {
			given = request.Header.Get("X-Leafen-Token")
		}
		switch {
		case given == "":
			return HookUnsigned
		case subtle.ConstantTimeCompare([]byte(given), []byte(secret)) != 1:
			return HookWrong
		}
		return ""
	case HookVerifyHMAC:
		if request.Header.Get(hookSignature) != "" {
			seconds, err := strconv.ParseInt(request.Header.Get(hookTimestamp), 10, 64)
			switch {
			case err != nil:
				return HookUnsigned
			case now.Sub(time.Unix(seconds, 0)).Abs() > HookWindow:
				return HookLate
			}
			return ""
		}
		if strings.HasPrefix(request.Header.Get(hookBodySignature), hookBodySigned) {
			return ""
		}
	}
	return HookUnsigned
}

// The headers a signed call carries its signature in: Leafen's, with the time
// it signs beside the body, or the common one of the body alone.
const (
	hookSignature     = "X-Leafen-Signature"
	hookTimestamp     = "X-Leafen-Timestamp"
	hookBodySignature = "X-Hub-Signature-256"
	hookBodySigned    = "sha256="
)

// VerifyHook answers the delivery that names a call which carries the hook's
// secret the way the hook takes it — the sender's own, or a signed call's
// signature, "" for one that names none —, or why it doesn't (HookUnmade and
// the others), "" where it does.
func VerifyHook(request *http.Request, body []byte, verify, secret string, now time.Time) (delivery, why string) {
	if why := HookUnproven(request, verify, secret, now); why != "" {
		return "", why
	}
	delivery = FirstHeader(request, "X-Leafen-Delivery", "X-GitHub-Delivery", "Idempotency-Key")
	if verify == HookVerifyHMAC {
		signature, signed := hookSigned(request, body, secret)
		if !signed {
			return "", HookWrong
		}
		if delivery == "" {
			// A signed request seen before is the same request again.
			delivery = "sig:" + signature
		}
	}
	return delivery, ""
}

// HookDelivery is a delivery as it is kept: a long one by its digest.
func HookDelivery(delivery string) string {
	if len(delivery) <= 200 {
		return delivery
	}
	digest := sha256.Sum256([]byte(delivery))
	return "long:" + hex.EncodeToString(digest[:])
}

// hookSigned checks Leafen's timestamped signature or the common body
// signature, and returns the signature that identifies the request.
func hookSigned(request *http.Request, body []byte, secret string) (string, bool) {
	sign := func(message []byte) []byte {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(message)
		return mac.Sum(nil)
	}
	matches := func(given string, want []byte) bool {
		decoded, err := hex.DecodeString(given)
		return err == nil && hmac.Equal(decoded, want)
	}
	if given := request.Header.Get(hookSignature); given != "" {
		seconds, err := strconv.ParseInt(request.Header.Get(hookTimestamp), 10, 64)
		if err != nil {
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
	if given, ok := strings.CutPrefix(request.Header.Get(hookBodySignature), hookBodySigned); ok && matches(given, sign(body)) {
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
