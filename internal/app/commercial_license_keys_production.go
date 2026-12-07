//go:build leafen_release

package app

// The key Leafen signs its commercial licenses with, written here once by the
// maintainers when they make it (its private half stays encrypted, off this
// repository), as "<key id>": "<public half, base64url>". Until then a
// release trusts no license file: each shows as not verified, and nothing
// else changes.
var commercialLicenseKeys = map[string]string{}
