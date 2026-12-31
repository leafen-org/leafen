package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A button's email step goes out through the server's own mail, as an
// automation's does (database_automation_email.go). A key — an agent's, an
// integration's — saving a button with one while that mail isn't set up is
// refused with what turning such an automation on is refused with, as a Slack
// step this server can't post is (content_graph_button_slack_steps.go): it
// was saved without a word, and its maker told the person it was ready. The
// button's settings on screen say it at the step instead and save it, the
// mail perhaps being set up after. A step the button already had, unchanged,
// stays as it is.

// refuseButtonEmailSteps is why a key's content change can't save a button's
// email step, or nil.
func refuseButtonEmailSteps(app core.App, pageID string, operations []graphOperation) error {
	for index, operation := range operations {
		document, _, stored := buttonSlackDocument(app, pageID, index, operation)
		if err := refuseNewButtonEmailStep(app, document, stored); err != nil {
			return err
		}
	}
	return nil
}

// refuseTemplateButtonEmailSteps is refuseButtonEmailSteps for the buttons of
// the template bodies a database settings change writes.
func refuseTemplateButtonEmailSteps(app core.App, input databaseToolbarConfigMutationInput) error {
	for _, operation := range input.Operations {
		blocks := []graphBlock{}
		if len(operation.Blocks) == 0 || operation.TemplateID == nil || json.Unmarshal(operation.Blocks, &blocks) != nil {
			continue
		}
		for index := range blocks {
			document, _, stored := buttonSlackDocument(app, strings.TrimSpace(*operation.TemplateID), 0,
				graphOperation{Kind: graphOperationKindUpsertBlock, Block: &blocks[index]})
			if err := refuseNewButtonEmailStep(app, document, stored); err != nil {
				return err
			}
		}
	}
	return nil
}

func refuseNewButtonEmailStep(app core.App, document json.RawMessage, stored string) error {
	if !buttonEmailStepAdded(document, stored) {
		return nil
	}
	if sends, err := databaseAutomationServerSendsEmail(app); err != nil || sends {
		return err
	}
	return refusedFor(http.StatusConflict, errorCodeDatabaseAutomationEmailOff,
		"This server doesn't send email yet, so the button's email step can't run. "+
			"An administrator sets up the server's mail in Server admin → Email delivery; "+
			"or take out the email step. Then save the button.")
}

// buttonEmailStepAdded says whether a button's document holds an email step
// its stored one doesn't, or holds otherwise.
func buttonEmailStepAdded(document json.RawMessage, stored string) bool {
	had := buttonEmailSteps(json.RawMessage(stored))
	for id, step := range buttonEmailSteps(document) {
		if !sameJSON(step, had[id]) {
			return true
		}
	}
	return false
}

func buttonEmailSteps(document json.RawMessage) map[string]json.RawMessage {
	read := struct {
		Actions []json.RawMessage `json:"actions"`
	}{}
	steps := map[string]json.RawMessage{}
	if len(document) == 0 || json.Unmarshal(document, &read) != nil {
		return steps
	}
	for _, raw := range read.Actions {
		step := struct {
			ID   string `json:"id"`
			Type string `json:"type"`
			// One its writer read closed stays as it is kept (settings_as_written.go).
			Closed bool `json:"closed"`
		}{}
		if json.Unmarshal(raw, &step) == nil && step.Type == interactiveAutomationActionSendEmail && !step.Closed {
			steps[step.ID] = raw
		}
	}
	return steps
}
