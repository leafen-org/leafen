package outbound

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/idna"

	"leafen.org/leafen/internal/netproxy"
)

// Asking another Leafen for what a link of it lets others take. Whoever has an
// account here may paste a link, and the Leafen it leads to is often one at
// home or on the same tailnet: addresses no one but an administrator otherwise
// sends this server to. So it isn't where it may go that is narrowed, but what
// it asks there: one of three addresses, by GET, with a token of one shape, no
// body, and nothing of anyone's sign-in. What answers is read only where it
// says it is a Leafen's answer (leafenKind), and where it doesn't, nothing is
// told of what was there: no machine, one that took no connection, one that is
// something else and one that was slow are all ErrNoLeafen, told at the same
// moment (leafenAsk), or the clock would say which it was. That a Leafen is there
// can be learned this way. It is what a link is for.
//
// The computer this server runs on and a cloud's metadata address are never
// asked (Allowed), and no redirect is followed.

const (
	// leafenKind is the type of all a Leafen answers there but the file, its refusals too, and leafenFileKind the file's.
	leafenKind     = "application/vnd.leafen.share+json"
	leafenFileKind = "application/vnd.leafen.share+zip"

	leafenTakes  = "/api/leafen/v1/public/take/"
	leafenTakeAt = "/api/leafen/v1/public/take-at"

	// leafenAddress is the longest address a take-at is asked of, and leafenRefusal the longest refusal read.
	leafenAddress = 2000
	leafenRefusal = 64 << 10

	// leafenAsked is the header that says when a file being made was first asked for: a time of thirteen digits.
	leafenAsked     = "Leafen-Take-Asked"
	leafenAskedFrom = 1_000_000_000_000
	leafenAskedTo   = 9_999_999_999_999
	leafenAgent     = "Leafen"
)

var (
	// leafenTold is the step between the moments ErrNoLeafen is told at: an address inside the network has to answer by one,
	// a little before it (leafenAsk). leafenWaits is how long one on the internet has, leafenQuiet how long an answer may
	// stand still once it began, and leafenWhole how long one that isn't the file may take in all, a slow line's too: a byte
	// a minute never stands still.
	leafenTold  = 3 * time.Second
	leafenWaits = 20 * time.Second
	leafenQuiet = time.Minute
	leafenWhole = 3 * time.Minute

	leafenToken  = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	leafenDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

var (
	// ErrNoLeafen says no Leafen answered: whatever else was there isn't told.
	ErrNoLeafen = errors.New("no Leafen answered at that address")
	// ErrOwnComputer is an address that leads to whichever computer it is opened on.
	ErrOwnComputer = errors.New("the address is one a computer opens for itself alone")
	// ErrLeafenLink is no link of a Leafen's.
	ErrLeafenLink = errors.New("not a Leafen's link")
	// ErrLeafenLong is an answer longer than it may be.
	ErrLeafenLong = errors.New("the answer is longer than it may be")
	// ErrBrokeOff is an answer that stopped before its end: it is gone on with from there.
	ErrBrokeOff = errors.New("the answer broke off")
	// ErrNoFile says no file was had at an address outside, for a reason that isn't told, and ErrNotFile that a page was there in place of one.
	ErrNoFile  = errors.New("no file answered at that address")
	ErrNotFile = errors.New("the address is a page's, not a file's")
)

// LeafenLink is where another Leafen is, and the token of a link of it. SHA256,
// where it is known, is what the file hashes to that whoever takes it was shown:
// it is asked for by that, and a Leafen that gives another now says no (412).
// Asked is when it was first asked, as the other Leafen said while it made the
// file (LeafenSaid.Asked), and is only given back.
type LeafenLink struct {
	Origin string
	Token  string
	SHA256 string
	Asked  int64
}

// path is one of the link's addresses. What follows it is written here, of a
// number and of bytes, never as it came from anywhere.
func (link LeafenLink) path(file string) (string, error) {
	if !leafenToken.MatchString(link.Token) {
		return "", ErrLeafenLink
	}
	asks := []string{}
	if link.Asked != 0 {
		if link.Asked < leafenAskedFrom || link.Asked > leafenAskedTo {
			return "", ErrLeafenLink
		}
		asks = append(asks, "asked="+strconv.FormatInt(link.Asked, 10))
	}
	if link.SHA256 != "" {
		digest, err := hex.DecodeString(link.SHA256)
		if err != nil || len(digest) != sha256.Size {
			return "", ErrLeafenLink
		}
		asks = append(asks, "sha256="+hex.EncodeToString(digest))
	}
	path := leafenTakes + link.Token + file
	if len(asks) > 0 {
		path += "?" + strings.Join(asks, "&")
	}
	return path, nil
}

// LeafenSaid is a Leafen's own no: by its code, the address it is at now where
// it moved, how long to leave it where it is asked too much, and, while it
// makes the file, when it was first asked, for it to be told as it is asked again.
type LeafenSaid struct {
	Status int
	Code   string
	Moved  string
	After  time.Duration
	Asked  int64
}

func (said *LeafenSaid) Error() string {
	return "the other Leafen said no: " + cmp.Or(said.Code, strconv.Itoa(said.Status))
}

// Taken is a file as it comes, from the byte From on; Size is how long the
// whole of it is, below zero where that isn't said, and Tag what names it as it
// is now: asked for again with the tag, it goes on, or comes whole where it
// was made anew meanwhile.
type Taken struct {
	Body io.ReadCloser
	From int64
	Size int64
	Tag  string
}

// LeafenOrigin is an address's Leafen, as it is asked: http or https, a host and
// its port, and nobody's sign-in.
func LeafenOrigin(address *url.URL) (string, error) {
	scheme := strings.ToLower(address.Scheme)
	if scheme != "http" && scheme != "https" || address.Opaque != "" || address.User != nil || address.Hostname() == "" {
		return "", ErrLeafenLink
	}
	host, err := leafenHost(address.Hostname())
	if err != nil {
		return "", ErrLeafenLink
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := address.Port(); port != "" && port != defaultPort(scheme) {
		host += ":" + port
	}
	return scheme + "://" + host, nil
}

// LeafenAbout asks what a link gives, as the other Leafen says it, and what the
// file it is of hashes to, "" where it doesn't say.
func LeafenAbout(ctx context.Context, link LeafenLink, most int64) (said []byte, digest string, err error) {
	path, err := link.path("")
	if err != nil {
		return nil, "", err
	}
	said, tag, err := leafenSays(ctx, link.Origin, path, most)
	return said, leafenTagged(tag), err
}

// LeafenTokenAt asks a Leafen for the token of the link a page of it, opened at
// an address, is taken by.
func LeafenTokenAt(ctx context.Context, origin, address string) (string, error) {
	if len(address) > leafenAddress {
		return "", ErrLeafenLink
	}
	said, _, err := leafenSays(ctx, origin, leafenTakeAt+"?address="+url.QueryEscape(address), leafenRefusal)
	if err != nil {
		return "", err
	}
	answer := struct {
		Token string `json:"token"`
	}{}
	if json.Unmarshal(said, &answer) != nil || !leafenToken.MatchString(answer.Token) {
		return "", ErrNoLeafen
	}
	return answer.Token, nil
}

// LeafenFile takes the file of a link, from a byte on where some of it came
// before by the same tag.
func LeafenFile(ctx context.Context, link LeafenLink, from int64, tag string) (*Taken, error) {
	path, err := link.path("/file")
	if err != nil {
		return nil, err
	}
	ask := &leafenAsk{began: time.Now()}
	response, ended, err := ask.answer(ctx, link.Origin, path, rangeFrom(from, tag))
	if err != nil {
		return nil, ask.toldAlike(ctx, err)
	}
	if !isKind(response, leafenFileKind) {
		defer ended()
		defer time.AfterFunc(leafenWhole, ended).Stop()
		return nil, ask.said(ctx, response)
	}
	file, err := taken(response, from, ended)
	if err == nil {
		if digest := leafenTagged(file.Tag); digest != "" {
			file.Tag = `"` + digest + `"`
		}
	}
	return file, err
}

// leafenTagged is the digest a Leafen names its file by, "" for another tag. A
// server on the way may have marked it weak.
func leafenTagged(tag string) string {
	digest := strings.Trim(strings.TrimPrefix(tag, "W/"), `"`)
	if !leafenDigest.MatchString(digest) {
		return ""
	}
	return digest
}

// leafenSays is what a Leafen answers at one of those addresses, whole, with its tag.
func leafenSays(ctx context.Context, origin, path string, most int64) ([]byte, string, error) {
	ask := &leafenAsk{began: time.Now()}
	response, ended, err := ask.answer(ctx, origin, path, nil)
	if err != nil {
		return nil, "", ask.toldAlike(ctx, err)
	}
	defer ended()
	defer time.AfterFunc(leafenWhole, ended).Stop()
	if response.StatusCode != http.StatusOK || !isKind(response, leafenKind) {
		return nil, "", ask.said(ctx, response)
	}
	said, err := io.ReadAll(io.LimitReader(response.Body, most+1))
	switch {
	case err != nil:
		return nil, "", brokeOffOr(ctx, err)
	case int64(len(said)) > most:
		return nil, "", ErrLeafenLong
	}
	return said, response.Header.Get("ETag"), nil
}

// leafenAsk is one asking of a Leafen, by when it began. ErrNoLeafen is told at one of
// the moments a step (leafenTold) apart from then on, whatever it was that wasn't a
// Leafen. Of an address inside the network that moment is chosen before it is gone to
// (settle), and what answers nothing is given up a little before it: given up at the
// moment itself it was told at the next, and the clock said which addresses had a machine.
type leafenAsk struct{ began, told time.Time }

// settle chooses the moment an address inside is told at from now on, most of a step
// away at least, and answers how long it has to answer.
func (ask *leafenAsk) settle() time.Duration {
	steps := (time.Since(ask.began)+leafenTold*3/4)/leafenTold + 1
	ask.told = ask.began.Add(steps * leafenTold)
	return time.Until(ask.told) - leafenTold/8
}

// said is a Leafen's refusal, or that none answered: what isn't of its type is
// read by no one.
func (ask *leafenAsk) said(ctx context.Context, response *http.Response) error {
	if !isKind(response, leafenKind) || response.StatusCode < 400 {
		return ask.toldAlike(ctx, ErrNoLeafen)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, leafenRefusal))
	if err != nil {
		return brokeOffOr(ctx, err)
	}
	given := struct {
		Error struct {
			Code string `json:"code"`
			At   string `json:"at"`
		} `json:"error"`
	}{}
	_ = json.Unmarshal(raw, &given)
	said := &LeafenSaid{Status: response.StatusCode, Code: given.Error.Code}
	if at, err := url.Parse(given.Error.At); err == nil && given.Error.At != "" {
		said.Moved, _ = LeafenOrigin(at)
	}
	if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
		said.After = min(time.Duration(seconds)*time.Second, time.Hour)
	}
	if first, err := strconv.ParseInt(response.Header.Get(leafenAsked), 10, 64); err == nil && first >= leafenAskedFrom && first <= leafenAskedTo {
		said.Asked = first
	}
	return said
}

// answer asks a Leafen and answers with what came, its body still to read; ended
// gives it up.
func (ask *leafenAsk) answer(ctx context.Context, origin, path string, headers http.Header) (*http.Response, func(), error) {
	at, err := url.Parse(origin)
	if err != nil {
		return nil, nil, ErrLeafenLink
	}
	host, err := leafenHost(at.Hostname())
	if err != nil || at.User != nil {
		return nil, nil, ErrLeafenLink
	}
	if UnreachableHost(host) == unreachableSelf || host == "0.0.0.0" || host == "::" {
		return nil, nil, ErrOwnComputer
	}
	if err := netproxy.Guard(ctx, host); err != nil {
		return nil, nil, err
	}
	port := cmp.Or(at.Port(), defaultPort(at.Scheme))
	found, given := context.WithTimeout(ctx, leafenWaits)
	addresses, _, err := leadsTo(found, net.JoinHostPort(host, port), true)
	given()
	if err != nil {
		return nil, nil, ErrNoLeafen
	}
	outside, waits := !slices.ContainsFunc(addresses, func(address netip.Addr) bool { return !Public(address) }), leafenWaits
	if !outside {
		waits = ask.settle()
	}
	target, err := url.Parse(origin + path)
	if err != nil {
		return nil, nil, ErrLeafenLink
	}
	under, cancel := context.WithCancel(ctx)
	request, err := http.NewRequestWithContext(under, http.MethodGet, target.String(), nil)
	if err != nil {
		cancel()
		return nil, nil, ErrLeafenLink
	}
	if headers != nil {
		request.Header = headers
	}
	request.Header.Set("Accept", leafenKind+", "+leafenFileKind)
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("User-Agent", leafenAgent)
	var proxy *url.URL
	if outside {
		// The network's own places are gone to straight, as a proxy leads out of it.
		if proxy, err = netproxy.ForRequest(request); err != nil {
			cancel()
			return nil, nil, ErrNoLeafen
		}
	}
	trust := &tls.Config{}
	if tlsConfig != nil {
		trust = tlsConfig.Clone()
	}
	trust.ServerName, trust.MinVersion = host, tls.VersionTLS12
	transport := &http.Transport{ // outward: answer asked netproxy.Guard for this very host, and dials what it looked up or the proxy it was given
		DisableKeepAlives: true, DisableCompression: true, TLSHandshakeTimeout: waits, TLSClientConfig: trust, MaxResponseHeaderBytes: webHead,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			if proxy != nil {
				return netproxy.Tunnel(ctx, net.JoinHostPort(forProxy(addresses).String(), port), proxy)
			}
			return dialFirst(ctx, network, addresses, port)
		},
	}
	late := time.AfterFunc(waits, cancel)
	response, err := transport.RoundTrip(request)
	if err != nil || !late.Stop() {
		if err == nil {
			_ = response.Body.Close()
		}
		cancel()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, ErrNoLeafen
	}
	response.Body = quietly(response.Body, cancel)
	return response, func() { _ = response.Body.Close() }, nil
}

// SharedFile takes a file kept somewhere else than a Leafen, at an address
// anyone may be given: https, on the internet alone, each place it is sent on
// to judged as the first.
func SharedFile(ctx context.Context, address string, from int64, tag string) (*Taken, error) {
	target, err := url.Parse(address)
	if err != nil || len(address) > WebAddress {
		return nil, ErrNoFile
	}
	call := Call{Agent: leafenAgent, Errors: Errors{Denied: ErrNoFile, Failed: ErrNoFile, Limited: ErrNoFile}}
	for redirects := 0; ; redirects++ {
		headers := rangeFrom(from, tag)
		headers.Set("Accept-Encoding", "identity")
		under, cancel := context.WithCancel(ctx)
		late := time.AfterFunc(leafenWaits, cancel)
		response, err := call.webOnce(under, webAsk{method: http.MethodGet, target: target, headers: headers})
		if err != nil || !late.Stop() {
			if err == nil {
				_ = response.Body.Close()
			}
			cancel()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if errors.Is(err, ErrNoFile) {
				return nil, err
			}
			return nil, ErrNoFile
		}
		response.Body = quietly(response.Body, cancel)
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode > 399 || location == "" {
			if isKind(response, "text/html") && response.StatusCode < 300 {
				_ = response.Body.Close()
				return nil, ErrNotFile
			}
			if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
				_ = response.Body.Close()
				return nil, fmt.Errorf("%w: it answered %d", ErrNoFile, response.StatusCode)
			}
			return taken(response, from, func() { _ = response.Body.Close() })
		}
		_ = response.Body.Close()
		next, err := target.Parse(location)
		if err != nil || redirects >= WebRedirects || len(location) > webRedirected {
			return nil, ErrNoFile
		}
		target = next
	}
}

// taken is a file's answer, from the byte it begins at: the first where the
// place gives no part of it, or it isn't the one asked for any more.
func taken(response *http.Response, from int64, ended func()) (*Taken, error) {
	file := &Taken{Body: response.Body, Size: response.ContentLength, Tag: response.Header.Get("ETag")}
	if response.StatusCode != http.StatusPartialContent {
		return file, nil
	}
	begins, whole := int64(-1), ""
	if _, err := fmt.Sscanf(response.Header.Get("Content-Range"), "bytes %d-", &begins); err != nil || begins != from {
		ended()
		return nil, ErrBrokeOff
	}
	_, whole, _ = strings.Cut(response.Header.Get("Content-Range"), "/")
	file.From = from
	size, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		size = -1
	}
	file.Size = size
	return file, nil
}

// rangeFrom asks for a file from a byte on, as long as it is still the one the
// tag names; one never named is asked for whole.
func rangeFrom(from int64, tag string) http.Header {
	headers := http.Header{}
	if from > 0 && tag != "" && !strings.HasPrefix(tag, "W/") {
		headers.Set("Range", "bytes="+strconv.FormatInt(from, 10)+"-")
		headers.Set("If-Range", tag)
	}
	return headers
}

// toldAlike waits for the moment ErrNoLeafen is told at: the one chosen for an
// address inside, and the next since it was asked for the rest. Another reason is
// told at once.
func (ask *leafenAsk) toldAlike(ctx context.Context, why error) error {
	if !errors.Is(why, ErrNoLeafen) {
		return why
	}
	waits := time.Until(ask.told)
	if waits <= 0 {
		waits = leafenTold - time.Since(ask.began)%leafenTold
	}
	moment := time.NewTimer(waits)
	defer moment.Stop()
	select {
	case <-moment.C:
		return why
	case <-ctx.Done():
		return ctx.Err()
	}
}

// brokeOffOr is that an answer broke off, or that whoever asked gave it up.
func brokeOffOr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %s", ErrBrokeOff, plainly(err))
}

func isKind(response *http.Response, kind string) bool {
	given, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	return err == nil && given == kind
}

func defaultPort(scheme string) string {
	if strings.EqualFold(scheme, "http") {
		return plainPort
	}
	return "443"
}

// leafenHost is a host as it is looked up: an address without its zone, or a
// name in the letters names are kept in.
func leafenHost(host string) (string, error) {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if address, err := netip.ParseAddr(host); err == nil {
		return address.WithZone("").Unmap().String(), nil
	}
	host, err := idna.Lookup.ToASCII(host)
	if err != nil || host == "" {
		return "", ErrLeafenLink
	}
	return host, nil
}

// quietly is a body given up once nothing more of it came for a while, and
// with it all of what it was asked by.
func quietly(body io.ReadCloser, cancel func()) io.ReadCloser {
	return &quietBody{ReadCloser: body, cancel: cancel, still: time.AfterFunc(leafenQuiet, cancel)}
}

type quietBody struct {
	io.ReadCloser
	cancel func()
	still  *time.Timer
}

func (body *quietBody) Read(into []byte) (int, error) {
	read, err := body.ReadCloser.Read(into)
	if read > 0 {
		body.still.Reset(leafenQuiet)
	}
	if err != nil && err != io.EOF {
		err = fmt.Errorf("%w: %s", ErrBrokeOff, plainly(err))
	}
	return read, err
}

func (body *quietBody) Close() error {
	body.still.Stop()
	body.cancel()
	return body.ReadCloser.Close()
}
