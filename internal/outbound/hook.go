package outbound

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/netproxy"
)

// Sending to a webhook: a web address a person gave Leafen for an app
// (docs/platform-apps.md "Webhooks people give the app"). The address is
// its own secret — whoever has its path may write there —, so nothing here says
// more of it than its host, neither the record of a call nor why one failed. An
// app names no address and learns nothing by the answer but its status: with
// the body too, it would send anything anywhere and read what came of it.
//
// Where it leads is judged as a read of the web is (web.go), as it is given
// and again each time something is sent. What answers that it is elsewhere
// isn't followed: a POST sent on could be led inside the server's network.

const (
	// HookBytes is how much one call sends at most.
	HookBytes = 64 << 10
	// HookSent is a call's method in the record: not POST, which an app's own call is.
	HookSent = "HOOK"
	// hookPath stands for the address's path in the record.
	hookPath = "/" + hiddenPart
	// hookTimeout is how long one call may take: what takes a webhook answers at once.
	hookTimeout = 15 * time.Second
	// MostRetryAfter bounds how long the other side may ask to be left alone.
	MostRetryAfter = 24 * time.Hour
)

// Why a webhook's address isn't one to send to (Unhooked).
const (
	// UnhookedInvalid is no web address, or one with a user, a port or a "#"; UnhookedHTTP one of http.
	UnhookedInvalid = "invalid"
	UnhookedHTTP    = "http"
	// UnhookedLeafen is this server's own, UnhookedClosed any while the server reaches nothing public.
	UnhookedLeafen = "leafen"
	UnhookedClosed = "closed"
	// UnhookedUnfound is one with nothing public at it: no one's name, and one
	// inside the server's network, alike.
	UnhookedUnfound = "unfound"
)

// Unhooked is why an address a person gave isn't one to send to.
type Unhooked struct{ Why, said string }

func (no *Unhooked) Error() string { return no.said }

// ReadHook is a webhook's address as it is kept, and its host as names are
// looked up ("xn--…"): written in letters that stand for others, it says so.
func ReadHook(written string) (address, host string, no *Unhooked) {
	target, err := url.Parse(strings.TrimSpace(written))
	if err != nil || len(written) > WebAddress || target.Fragment != "" {
		return "", "", &Unhooked{UnhookedInvalid, "write the whole address the other service gave, which starts with https://"}
	}
	host, cause, err := webHost(target, false)
	switch {
	case cause == CauseHTTP:
		return "", "", &Unhooked{UnhookedHTTP, "a webhook's address starts with https://: whoever is on the way could read what goes to one of http"}
	case err != nil:
		return "", "", &Unhooked{UnhookedInvalid, "write the whole address the other service gave, which starts with https:// and names no user and no port"}
	}
	target.Scheme, target.Host = "https", host
	if strings.Contains(host, ":") {
		target.Host = "[" + host + "]"
	}
	return target.String(), host, nil
}

// HookLeads says why nothing is sent to a host now, nil where it may be.
func HookLeads(ctx context.Context, host string) *Unhooked {
	if err := netproxy.Guard(ctx, host); err != nil {
		return &Unhooked{UnhookedClosed, "this server reaches nothing on the internet, as its administrator set it"}
	}
	if own := ownName.Load(); own != nil && (*own)(host) {
		return &Unhooked{UnhookedLeafen, "the address is this Leafen's own"}
	}
	if _, err := webAddresses(ctx, host, "443"); err != nil {
		return &Unhooked{UnhookedUnfound, "this server finds nothing public at that address: only one on the internet is a webhook here"}
	}
	return nil
}

// HookAnswer is what an app hears of a call to a webhook.
type HookAnswer struct {
	Status int `json:"status"`
	// RetryAfterSeconds is how long the other side asks to be left alone, where it says.
	RetryAfterSeconds int `json:"retryAfterSeconds,omitempty"`
}

// Taken says the other side took what was sent.
func (said HookAnswer) Taken() bool { return said.Status >= 200 && said.Status < 300 }

// SendHook posts JSON to an address ReadHook read. Of a call it goes by its
// owner, its agent, its limits, its rules and its switch; the rules are told
// the host alone. What was answered is let go of unread.
func SendHook(ctx context.Context, call Call, address string, body []byte) (HookAnswer, Record, error) {
	began := time.Now()
	record := Record{Method: HookSent, Path: hookPath, Outcome: "denied", RequestBytes: len(body)}
	said, err := sendHook(ctx, call, address, body, &record)
	err = call.ended(err)
	record.Took = time.Since(began)
	return said, record, err
}

func sendHook(ctx context.Context, call Call, address string, body []byte, record *Record) (HookAnswer, error) {
	target, err := url.Parse(address)
	if err != nil || OnTheWeb(target) != nil {
		return HookAnswer{}, refuse(call.Errors.Denied, WhyRequest, "the webhook's address can't be read")
	}
	record.Host = target.Host
	switch {
	case len(body) > HookBytes:
		return HookAnswer{}, refuse(call.Errors.Denied, WhySize, "a webhook is sent at most %d bytes", HookBytes)
	case !json.Valid(body):
		return HookAnswer{}, refuse(call.Errors.Denied, WhyRequest, "a webhook is sent JSON")
	}
	const kind = "application/json"
	if call.Leaving != nil {
		if err := call.Leaving(&url.URL{Scheme: target.Scheme, Host: target.Host}, nil, kind, body); err != nil {
			return HookAnswer{}, err
		}
	}
	if call.Admit != nil {
		release, admitted := call.Admit()
		if !admitted {
			record.Outcome = "limited"
			return HookAnswer{}, call.Errors.Limited
		}
		defer release()
	}
	ctx, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	ctx, release := call.held(ctx, target.Hostname())
	defer release()
	if call.Closed != nil {
		if err := call.Closed(); err != nil {
			return HookAnswer{}, err
		}
	}
	response, err := call.webOnce(ctx, webAsk{method: http.MethodPost, target: target, headers: http.Header{"Content-Type": {kind}, "Accept": {"*/*"}}, body: body})
	if err != nil {
		if refused := (*Refused)(nil); !errors.Is(err, call.Errors.Denied) && !(errors.As(err, &refused) && refused.inside) {
			record.Outcome = "failed"
		}
		return HookAnswer{}, err
	}
	_ = response.Body.Close()
	said := HookAnswer{Status: response.StatusCode, RetryAfterSeconds: retryAfter(response.Header.Get("Retry-After"))}
	record.Status = said.Status
	if said.Status >= 300 && said.Status <= 399 {
		record.Outcome = "failed"
		return HookAnswer{}, caused(CauseRedirects, refuse(call.Errors.Failed, WhyFailed, "%s answered that it is at another address, where nothing is sent", target.Host))
	}
	record.Outcome = "ok"
	return said, nil
}

// retryAfter is a Retry-After header in seconds, as a number or a date, 0 for none.
func retryAfter(said string) int {
	said = strings.TrimSpace(said)
	seconds, err := strconv.ParseFloat(said, 64)
	if err != nil {
		at, err := http.ParseTime(said)
		if err != nil {
			return 0
		}
		seconds = time.Until(at).Seconds()
	}
	if !(seconds > 0) {
		return 0
	}
	return int(min(seconds, MostRetryAfter.Seconds()) + 0.999)
}
