//go:build !leafen_release

package app

// The development license key signs test license files; its private half is
// in the private development repository only.
var commercialLicenseKeys = map[string]string{
	"leafen-license-dev-2026-12": developmentCommercialLicenseKey,
}
