package app

import (
	"bytes"
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// Once a day the server asks whether a signed static list changed, from a
// file named by its format (release-v1.json) under one address: the release
// notice — the latest version and whether it is a security release. A later
// format is published under its own name beside the earlier one, so a server
// keeps reading the format it knows; the list refuses any field it doesn't
// know (2026-10-17: one list whose name never changed would have left every
// installed server without notices the day a field was added). Its key is
// trusted for that list only. Nothing about the instance is sent. The list
// counts only when its key signed it and every field passes the checks here;
// otherwise the release keeps the list bundled with it.

const (
	releaseNoticeEnvelopeFormat = "leafen-release-notice/1"
	// The file a server of this format reads, under the list address.
	releaseNoticeFile = "release-v1.json"
)

// The keys each list may be signed with are a build's own: development
// builds trust the development keys (release_keys_development.go), release
// builds only the production keys (release_keys_production.go, checked in
// release_keys.go).

// officialReleasePages are where an update notice may send an administrator:
// the release notes and upgrade guide are Leafen's own, so a stolen key can't
// point every server at a download of its choosing.
var officialReleasePages = []string{"https://github.com/leafen-org/leafen/releases"}

//go:embed release_notice_bundled.json
var bundledReleaseNotice []byte

const maxReleaseManifestBytes = 1 << 20

var (
	errReleaseManifestInvalid   = errors.New("LEAFEN_RELEASE_MANIFEST_INVALID")
	errReleaseManifestSignature = errors.New("LEAFEN_RELEASE_MANIFEST_SIGNATURE")
)

type releaseManifestEnvelope struct {
	Format    string `json:"format"`
	KeyID     string `json:"keyId"`
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

// releaseNotice is the release notice list.
type releaseNotice struct {
	Format   int                   `json:"format"`
	IssuedAt string                `json:"issuedAt"`
	Latest   releaseManifestLatest `json:"latest"`
}

type releaseManifestLatest struct {
	Version    string `json:"version"`
	Security   bool   `json:"security"`
	NotesURL   string `json:"notesUrl"`
	UpgradeURL string `json:"upgradeUrl"`
}

// verifyReleaseEnvelope checks a fetched envelope of a format against that
// list's keys, returning the key that signed it and the signed payload.
func verifyReleaseEnvelope(raw []byte, format string, keys map[string]string) (string, []byte, error) {
	envelope := releaseManifestEnvelope{}
	if len(raw) > maxReleaseManifestBytes || json.Unmarshal(raw, &envelope) != nil || envelope.Format != format {
		return "", nil, errReleaseManifestInvalid
	}
	encodedKey, trusted := keys[envelope.KeyID]
	publicKey, keyErr := base64.RawURLEncoding.DecodeString(encodedKey)
	payload, payloadErr := base64.StdEncoding.DecodeString(envelope.Payload)
	signature, signatureErr := base64.StdEncoding.DecodeString(envelope.Signature)
	if !trusted || keyErr != nil || len(publicKey) != ed25519.PublicKeySize || payloadErr != nil ||
		signatureErr != nil || !ed25519.Verify(ed25519.PublicKey(publicKey), payload, signature) {
		return "", nil, errReleaseManifestSignature
	}
	return envelope.KeyID, payload, nil
}

// decodeReleaseList reads a list's payload, refusing a field it doesn't know,
// a format other than 1 and an issue time in the future.
func decodeReleaseList(payload []byte, target any, format *int, issuedAt *string, now time.Time) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || *format != 1 {
		return errReleaseManifestInvalid
	}
	issued, err := time.Parse(time.RFC3339, *issuedAt)
	if err != nil || issued.After(now.Add(24*time.Hour)) {
		return errReleaseManifestInvalid
	}
	return nil
}

func parseReleaseNotice(payload []byte, now time.Time) (releaseNotice, error) {
	notice := releaseNotice{}
	if err := decodeReleaseList(payload, &notice, &notice.Format, &notice.IssuedAt, now); err != nil {
		return releaseNotice{}, err
	}
	if _, ok := parseReleaseVersion(notice.Latest.Version); !ok ||
		!officialReleasePage(notice.Latest.NotesURL) || !officialReleasePage(notice.Latest.UpgradeURL) {
		return releaseNotice{}, errReleaseManifestInvalid
	}
	return notice, nil
}

// bundledReleaseNoticePayload is the release notice this release shipped
// with.
func bundledReleaseNoticePayload() releaseNotice {
	notice, err := parseReleaseNotice(bundledReleaseNotice, releaseListTrusted)
	if err != nil {
		panic("bundled release notice is invalid")
	}
	return notice
}

// officialReleasePage reports a link to one of Leafen's own release pages.
func officialReleasePage(raw string) bool {
	if !validReleaseLink(raw) {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	for _, page := range officialReleasePages {
		base, err := url.Parse(page)
		if err == nil && parsed.Scheme == base.Scheme && strings.EqualFold(parsed.Host, base.Host) &&
			(parsed.Path == base.Path || strings.HasPrefix(parsed.Path, base.Path+"/")) {
			return true
		}
	}
	return false
}

func validReleaseLink(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && len(raw) <= 512 && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil &&
		strings.IndexFunc(raw, unicode.IsSpace) < 0
}
