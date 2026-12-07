package app

import (
	"errors"
	"strings"
)

// The key a commercial license file must be signed with is a build's own, as
// the lists' keys are (release_keys.go): a development build trusts the
// development license key (commercial_license_keys_development.go), whose
// private half signs test files only; a release build only Leafen's own
// (commercial_license_keys_production.go). Until that key is written there, a
// release trusts none and every file shows as not verified; nothing else
// changes, as nothing waits on a license.

// developmentCommercialLicenseKey is the development license key's public
// half, whatever name a file gives it.
const developmentCommercialLicenseKey = "3fKZyB3Z7nQeqYTaCP4t7jEZ47A4iGZG5w980YCv8B4"

// checkCommercialLicenseKeys refuses a release build that trusts the
// development license key.
func checkCommercialLicenseKeys(release bool, keys map[string]string) error {
	if !release {
		return nil
	}
	for id, key := range keys {
		if key == developmentCommercialLicenseKey || strings.Contains(id, "-dev-") {
			return errors.New("this release build trusts the development license key " + id)
		}
	}
	return nil
}
