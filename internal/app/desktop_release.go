package app

import (
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The desktop app's own update list (the Mac app and the Windows zip fetch a
// new version by themselves and switch to it the next time they start; the
// Microsoft Store updates its app). It is a list of its own beside the
// release notice, signed by the same release key, naming each system's file
// with its SHA-256; a file may come only from Leafen's GitHub releases (or,
// in development, from the address the lists themselves come from), so a
// stolen key alone can't hand the apps a file of its choosing.

// The list is desktop-v2.json. Mac apps up to 0.7.2 read desktop-v1.json and
// hand a switch to a helper macOS ends as it starts (desktop/update_keep_darwin.go):
// offered any newer version they would end at every start instead of opening.
// That list is no longer served, so none of them hears of a newer version;
// their people install the new app over the old one themselves, once. Every
// file on the list is an "app-zip", the Windows zips too: apps that read
// desktop-v2.json refuse a list with a file of another kind, and the Windows
// zips that only said a newer version was out (before they updated
// themselves) read it as well — their people unzip the new version over the
// old one themselves, once.
const (
	desktopReleaseEnvelopeFormat = "leafen-desktop-release/1"
	desktopReleaseFile           = "desktop-v2.json"
	officialDesktopAssetPrefix   = "https://github.com/leafen-org/leafen/releases/download/"
)

// DesktopRelease is the newest desktop app and its files.
type DesktopRelease struct {
	Format   int            `json:"format"`
	IssuedAt string         `json:"issuedAt"`
	Version  string         `json:"version"`
	Security bool           `json:"security"`
	NotesURL string         `json:"notesUrl"`
	Assets   []DesktopAsset `json:"assets"`
}

// DesktopAsset is one system's file, zipped ("app-zip"): the macOS app
// bundle, or the Windows program folder.
type DesktopAsset struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// DesktopReleaseListURL is where the desktop app reads its update list, or
// "" while no list address is set.
func DesktopReleaseListURL() string {
	base := releaseListURL()
	if base == "" {
		return ""
	}
	return base + "/" + desktopReleaseFile
}

// ReleaseVersion is this build's version.
func ReleaseVersion() string { return leafenReleaseVersion }

// NewerReleaseVersion says whether a version comes after another.
func NewerReleaseVersion(candidate, current string) bool {
	next, nextOK := parseReleaseVersion(candidate)
	now, nowOK := parseReleaseVersion(current)
	return nextOK && nowOK && compareReleaseVersions(next, now) > 0
}

// ReadDesktopRelease checks a fetched desktop update list: the release
// key's signature, every field, and files only from where files may come.
func ReadDesktopRelease(raw []byte, now time.Time) (DesktopRelease, error) {
	_, payload, err := verifyReleaseEnvelope(raw, desktopReleaseEnvelopeFormat, releaseNoticeKeys)
	if err != nil {
		return DesktopRelease{}, err
	}
	release := DesktopRelease{}
	if err := decodeReleaseList(payload, &release, &release.Format, &release.IssuedAt, now); err != nil {
		return DesktopRelease{}, err
	}
	if _, ok := parseReleaseVersion(release.Version); !ok || !officialReleasePage(release.NotesURL) || len(release.Assets) == 0 {
		return DesktopRelease{}, errReleaseManifestInvalid
	}
	base := releaseListURL()
	for _, asset := range release.Assets {
		sum, err := hex.DecodeString(asset.SHA256)
		fromRelease := strings.HasPrefix(asset.URL, officialDesktopAssetPrefix)
		fromLists := base != "" && base != officialReleaseListURL && strings.HasPrefix(asset.URL, base+"/")
		if err != nil || len(sum) != 32 || asset.Size <= 0 || (!fromRelease && !fromLists) ||
			asset.Kind != "app-zip" {
			return DesktopRelease{}, errReleaseManifestInvalid
		}
	}
	return release, nil
}

// ReleaseNoticeURL is where the release notice is read, "" while no list
// address is set: the Linux desktop app, whose files the desktop update list
// doesn't name, hears of a newer version from it as the servers do.
func ReleaseNoticeURL() string {
	base := releaseListURL()
	if base == "" {
		return ""
	}
	return base + "/" + releaseNoticeFile
}

// ReadReleaseNotice checks a fetched release notice as the servers do and
// gives the version it names, with no files.
func ReadReleaseNotice(raw []byte, now time.Time) (DesktopRelease, error) {
	_, payload, err := verifyReleaseEnvelope(raw, releaseNoticeEnvelopeFormat, releaseNoticeKeys)
	if err != nil {
		return DesktopRelease{}, err
	}
	notice, err := parseReleaseNotice(payload, now)
	if err != nil {
		return DesktopRelease{}, err
	}
	return DesktopRelease{Format: notice.Format, IssuedAt: notice.IssuedAt, Version: notice.Latest.Version,
		Security: notice.Latest.Security, NotesURL: notice.Latest.NotesURL}, nil
}

// releaseListTrusted is the time a list already trusted is read at: one this
// release carries, or one fetched and kept, whose issue time was judged when
// it came. A clock set back never makes it refused (2026-10-18: a list this
// release carries, read as every page started, panicked on a machine whose
// clock was a day behind it).
var releaseListTrusted = time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC)

// ReleaseListNow is the time a fetched list is judged at: this machine's
// clock, or the list host's when this machine's is behind. A machine whose
// clock was set back — one without a clock battery before it syncs — would
// otherwise refuse every new list as issued in the future.
func ReleaseListNow(local time.Time, response *http.Response) time.Time {
	if response != nil {
		if served, err := http.ParseTime(response.Header.Get("Date")); err == nil && served.After(local) {
			return served.UTC()
		}
	}
	return local
}

// DesktopReleaseFromDevelopmentList says whether the lists come from an
// address other than Leafen's own, where the systems' publisher checks
// (notarization) are left to the developer.
func DesktopReleaseFromDevelopmentList() bool {
	base := releaseListURL()
	return base != "" && base != officialReleaseListURL
}

// ServesOthers says whether this server is reached from beyond the computer
// it runs on — its remote access is on — so the desktop app that runs it keeps
// running when its window closes and opens at login; an error says the
// setting wasn't read, which is not "off".
func ServesOthers(app core.App) (bool, error) {
	settings, err := loadServerTunnelSettings(app)
	if err != nil {
		return false, err
	}
	return settings.Mode != "" && settings.Mode != serverTunnelOff, nil
}

// reachedOnlyHere says whether the computer this server runs on alone
// reaches it: a desktop app's own server, which answers at its own address,
// with its remote access off. A server run by itself may be reached by its
// computer's network, or a proxy, whatever its remote access says.
func reachedOnlyHere(app core.App) bool {
	if localOwnerOf(app) == nil {
		return false
	}
	serves, err := ServesOthers(app)
	// dropped read: unread, it is taken for one others reach, whose ports work for this computer too
	if err != nil {
		return false
	}
	return !serves
}
