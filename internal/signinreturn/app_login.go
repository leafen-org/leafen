package signinreturn

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// The addresses of an app's outside login that comes back to its person's own
// computer (internal/platform/oauth_begun.go), as the server makes them and
// the Leafen app there opens and listens at them: one rule, so the two can't
// differ on what such a login is.

const (
	// AppLoginBack is where apps' logins come back at a server's own address;
	// one that comes to the person's computer has its service's host after it.
	AppLoginBack = "/a/_platform/oauth/callback"
	// AppLoginBegins is what the Leafen app opens in the computer's browser,
	// which the server sends on to the service.
	AppLoginBegins = "/a/_platform/oauth/begin"

	appLoginName  = "login"
	appReturnName = "back"
)

var (
	appLoginPath    = regexp.MustCompile(`^/a/_platform/oauth/callback/[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)
	appLoginStart   = regexp.MustCompile(`^/a/_platform/oauth/begin\?login=[A-Za-z0-9_-]{43}$`)
	appLoginExpects = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// AppLoginPath is the path a login at a service comes back by.
func AppLoginPath(service string) string {
	return AppLoginBack + "/" + strings.ToLower(service)
}

// AppLoginStart is the address on its server a login begins at, by what names it once.
func AppLoginStart(login string) string { return AppLoginBegins + "?" + appLoginName + "=" + login }

// AppLoginBegun is what a request to begin names: the login, and where the Leafen app listens.
func AppLoginBegun(query url.Values) (login, back string) {
	return query.Get(appLoginName), query.Get(appReturnName)
}

// AppLoginExpects is a state as the Leafen app is told it: enough to know it as it comes back.
func AppLoginExpects(state string) string {
	digest := sha256.Sum256([]byte("leafen-app-login-state\x00" + state))
	return hex.EncodeToString(digest[:])
}

// AppLogin is a login a server's page asks the Leafen app to go through: where
// it begins on that server, where the app is to listen, and the state it is to
// come back with (AppLoginExpects).
type AppLogin struct{ Start, Path, Host, Expects string }

// Goes says whether the app may go through it: it begins at the server itself,
// and comes back to this computer by a login's own path. A page has the app
// open nothing else, and listen at nothing else.
func (login AppLogin) Goes() bool {
	return appLoginStart.MatchString(login.Start) && appLoginPath.MatchString(login.Path) && !strings.Contains(login.Path, "..") &&
		(login.Host == "127.0.0.1" || login.Host == "localhost") && appLoginExpects.MatchString(login.Expects)
}

// Address is what the app opens in the browser: the login's start on its
// server (origin), with the port it listens at.
func (login AppLogin) Address(origin string, port int) string {
	return origin + login.Start + "&" + url.Values{appReturnName: {login.Back(port)}}.Encode()
}

// Back is where the service sends the browser back, to the app at that port.
func (login AppLogin) Back(port int) string {
	return "http://" + net.JoinHostPort(login.Host, strconv.Itoa(port)) + login.Path
}

// ComesBack says whether what the browser came back with is this login's.
func (login AppLogin) ComesBack(query url.Values) bool {
	return len(query["state"]) == 1 && AppLoginExpects(query.Get("state")) == login.Expects
}

// AppLoginBackAt says whether an address is where the Leafen app may listen
// for a login: this computer by the name its registration has (host), a port,
// and the login's own path (path), and nothing more.
func AppLoginBackAt(back, host, path string) bool {
	at, err := url.Parse(back)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(at.Port())
	return err == nil && port > 0 && port <= 65535 && back == "http://"+net.JoinHostPort(host, strconv.Itoa(port))+path
}
