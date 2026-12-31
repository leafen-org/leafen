//go:build leafen_noapps

package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A phone's own server has none of the review's checks, and asks for nothing to be reviewed.
func submitTakeLinkRoute(event *core.RequestEvent) error { return answerBringInNotReady(event) }
