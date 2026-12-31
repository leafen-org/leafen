package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The steps of a button — a page's, kept in its block's content, or a
// database's, in its property's settings — and of a database's automation
// keep words too, with mentions in them: a confirmation's, a notification's
// or an email's message, a value written out, the blocks a step puts in. They
// go to their reader as the page's own words do
// (content_graph_reader_mentions.go): a page mention they can't open in
// marks, a page link closed to them without its title; and written back so,
// the titles are put in again (content_graph_writer_mentions.go). A run takes
// the steps as kept, and what it asks whoever pressed names no page closed to
// them either.

// Where a button's steps are kept: in a block's content and in a property's
// settings.
const (
	buttonBlockStepsKey    = "buttonActionDocument"
	buttonPropertyStepsKey = "button"
)

// stepWordsFields are the words a step keeps and the spans that spell them.
var stepWordsFields = [][2]string{{"message", "messageSpans"}, {"value", "spans"}}

// stepsAsRead reads a button's or an automation's steps as their reader
// reads them.
func stepsAsRead(value any, closer func() searchMentionCloser) {
	walkSteps(value, func(step map[string]any, wordsKey string, spans []any) {
		spelled := graphSpansWords(spans)
		if graphSpansAsRead(spans, closer) {
			respellStepWords(step, wordsKey, spelled, spans)
		}
	}, func(block map[string]any) { graphBlockAsRead(block, closer) })
}

// publicStepsAsRead is stepsAsRead for a public page's visitor, a step that
// sends something by its kind alone (settings_sending_steps.go).
func publicStepsAsRead(value any, closer func() searchMentionCloser) {
	closeSendingSteps(value)
	stepsAsRead(value, closer)
}

// stepsAsStored puts back, in steps written through the app, what their
// writer's reading left out.
func stepsAsStored(app core.App, names *restoredNames, value any) {
	walkSteps(value, func(step map[string]any, wordsKey string, spans []any) {
		spelled := graphSpansWords(spans)
		restoreContentSpans(names, spans)
		respellStepWords(step, wordsKey, spelled, spans)
	}, func(block map[string]any) {
		content, _ := block["content"].(map[string]any)
		restoreContentAsStored(app, names, map[string]string{}, content, true)
	})
}

// propertyStepsAsRead reads a button property's steps, in its settings, as
// the database's reader reads them.
func propertyStepsAsRead(property map[string]any, closer func() searchMentionCloser) {
	config, _ := property["config"].(map[string]any)
	if steps, ok := config[buttonPropertyStepsKey]; ok {
		stepsAsRead(steps, closer)
	}
}

// propertyConfigAsRead is a property's settings as they are kept, as the
// database's reader reads them.
func propertyConfigAsRead(propertyType string, config json.RawMessage, closer func() searchMentionCloser) json.RawMessage {
	if propertyType != graphValueTypeButton {
		return config
	}
	return rawStepsAsRead(config, closer)
}

// rowPagePropertiesAsRead puts the properties a database page shows, and
// those of the databases its relations name, as its reader reads them.
func rowPagePropertiesAsRead(page *databaseRowPageSnapshot, closer func() searchMentionCloser) {
	read := func(properties []databaseRowPagePropertyWire) {
		for index, property := range properties {
			properties[index].Config = propertyConfigAsRead(property.Type, property.Config, closer)
		}
	}
	read(page.Properties)
	for _, properties := range page.RelatedProperties {
		read(properties)
	}
}

// automationsAsRead puts a database's automations as their reader reads them.
func automationsAsRead(app core.App, readerID string, automations []databaseAutomationDefinitionResponse) error {
	closer := readerCloser(app, readerID)
	settings := newSettingsSight(app, readerID)
	for index := range automations {
		if err := settings.automation(&automations[index]); err != nil {
			return err
		}
		if err := heldAutomationAsRead(app, settings, &automations[index]); err != nil {
			return err
		}
		automations[index].ActionDocument = rawStepsAsRead(automations[index].ActionDocument, closer)
	}
	return nil
}

// automationChangeAsRead is the answer to a change of an automation, as who
// made the change reads it.
func automationChangeAsRead(app core.App, readerID string, change databaseAutomationMutationResponse) databaseAutomationMutationResponse {
	read := []databaseAutomationDefinitionResponse{change.Definition}
	if automationsAsRead(app, readerID, read) != nil {
		// Made, but not read as they see it: its steps go unsaid.
		read[0].ActionDocument, read[0].Trigger = json.RawMessage(`{}`), databaseAutomationTrigger{Type: read[0].Trigger.Type}
	}
	change.Definition = read[0]
	return change
}

// respellStepWords gives a step's words, while its spans spelled them, again
// from the spans; a message is kept without the spaces around it.
func respellStepWords(step map[string]any, wordsKey, spelled string, spans []any) {
	switch words, _ := step[wordsKey].(string); words {
	case "":
	case spelled:
		step[wordsKey] = graphSpansWords(spans)
	case strings.TrimSpace(spelled):
		step[wordsKey] = strings.TrimSpace(graphSpansWords(spans))
	}
}

// walkSteps passes each list of words with mentions in a steps document, and
// each block its steps put in, wherever they stand in it.
func walkSteps(value any, words func(step map[string]any, wordsKey string, spans []any), block func(map[string]any)) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			walkSteps(item, words, block)
		}
	case map[string]any:
		for _, field := range stepWordsFields {
			if spans, ok := typed[field[1]].([]any); ok {
				words(typed, field[0], spans)
			}
		}
		_, kind := typed["type"].(string)
		_, content := typed["content"].(map[string]any)
		if kind && content {
			block(typed)
		}
		for key, item := range typed {
			if key != "content" && key != "spans" && key != "messageSpans" {
				walkSteps(item, words, block)
			}
		}
	}
}

// rawStepsAsRead is a steps document as it is kept, as its reader reads it.
func rawStepsAsRead(raw json.RawMessage, closer func() searchMentionCloser) json.RawMessage {
	if !structureNamesPages(raw) {
		return raw
	}
	var document any
	if json.Unmarshal(raw, &document) != nil {
		return raw
	}
	closed := false
	stepsAsRead(document, notingClosed(closer, &closed))
	if !closed {
		return raw
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return raw
	}
	return encoded
}

// rawStepsAsStored is a steps document as its writer sent it, its titles put
// back, over the one stored ("" for none). One whose titles weren't read isn't
// saved: names says so.
func rawStepsAsStored(app core.App, names *restoredNames, stored string, raw json.RawMessage) json.RawMessage {
	if !holdsReadersMarks(string(raw)) {
		return raw
	}
	var document any
	if json.Unmarshal(raw, &document) != nil {
		return raw
	}
	if config, ok := document.(map[string]any); ok {
		names.takeFieldsAsKept(config, stored, []string{buttonPropertyStepsKey}, func(kept map[string]any) map[string]any {
			read := map[string]any{}
			if encoded, err := json.Marshal(kept); err != nil || json.Unmarshal(encoded, &read) != nil {
				return nil
			}
			stepsAsRead(read, names.closer)
			return read
		})
	}
	stepsAsStored(app, names, document)
	encoded, err := json.Marshal(document)
	names.fail(err)
	return encoded
}

// automationStepsAsStored is an automation's steps as its writer sent them,
// the titles and the steps closed to who read them that it keeps
// (automationID, "" for a new one) put back.
func automationStepsAsStored(app core.App, automationID string, steps json.RawMessage) (json.RawMessage, error) {
	names, stored := newRestoredNames(nil), ""
	if automationID != "" && holdsReadersMarks(string(steps)) {
		stored = names.readWritten(app, `SELECT [[action_json]] FROM {{leafen_database_automation_definitions}} WHERE [[id]] = {:id}`, automationID)
	}
	restored := rawStepsAsStored(app, names, stored, steps)
	if names.failed != nil {
		return restored, names.failed
	}
	return automationClosedStepsAsStored(app, automationID, restored)
}

// restorePropertyAsStored puts back the titles in a button property's
// settings, and in those its writer read before the change.
func restorePropertyAsStored(app core.App, names *restoredNames, property *graphProperty) {
	base := json.RawMessage(nil)
	if property.Base != nil {
		base = property.Base.Config
	}
	if !holdsReadersMarks(string(property.Config)) && !holdsReadersMarks(string(base)) {
		return
	}
	stored := names.readWritten(app, `SELECT [[config]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id} LIMIT 1`, property.ID)
	property.Config = rawStepsAsStored(app, names, stored, property.Config)
	if property.Base != nil {
		read := *property.Base
		read.Config = rawStepsAsStored(app, names, stored, base)
		property.Base = &read
	}
}

// confirmationAsRead is what a run asks whoever pressed its button, as they
// read it.
func confirmationAsRead(app core.App, readerID string, asked *interactiveAutomationConfirmation) *interactiveAutomationConfirmation {
	if asked == nil || !hasAutomationMessageMentions(asked.MessageSpans) {
		return asked
	}
	closer := readerCloser(app, readerID)
	read := *asked
	read.MessageSpans = append([]interactiveAutomationMessageSpan(nil), asked.MessageSpans...)
	spelled, words := "", ""
	for index, span := range read.MessageSpans {
		spelled += span.Text
		if reach := searchMentionReach(closer(), span.Mention, span.PageID, "", ""); reach != mentionOpens {
			read.MessageSpans[index].Text = unnamedMentionWords(reach, true)
		}
		words += read.MessageSpans[index].Text
	}
	if read.Message == strings.TrimSpace(spelled) || read.Message == spelled {
		read.Message = strings.TrimSpace(words)
	}
	return &read
}
