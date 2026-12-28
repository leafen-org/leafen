//go:build leafen_noapps

package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A certified build leaves the app platform out: an organization's settings
// have no Apps there (organization_apps.go).
func registerOrganizationAppRoutes(*core.ServeEvent) {}

// nameOfPagesApp names no app there, none being in its pages.
func nameOfPagesApp(context.Context, string, string) string { return "" }
