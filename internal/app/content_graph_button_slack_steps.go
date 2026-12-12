package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A button's Slack step — a page's button block (its content's
// buttonActionDocument) or a database's button property (its config's
// button) — posts through one of this server's Slack connections, to a
// channel its bot sees, as a database automation's does
// (database_automation_slack_steps.go): a content change saving one that
// names another is refused with why, by the same rule, before the change's
// transaction, as the bot's channels are read from Slack (2026-12-09: a
// button saved with a Slack connection this server hasn't failed only when
// pressed). A template's body, which a database's settings change writes,
// is held to it too. A step the button already had, unchanged, stays as it is.

// refuseGraphChangeBeforeSaving is why a content change is refused for what it
// holds before its transaction: a row's presentation
// (refuseRowPresentationChanges), a block under one that takes none
// (refuseBlocksUnderLeafBlocks), or a button's Slack step that can't post.
func refuseGraphChangeBeforeSaving(app core.App, pageID string, input graphMutationInput) error {
	if err := refuseRowPresentationChanges(app, pageID, input); err != nil {
		return err
	}
	if err := refuseBlocksUnderLeafBlocks(app, pageID, input); err != nil {
		return err
	}
	return refuseButtonSlackSteps(app, pageID, input)
}

// refuseButtonSlackSteps is why a content change's button Slack steps can't
// post, or nil.
func refuseButtonSlackSteps(app core.App, pageID string, input graphMutationInput) error {
	reasons := []string{}
	for index, operation := range input.Operations {
		document, at, stored := buttonSlackDocument(app, pageID, index, operation)
		if len(databaseAutomationSlackSteps(document)) == 0 {
			continue
		}
		slack := automationSlackStepRefusals(document, at, func(_, reason string) error { return errors.New(reason) }).keeping(stored)
		for _, refusal := range slack.refusals() {
			reasons = append(reasons, refusal.Error())
		}
	}
	if len(reasons) == 0 {
		return nil
	}
	return graphRefused(errorCodeGraphInvalid, "Check the content change details.", "%s", strings.Join(reasons, "; "))
}

// refuseTemplateButtonSlackSteps is refuseButtonSlackSteps for the buttons
// of the template bodies a database settings change writes.
func refuseTemplateButtonSlackSteps(app core.App, input databaseToolbarConfigMutationInput) error {
	reasons := []string{}
	for index, operation := range input.Operations {
		blocks := []graphBlock{}
		if len(operation.Blocks) == 0 || operation.TemplateID == nil || json.Unmarshal(operation.Blocks, &blocks) != nil {
			continue
		}
		for blockIndex := range blocks {
			document, _, stored := buttonSlackDocument(app, strings.TrimSpace(*operation.TemplateID), 0,
				graphOperation{Kind: graphOperationKindUpsertBlock, Block: &blocks[blockIndex]})
			if len(databaseAutomationSlackSteps(document)) == 0 {
				continue
			}
			at := fmt.Sprintf("operations[%d].blocks[%d].content.buttonActionDocument.", index, blockIndex)
			slack := automationSlackStepRefusals(document, at, func(_, reason string) error { return errors.New(reason) }).keeping(stored)
			for _, refusal := range slack.refusals() {
				reasons = append(reasons, refusal.Error())
			}
		}
	}
	if len(reasons) == 0 {
		return nil
	}
	return databaseToolbarRefused("%s", strings.Join(reasons, "; "))
}

// buttonSlackDocument is the button document an operation saves, where the
// request holds it, and the one its button has now ("" for a new one).
func buttonSlackDocument(app core.App, pageID string, index int, operation graphOperation) (json.RawMessage, string, string) {
	switch {
	case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil && operation.Block.Type == graphBlockTypeButton:
		content := struct {
			Document json.RawMessage `json:"buttonActionDocument"`
		}{}
		if json.Unmarshal(operation.Block.Content, &content) != nil {
			return nil, "", ""
		}
		stored := ""
		// dropped read: a step kept unchanged is what it spares; unread, the step is checked as a new one
		_, _ = queryRow(app.DB().NewQuery(`SELECT json_extract([[content]], '$.buttonActionDocument') FROM {{leafen_blocks}}
			WHERE [[id]] = {:id} AND [[page_id]] = {:pageId} AND [[type]] = 'button'`).
			Bind(dbx.Params{"id": strings.TrimSpace(operation.Block.ID), "pageId": pageID}), &stored)
		return content.Document, fmt.Sprintf("operations[%d].block.content.buttonActionDocument.", index), stored
	case operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil && operation.Property.Type == graphValueTypeButton:
		config := struct {
			Document json.RawMessage `json:"button"`
		}{}
		if json.Unmarshal(operation.Property.Config, &config) != nil {
			return nil, "", ""
		}
		stored := ""
		// dropped read: a step kept unchanged is what it spares; unread, the step is checked as a new one
		_, _ = queryRow(app.DB().NewQuery(`SELECT json_extract([[config]], '$.button') FROM {{leafen_database_properties}}
			WHERE [[id]] = {:id} AND [[data_source_id]] = {:dataSourceId} AND [[type]] = 'button'`).
			Bind(dbx.Params{"id": strings.TrimSpace(operation.Property.ID), "dataSourceId": strings.TrimSpace(operation.Property.DataSourceID)}), &stored)
		return config.Document, fmt.Sprintf("operations[%d].property.config.button.", index), stored
	}
	return nil, "", ""
}
