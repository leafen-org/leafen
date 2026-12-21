// Package signinreturn keeps a sign-in at another service with the browser it
// was started in.
//
// Someone sent to a service comes back with the state Leafen gave them. It
// says which sign-in this is, not whose browser brought it: where one person
// starts a sign-in and has another open its address, the other's yes at the
// service would put their account there in the first one's hands. So the
// browser a start is answered to gets a mark of the sign-in (Mark; MarkOpened
// for a start that is a page of its own, sent on to the service), and one
// that comes back without it — sent the address by someone, or only opened
// elsewhere than it was started, as from an app's window or a command line —
// is asked first (Ask): by name, whose Leafen the account goes to. Nothing is
// traded with the service until they press.
//
// The caller keeps its sign-ins under way itself, by their states, each used
// once. When a browser comes back with one it
//
//   - goes on as Same says the browser is the one;
//   - else answers with Ask, the sign-in still under way;
//   - and as that page is sent back (a POST to the same address, Pressed),
//     goes on with what the browser had come back with, or ends the sign-in.
package signinreturn

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Life is how long a mark and a question stand.
const Life = 10 * time.Minute

// Returns knows the browsers sign-ins were started in, and keeps the
// questions asked of the others. A server started again knows none: whoever
// comes back then is asked.
type Returns struct {
	now   func() time.Time
	key   []byte
	mu    sync.Mutex
	asked map[string]waiting
}

// waiting is what a browser came back with, until it is pressed on.
type waiting struct {
	query   url.Values
	expires time.Time
}

// New is the Returns of one server, by its clock.
func New(now func() time.Time) *Returns {
	key := make([]byte, 32)
	_, _ = rand.Read(key) // It never fails: the program ends where it would.
	return &Returns{now: now, key: key, asked: map[string]waiting{}}
}

// Mark has the answer to a start (header) give the browser that asked for it
// (request) the mark of its sign-in, by the state the service is sent with
// and the address it sends people back to. Only a page of that address's own
// origin gets one: a form on another site, with someone's own token in it,
// would have the reader's browser marked as theirs.
func (returns *Returns) Mark(header http.Header, request *http.Request, back, state string) {
	address, err := url.Parse(back)
	if err != nil || address.Host == "" || request == nil || header == nil ||
		!strings.EqualFold(request.Header.Get("Origin"), address.Scheme+"://"+address.Host) {
		return
	}
	returns.MarkOpened(header, back, state)
}

// MarkOpened marks the browser a start's own address is opened in, which the
// answer (header) sends on to the service: whoever opens it starts a sign-in
// of their own there, whichever page led them to it.
func (returns *Returns) MarkOpened(header http.Header, back, state string) {
	if address, err := url.Parse(back); err == nil && address.Host != "" {
		header.Add("Set-Cookie", cookie(state, returns.markOf(state), address, int(Life/time.Second)).String())
	}
}

// Same says whether the browser that came back with a state is the one its
// sign-in was started in, and takes its mark away. back is the address the
// service was told to send people to, as Mark was given it.
func (returns *Returns) Same(header http.Header, request *http.Request, back, state string) bool {
	address, err := url.Parse(back)
	if err != nil || !returns.Holds(request, back, state) {
		return false
	}
	header.Add("Set-Cookie", cookie(state, "", address, -1).String())
	return true
}

// Holds says whether a request comes from the browser a sign-in was started
// in, its mark left there.
func (returns *Returns) Holds(request *http.Request, back, state string) bool {
	address, err := url.Parse(back)
	if err != nil {
		return false
	}
	mark, err := request.Cookie(cookieName(state, address))
	return err == nil && hmac.Equal([]byte(mark.Value), []byte(returns.markOf(state)))
}

// Pressed reads what the page Ask answers with sends back: what the browser
// had come back with from the service, and whether they pressed Connect or
// Cancel. ok is false for a press of no such page, or one pressed before or
// too late.
func (returns *Returns) Pressed(response http.ResponseWriter, request *http.Request) (query url.Values, connect, ok bool) {
	request.Body = http.MaxBytesReader(response, request.Body, 4096)
	if site := request.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" || request.ParseForm() != nil {
		return nil, false, false
	}
	returns.mu.Lock()
	defer returns.mu.Unlock()
	once := request.PostForm.Get("once")
	one, ok := returns.asked[once]
	delete(returns.asked, once)
	if !ok || returns.now().After(one.expires) {
		return nil, false, false
	}
	return one.query, request.PostForm.Get("answer") == "connect", true
}

// keep holds what a browser came back with until it is pressed on, and
// answers the value that names it, good once. A page read again has another,
// the one before it good no more.
func (returns *Returns) keep(query url.Values) string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	once, now := base64.RawURLEncoding.EncodeToString(raw), returns.now()
	returns.mu.Lock()
	defer returns.mu.Unlock()
	for key, old := range returns.asked {
		if now.After(old.expires) || old.query.Get("state") == query.Get("state") {
			delete(returns.asked, key)
		}
	}
	returns.asked[once] = waiting{query: query, expires: now.Add(Life)}
	return once
}

// markOf is the mark of a sign-in: nothing its address tells.
func (returns *Returns) markOf(state string) string {
	sum := hmac.New(sha256.New, returns.key)
	sum.Write([]byte(state))
	return base64.RawURLEncoding.EncodeToString(sum.Sum(nil))
}

// cookieName is a sign-in's own, so several may be under way in a browser.
// At an https address it begins as a browser takes from that address alone
// (__Host-): another machine of the same parent domain, a tailnet's
// neighbour, can put no mark of its own sign-in in someone's browser under it.
func cookieName(state string, back *url.URL) string {
	sum := sha256.Sum256([]byte(state))
	name := "leafen-return-" + hex.EncodeToString(sum[:8])
	if back.Scheme == "https" {
		return "__Host-" + name
	}
	return name
}

// cookie is a mark, unread by scripts; Lax, since it is the service's page
// that sends people there. It goes to the return address alone, but at https
// to the whole server, as its name asks of it.
func cookie(state, value string, back *url.URL, seconds int) *http.Cookie {
	mark := &http.Cookie{Name: cookieName(state, back), Value: value, Path: back.Path, MaxAge: seconds, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if back.Scheme == "https" {
		mark.Path, mark.Secure = "/", true
	}
	return mark
}
