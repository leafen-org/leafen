package platform

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"leafen.org/leafen/internal/account"
)

// What an app says of itself for the people who choose it: why it uses each
// service it asks for and how (why: {"pages": {"en": "…"}}), by language —
// what its administrator reads before they install it and each person
// before they let it, as a phone shows an app's reasons —, the devices it is
// made for, its source's license, and what this version changed. Leafen's
// list of apps takes an app only with each of them in English (Unlisted);
// an app installed from elsewhere may leave them out.

const (
	maxWhy     = 300
	maxChanges = 2000
)

// The devices an app may be made for: phones, and computers.
const (
	DeviceMobile  = "mobile"
	DeviceDesktop = "desktop"
)

// licensePattern is a license as an SPDX expression: MIT, Apache-2.0, (MIT OR GPL-3.0-or-later).
var licensePattern = regexp.MustCompile(`^[A-Za-z0-9(][A-Za-z0-9.+\-() ]{0,99}$`)

// checkAbout holds what an app says of itself to the rules.
func (manifest Manifest) checkAbout() error {
	for service, lines := range manifest.Why {
		if _, asked := manifest.Uses[service]; !asked {
			return fmt.Errorf("why[%q] must be a service uses names", service)
		}
		if err := checkLines(fmt.Sprintf("why[%q]", service), lines, maxWhy); err != nil {
			return err
		}
	}
	for index, device := range manifest.Devices {
		if device != DeviceMobile && device != DeviceDesktop || slices.Contains(manifest.Devices[:index], device) {
			return errors.New(`devices must name "mobile", "desktop" or both, each once`)
		}
	}
	if manifest.License != "" && !licensePattern.MatchString(manifest.License) {
		return errors.New("license must be an SPDX expression, such as MIT or Apache-2.0")
	}
	return checkLines("changes", manifest.Changes, maxChanges)
}

// checkLines holds a text given by language to the rules.
func checkLines(field string, lines map[string]string, most int) error {
	for language, line := range lines {
		if !languagePattern.MatchString(language) || strings.TrimSpace(line) == "" || len([]rune(line)) > most {
			return fmt.Errorf("%s %q must be a language tag and a text of 1–%d characters", field, language, most)
		}
	}
	return nil
}

// Unlisted is what Leafen's list of apps would still need of an app's
// manifest, a line each: its name and description in English, why it uses
// each service in English, the devices it is made for, its license and,
// in English, what this version changed.
func (manifest Manifest) Unlisted() []string {
	missing := []string{}
	if manifest.Name["en"] == "" {
		missing = append(missing, "name in English (name.en)")
	}
	if manifest.Description["en"] == "" {
		missing = append(missing, "a line on what it is for in English (description.en)")
	}
	for _, service := range sortedServices(manifest.Uses) {
		if manifest.Why[service]["en"] == "" {
			missing = append(missing, fmt.Sprintf("why it uses %s, in English (why.%s.en)", service, service))
		}
	}
	if len(manifest.Devices) == 0 {
		missing = append(missing, `the devices it is made for (devices: "mobile", "desktop" or both)`)
	}
	if manifest.License == "" {
		missing = append(missing, "its source's license (license, such as MIT)")
	}
	if manifest.Changes["en"] == "" {
		missing = append(missing, "what this version changed, in English (changes.en)")
	}
	return missing
}

// sortedServices are the services an app uses, by name.
func sortedServices(uses account.AppAccess) []string {
	services := make([]string, 0, len(uses))
	for service := range uses {
		services = append(services, service)
	}
	sort.Strings(services)
	return services
}

// devices are the devices an app says it is made for, none when it says nothing.
func (manifest Manifest) devices() []string {
	if manifest.Devices == nil {
		return []string{}
	}
	return manifest.Devices
}
