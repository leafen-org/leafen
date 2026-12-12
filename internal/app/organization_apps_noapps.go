//go:build leafen_noapps

package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A certified build leaves the app platform out: an organization's settings
// have no Apps there (organization_apps.go).
func registerOrganizationAppRoutes(*core.ServeEvent) {}
