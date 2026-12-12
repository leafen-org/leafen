package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's app frame loads its files at an address that names the
// installed version and the organization it opens in, signed so a frame
// can't name another. It is the same at every opening of that version, so a
// browser that keeps a frame's files opens it again from its cache: Safari's
// engine does; Chrome reuses nothing a frame with no origin loaded, at any
// address, and gets them compressed instead
// (app_platform_frame_gzip.go). The address names no person and no end: it
// reads only the app's own files, while the install is on and runs that
// version, and the organization's strict mode is read as each file goes out.
// What the person may reach stays with the short-lived token the host page
// holds. A public guest's frame keeps a ticket that ends with its session
// (appFrameTicketFor).

const appFrameAddressMark = "f"

// appFrameAddressFor is the address part of an installed version's files in
// an organization.
func appFrameAddressFor(app core.App, installID, packageHash, tenancy string) (string, error) {
	secret, err := administratorSettingsSecret(app)
	if err != nil {
		return "", err
	}
	payload := appFrameAddressMark + "." + installID + "." + packageHash + "." + tenancy
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("leafen-app-frame-address\n" + payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18]), nil
}

// readAppFrameAddress returns the install a signed version address names,
// while it is on and runs that version, and whether the frame is under
// strict mode now.
func readAppFrameAddress(app core.App, payload, address string) (storedAppInstall, bool, error) {
	parts := strings.SplitN(payload, ".", 4)
	if len(parts) != 4 || parts[0] != appFrameAddressMark {
		return storedAppInstall{}, false, errAppNotUsable
	}
	expected, err := appFrameAddressFor(app, parts[1], parts[2], parts[3])
	if err != nil {
		return storedAppInstall{}, false, err
	}
	if !hmac.Equal([]byte(expected), []byte(address)) {
		return storedAppInstall{}, false, errAppNotUsable
	}
	install, err := loadAppInstall(app, parts[1])
	if err != nil || install.Status != "active" || install.PackageHash != parts[2] {
		return storedAppInstall{}, false, refusedUnlessStorage(errAppNotUsable, err)
	}
	return install, appStrictFor(app, parts[3]), nil
}
