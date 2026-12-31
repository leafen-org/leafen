//go:build leafen_noapps

package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A server built without apps takes no app actions in automations.

func normalizeInteractiveAutomationAppAction(*interactiveAutomationAction) error {
	return automationUnsupported("type run_app_action runs an app, and this server is built without apps")
}

func queueAutomationAppActions(_ core.App, _ databaseAutomationEvaluationCandidate, _ []interactiveAutomationAction, _ string, _ time.Time) error {
	return nil
}

func refuseInteractiveAutomationAppAction(core.App, pageAuthorization, interactiveAutomationAction) error {
	return nil
}

func automationAppActionAllowed(core.App, pageAuthorization, interactiveAutomationAction) (bool, error) {
	return false, nil
}
