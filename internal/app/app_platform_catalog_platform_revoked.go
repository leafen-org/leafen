//go:build !leafen_noapps

package app

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A catalog revokes the platform's apps too (internal/platform): a signing
// key by its fingerprint, which stops every package it signed, or a package
// by its digest — the platform's digest over its files, not the page
// plugins' packageHash — in platformRevoked, made from the catalog folder's
// platform-revoked.json (leafen app catalog). Leafen's own catalog carries
// it at each release, signed with its list key like the rest of the index;
// a server reads it with the index, and one older than this field reads past
// it. The platform takes the list as last read (account.Checks.Revocations),
// refuses to install what it names and stops what is installed.

type appCatalogPlatformRevoke struct {
	Key    string `json:"key,omitempty"`
	Digest string `json:"digest,omitempty"`
	Reason string `json:"reason"`
}

const appCatalogPlatformRevokedMost = 5000

func init() {
	serviceAppRevocations = platformAppRevocations
}

// platformAppRevocationsProblem is what keeps an index's platformRevoked
// from being read, "" for nothing.
func platformAppRevocationsProblem(revoked []appCatalogPlatformRevoke) string {
	if len(revoked) > appCatalogPlatformRevokedMost {
		return fmt.Sprintf("revokes %d of the platform's keys and packages, over %d", len(revoked), appCatalogPlatformRevokedMost)
	}
	for position, entry := range revoked {
		if (entry.Key == "") == (entry.Digest == "") || entry.Key != "" && !appDigestPattern.MatchString(entry.Key) ||
			entry.Digest != "" && !appDigestPattern.MatchString(entry.Digest) {
			return fmt.Sprintf("platformRevoked[%d] names neither a key's 64-digit fingerprint nor a package's digest alone", position)
		}
	}
	return ""
}

// platformAppRevocations is everything the trusted catalogs revoke of the
// platform's apps, each with why — the catalog's name where it gives none.
func platformAppRevocations(app core.App) (account.AppRevocations, error) {
	revoked := account.AppRevocations{Keys: map[string]string{}, Digests: map[string]string{}}
	catalogs, err := loadAppCatalogs(app)
	if err != nil {
		return revoked, err
	}
	for _, catalog := range catalogs {
		index, ok := readAppCatalogIndex(catalog)
		if !ok || platformAppRevocationsProblem(index.PlatformRevoked) != "" {
			continue
		}
		for _, entry := range index.PlatformRevoked {
			why := appOneLine(entry.Reason, 300)
			if why == "" {
				why = catalog.Name
			}
			if entry.Key != "" {
				revoked.Keys[entry.Key] = why
			} else {
				revoked.Digests[entry.Digest] = why
			}
		}
	}
	return revoked, nil
}
