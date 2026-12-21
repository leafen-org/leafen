//go:build !leafen_noapps

package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"leafen.org/leafen/internal/applisting"
)

// What a page plugin's entry carries for Leafen's list of apps beyond the
// package (the rules of the list), as an app on the app platform's does
// (internal/platformmount): the devices it is made for and what its version
// changed, given to publish since a page plugin's manifest names neither,
// its license from its manifest, its screenshots on each device from a
// folder, written beside the catalog, and its source's repository and
// whether it is a sample (internal/applisting). With --listed the entry is
// held to all the list requires.

type appPublishListing struct {
	screenshots, screenshotsURL, devices, changes, repo string
	listed, example                                     bool
}

func (listing *appPublishListing) flags(command *cobra.Command) {
	command.Flags().StringVar(&listing.screenshots, "screenshots", "", "a `folder` of the app's screenshots: mobile-1.png, desktop-1.png …")
	command.Flags().StringVar(&listing.screenshotsURL, "screenshots-url", "", "where the release will serve the screenshots (default: beside the catalog)")
	command.Flags().StringVar(&listing.devices, "devices", "", "what the app is made for: mobile, desktop or mobile,desktop")
	command.Flags().StringVar(&listing.changes, "changes", "", "a `file` of what the version changed: text in English, or JSON by language")
	command.Flags().BoolVar(&listing.listed, "listed", false, "hold the entry to what Leafen's list of apps requires (Leafen's own page plugins; the list takes no others)")
	command.Flags().StringVar(&listing.repo, "repo", "", "the source's GitHub repository, owner/name, which the app's details link to")
	command.Flags().BoolVar(&listing.example, "example", false, "mark the app as a sample, made to show how an app is built")
}

// fill puts the listing into a page plugin's entry, or says what the list still needs.
func (listing appPublishListing) fill(entry map[string]any, manifest appManifest, output, packageURL, icon, iconLeftOut string) error {
	devices := []string{}
	for _, device := range strings.Split(listing.devices, ",") {
		switch device = strings.TrimSpace(device); {
		case device == "":
		case device != applisting.Mobile && device != applisting.Desktop:
			return fmt.Errorf("--devices names mobile, desktop or both, not %q", device)
		default:
			devices = append(devices, device)
		}
	}
	changes := map[string]string{}
	if listing.changes != "" {
		raw, err := os.ReadFile(listing.changes)
		if err != nil {
			return err
		}
		if json.Unmarshal(raw, &changes) != nil {
			changes = map[string]string{"en": string(raw)}
		}
		for language, text := range changes {
			if changes[language] = strings.TrimSpace(text); changes[language] == "" {
				delete(changes, language)
			}
		}
	}
	shots := map[string][]applisting.Shot{}
	if listing.screenshots != "" {
		read, err := applisting.Read(listing.screenshots)
		if err != nil {
			return err
		}
		shots = read
	}
	if listing.listed {
		missing := applisting.Missing(shots, devices)
		for _, field := range []struct {
			name, where string
			text        map[string]string
		}{{"name", "name.en", manifest.Name}, {"description", "description.en", manifest.Description}, {"changes", "--changes", changes}} {
			if strings.TrimSpace(field.text["en"]) == "" {
				missing = append(missing, fmt.Sprintf("its %s in English (%s)", field.name, field.where))
			}
		}
		if len(devices) == 0 {
			missing = append(missing, "the devices it is made for (--devices)")
		}
		if manifest.License == "" {
			missing = append(missing, "its source's license (the manifest's license, such as MIT, or LicenseRef-<name> for your own)")
		} else if problem := applisting.LicenseProblem(manifest.License); problem != "" {
			missing = append(missing, fmt.Sprintf("its source's license in the form the list reads: %s (it says %q)", problem, manifest.License))
		}
		if icon == "" && iconLeftOut == "" {
			missing = append(missing, "an icon (the manifest's icon)")
		} else if iconLeftOut != "" {
			missing = append(missing, "an icon the entry carries: "+iconLeftOut)
		} else if _, data, found := strings.Cut(icon, ";base64,"); found {
			if raw, err := base64.StdEncoding.DecodeString(data); err == nil && applisting.IconProblem(manifest.Icon, raw) != "" {
				missing = append(missing, applisting.IconProblem(manifest.Icon, raw))
			}
		}
		if packageURL == "" {
			missing = append(missing, "the package's address (--package-url)")
		}
		if len(missing) > 0 {
			return errors.New("Leafen's list of apps still needs:\n  - " + strings.Join(missing, "\n  - "))
		}
	}
	if len(shots) > 0 {
		placed, err := applisting.Place(shots, output, manifest.ID, manifest.Version, listing.screenshotsURL)
		if err != nil {
			return err
		}
		entry["screenshots"] = placed
	}
	if len(devices) > 0 {
		entry["devices"] = devices
	}
	if len(changes) > 0 {
		entry["changes"] = changes
	}
	if listing.repo != "" {
		name, err := applisting.Repo(listing.repo)
		if err != nil {
			return err
		}
		entry["repo"] = name
	}
	if listing.example {
		entry["example"] = true
	}
	return nil
}
