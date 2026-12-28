package account

import "errors"

// CatalogPackage is an app on the app platform as a catalog the server
// trusts lists it, with its package downloaded and found to be the one the
// entry names by its SHA-256: what the platform installs from the catalog
// once the package also matches the rest of the entry — its id and version,
// its digest, and the key whose fingerprint the entry names, which must have
// signed it (Checks.CatalogPackage).
type CatalogPackage struct {
	// Data is the package, whole.
	Data []byte
	// ID, Version, KeyFingerprint and Digest are the entry's: the package's
	// manifest id and version, its signing key's fingerprint ("" where the
	// catalog names none) and its digest over its files ("" for none).
	ID, Version, KeyFingerprint, Digest string
	// SHA256 is the entry's of the package itself.
	SHA256 string
	// Catalog names the catalog, as the administrator calls it, and
	// Official says it is Leafen's own list, which takes only the versions
	// it reviewed.
	Catalog  string
	Official bool
	// Repo is where the entry says the app's source is, a GitHub repository's
	// owner/name, "" where it names none GitHub could have.
	Repo string
	// NewerVersion is the app's newest in the catalog, and NewerNeeds the
	// Leafen it needs, where this server is too old for it and is given the
	// newest it can run; "" where this is the newest.
	NewerVersion, NewerNeeds string
}

// The kinds of Leafen's app packages: an app on the app platform's .zip and
// a page plugin's .leafenapp.
const (
	PackageKindServiceApp = "service-app"
	PackageKindPagePlugin = "page-plugin"
)

// GitHubPackage is a Leafen app's package a GitHub repository's release
// holds (Checks.GitHubPackage): the package, the repository (owner/name),
// the release's tag, the package's file name and its SHA-256.
type GitHubPackage struct {
	Data                    []byte
	Repo, Tag, File, SHA256 string
}

// NeedsLeafen is the refusal of a version of an app that needs a newer
// Leafen than this server runs: the oldest it installs on (its manifest's
// minLeafen, or its catalog entry's), and the server's own.
type NeedsLeafen struct {
	Needs, Running string
}

func (refusal *NeedsLeafen) Error() string {
	return "This version of the app needs Leafen " + refusal.Needs + " or later, and this server runs " + refusal.Running +
		". Update Leafen first; until then a version installed stays as it is."
}

// ErrOtherKind says a release holds a package of the other kind only: a
// page plugin's where an app on the app platform's was asked, or the reverse.
var ErrOtherKind = errors.New("the release holds a package of the other kind")

// GitHubRefusal is why a GitHub release's package wasn't brought: the
// reason as a fixed word a screen has a sentence for (github_limit_reached,
// github_several_packages …), and the sentence in English.
type GitHubRefusal struct {
	Reason, Message string
}

func (refusal *GitHubRefusal) Error() string { return refusal.Message }
