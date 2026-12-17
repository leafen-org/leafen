//go:build !leafen_noapps

package platformmount

import (
	"errors"
	"strings"

	"leafen.org/leafen/internal/applisting"
	"leafen.org/leafen/internal/platform"
)

// What an app's entry carries for Leafen's list of apps beyond the package
// (the rules of the list): the devices it is made for, its source's
// license and what its version changed, from its manifest, and its
// screenshots on each device from a folder (--screenshots), written beside
// the catalog. With --listed the entry is held to all the list requires,
// as the list's own check holds it before anyone reviews it.

// listingAsked is what publish was given for the listing.
type listingAsked struct {
	pack                                          platform.Package
	folder, base, output, packageURL, iconLeftOut string
	listed                                        bool
}

// listingOf puts the listing into an entry, or says what the list still needs.
func listingOf(entry map[string]any, asked listingAsked) error {
	manifest := asked.pack.Manifest
	shots := map[string][]applisting.Shot{}
	if asked.folder != "" {
		read, err := applisting.Read(asked.folder)
		if err != nil {
			return err
		}
		shots = read
	}
	if asked.listed {
		missing := append(manifest.Unlisted(), applisting.Missing(shots, manifest.Devices)...)
		switch {
		case asked.iconLeftOut != "":
			missing = append(missing, "an icon the entry carries: "+asked.iconLeftOut)
		case applisting.IconProblem(manifest.Icon, asked.pack.Files[manifest.Icon]) != "":
			missing = append(missing, applisting.IconProblem(manifest.Icon, asked.pack.Files[manifest.Icon]))
		}
		if asked.packageURL == "" {
			missing = append(missing, "the package's address (--package-url)")
		}
		if len(missing) > 0 {
			return errors.New("Leafen's list of apps still needs:\n  - " + strings.Join(missing, "\n  - "))
		}
	}
	if len(shots) > 0 {
		placed, err := applisting.Place(shots, asked.output, manifest.ID, manifest.Version, asked.base)
		if err != nil {
			return err
		}
		entry["screenshots"] = placed
	}
	if len(manifest.Devices) > 0 {
		entry["devices"] = manifest.Devices
	}
	if manifest.License != "" {
		entry["license"] = manifest.License
	}
	if len(manifest.Changes) > 0 {
		entry["changes"] = manifest.Changes
	}
	return nil
}
