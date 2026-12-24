package appdoc

import (
	"net/url"
	"strings"
)

// Where an app may send people back to once they let it in: a web address,
// and, for an app that uses PKCE, an address of a scheme of its own — a
// desktop or phone app's, such as myapp://oauth —, as Slack takes them.
// Either names a host. Schemes that run or read what they hold in place of
// opening an app are never one.

// RedirectAllowed says whether an app may send people back to an address.
func RedirectAllowed(redirect string, pkce bool) bool {
	at, err := url.Parse(redirect)
	if err != nil || at.Host == "" || strings.ContainsAny(redirect, " \t\n") {
		return false
	}
	switch at.Scheme {
	case "http", "https":
		return true
	case "", "javascript", "data", "file", "vbscript", "about", "blob":
		return false
	}
	return pkce
}

// Desktop says whether an address an app sends people back to is a desktop
// one, as Slack calls it: of a scheme of its own, or this computer's for an
// app that uses PKCE. Such an app is let in by people alone, with no bot.
func Desktop(redirect string, pkce bool) bool {
	at, err := url.Parse(redirect)
	if err != nil {
		return false
	}
	if at.Scheme != "http" && at.Scheme != "https" {
		return true
	}
	host := at.Hostname()
	return pkce && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}

// Changed says what is wrong with a manifest as an app's next, given its
// last: PKCE, once opted in, stays on, as Slack keeps it.
func (manifest Manifest) Changed(was Manifest) []Problem {
	if was.OAuth.PKCE && !manifest.OAuth.PKCE {
		return []Problem{{Message: "PKCE cannot be disabled once enabled", Pointer: "/oauth_config/pkce_enabled"}}
	}
	return nil
}
