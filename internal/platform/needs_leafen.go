package platform

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"leafen.org/leafen/internal/account"
)

// A version of an app may need a newer Leafen than the server runs: its
// manifest names the oldest it installs on (minLeafen). A server older than
// that refuses it as it is reviewed or installed, saying which Leafen it
// needs, and the version installed stays. The need is read before anything
// else of the package counts: a manifest that uses what a later Leafen added
// doesn't read here at all, and that it needs that Leafen is why.

// mostManifestRead bounds what is read of a manifest that may not read whole.
const mostManifestRead = 4 << 20

// readForHere reads a package's zip as this server would install it, or
// refuses one that needs a newer Leafen (account.NeedsLeafen).
func (service *Service) readForHere(data []byte) (Package, error) {
	pack, err := readPackage(data)
	needs := pack.Manifest.MinLeafen
	if err != nil {
		needs = minLeafenOf(data)
	}
	if service.checks.NeedsLeafen != nil && needs != "" {
		if refusal := service.checks.NeedsLeafen(needs); refusal != nil {
			return Package{}, refusal
		}
	}
	return pack, err
}

// minLeafenOf is the oldest Leafen a package's manifest names, read apart
// from the rest of it, "" for none.
func minLeafenOf(data []byte) string {
	if len(data) > maxPackageBytes {
		return ""
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	opened, err := archive.Open(ManifestName)
	if err != nil {
		return ""
	}
	defer func() { _ = opened.Close() }()
	raw, err := io.ReadAll(io.LimitReader(opened, mostManifestRead))
	said := struct {
		MinLeafen string `json:"minLeafen"`
	}{}
	if err != nil || json.Unmarshal(raw, &said) != nil || !versionPattern.MatchString(said.MinLeafen) {
		return ""
	}
	return said.MinLeafen
}

// packageRefused is the refusal of a package that wasn't read or brought:
// needs_leafen with the version it needs and the server's, else code.
func packageRefused(code string, err error) *account.AppRefusal {
	older := (*account.NeedsLeafen)(nil)
	if !errors.As(err, &older) {
		return &account.AppRefusal{Status: http.StatusBadRequest, Body: refusalBody(code, err.Error())}
	}
	body := refusalBody("needs_leafen", older.Error())
	body["needs"], body["running"] = older.Needs, older.Running
	return &account.AppRefusal{Status: http.StatusConflict, Body: body}
}
