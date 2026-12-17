package account

// AppRevocations are what the catalogs the server trusts revoked of the
// platform's apps — Leafen's own catalog, signed with its list key at each
// release, among them: signing keys by their fingerprint, which revokes
// every package they signed, and packages by their digest, each with why.
type AppRevocations struct {
	Keys, Digests map[string]string
}

// Revoked says why a package of digest signed by key ("" for one not
// signed) is revoked, "" for one that isn't.
func (revoked AppRevocations) Revoked(key, digest string) string {
	if why, found := revoked.Keys[key]; found && key != "" {
		return why
	}
	return revoked.Digests[digest]
}
