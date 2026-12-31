//go:build !leafen_noapps

package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// heldHTMLAllowed is whether the organization draws HTML at all.
func heldHTMLAllowed(app core.App, organizationID string) (bool, error) {
	return userHTMLAllowed(app, organizationID)
}
