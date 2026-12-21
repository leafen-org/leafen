package messenger

import (
	"net/url"
	"strings"
)

// A picture another site keeps — a link's preview's, in an app's block or
// card, under the name an app posts by, in a canvas — is never asked of that
// site by whoever looks at it, which would tell it their address and when
// they read: the screens ask the server where each shows, as its pages do
// (the server's outside-image/addresses), and it reads them for everyone, as
// Slack's image proxy does. What apps and Slack's API are told of a message
// keeps the address it was given.

// signedPictures is where a server shows a picture on another site, at an
// address it signed for itself.
const signedPictures = "/outside-image/signed"

// itsOwnSite is where a picture is, of an address that shows it on a server:
// cards kept before they named their pictures' own addresses, and those of
// servers from before that, have one their own server signed, which opens
// nothing on another.
func itsOwnSite(address string) string {
	at, err := url.Parse(address)
	if err != nil || !strings.HasSuffix(at.Path, signedPictures) {
		return address
	}
	return at.Query().Get("url")
}
