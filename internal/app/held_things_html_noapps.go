//go:build leafen_noapps

package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// heldHTMLAllowed is false in a server built without apps, which draws no HTML.
func heldHTMLAllowed(core.App, string) (bool, error) { return false, nil }
