package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's templates keep words with mentions in them, as its rows do: a
// text value's, and what its page's body holds. Its settings list them to
// everyone who reads the database, so they go as that reader reads the
// database's own cells and a page's graph (content_graph_reader_mentions.go):
// a page or database mention they can't open in marks, a page link closed to
// them without its title. A change of a template sends its values together,
// those its writer left as they read them too, and each such mention takes
// again the words the template keeps for it
// (content_graph_writer_mentions.go). A page made from a template takes the
// words as kept.

// databaseTemplatesAsRead puts the text values of the templates a database's
// settings list as readerID reads them.
func databaseTemplatesAsRead(app core.App, readerID string, templates []storedDatabaseToolbarTemplate) {
	read := func(template storedDatabaseToolbarTemplate, closer func() searchMentionCloser) storedDatabaseToolbarTemplate {
		template.Properties, template.PropertySpans = databaseTemplateValuesAsRead(template.Properties, template.PropertySpans, closer)
		return template
	}
	closer := readerCloserFor(app, readerID, func(closer func() searchMentionCloser) {
		for _, template := range templates {
			read(template, closer)
		}
	})
	for index, template := range templates {
		templates[index] = read(template, closer)
	}
}

// databaseTemplateValuesAsRead is a template's values and their formatting,
// as it keeps them, as its reader reads them: a value's words again from its
// spans where one of them is closed to the reader.
func databaseTemplateValuesAsRead(properties, propertySpans string, closer func() searchMentionCloser) (string, string) {
	if !structureNamesPages([]byte(propertySpans)) {
		return properties, propertySpans
	}
	values, spans := map[string]json.RawMessage{}, map[string][]graphTextSpan{}
	if json.Unmarshal([]byte(properties), &values) != nil || json.Unmarshal([]byte(propertySpans), &spans) != nil {
		return properties, propertySpans
	}
	closed := false
	for propertyID, written := range spans {
		read, marked := typedSpansAsRead(written, closer)
		if !marked {
			continue
		}
		words, err := json.Marshal(spelledName(read))
		if err != nil {
			continue
		}
		spans[propertyID], values[propertyID], closed = read, words, true
	}
	if !closed {
		return properties, propertySpans
	}
	readValues, valuesErr := json.Marshal(values)
	readSpans, spansErr := json.Marshal(spans)
	if valuesErr != nil || spansErr != nil {
		return properties, propertySpans
	}
	return string(readValues), string(readSpans)
}

// databaseTemplateBodyAsRead is a template page's body with its plain text,
// as the template's editor takes it, as readerID reads it.
func databaseTemplateBodyAsRead(app core.App, readerID, templateID string) ([]map[string]any, error) {
	blocks, texts, err := loadDatabaseTemplatePageBody(app, templateID, false)
	if err != nil {
		return nil, err
	}
	settings := newSettingsSight(app, readerID)
	for _, block := range blocks {
		if _, err := settings.block(templateID, block); err != nil {
			return nil, err
		}
	}
	workspaceID := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_database_templates}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": templateID}), &workspaceID); err != nil {
		return nil, err
	}
	if err := heldBlocksAsRead(app, readerID, workspaceID, templateID, blocks); err != nil {
		return nil, err
	}
	walk := func(closer func() searchMentionCloser) {
		for index, block := range blocks {
			content, _ := block["content"].(map[string]any)
			graphBlockAsRead(map[string]any{"type": block["type"], "pageId": templateID, "content": content}, closer)
			if read, marked := typedSpansAsRead(texts[index], closer); marked {
				content["text"] = spelledName(read)
			}
		}
	}
	walk(readerCloserFor(app, readerID, walk))
	return blocks, nil
}

// rowGraphValuesAsRead is a row's cells, as they are kept, as readerID reads
// them: a text's words again from its spans where one is closed to them.
func rowGraphValuesAsRead(app core.App, readerID string, values map[string]graphRowValue) map[string]graphRowValue {
	closer := readerCloser(app, readerID)
	read := make(map[string]graphRowValue, len(values))
	for propertyID, value := range values {
		if spans, marked := typedSpansAsRead(value.Spans, closer); marked {
			value.Spans = spans
			if words, err := json.Marshal(spelledName(spans)); err == nil {
				value.Value = words
			}
		}
		read[propertyID] = value
	}
	return read
}

// databaseTemplateWriteAsStored is a change of a template with what its
// writer's reading left out put back: in its values, from what the template
// keeps (nothing, for a new one), and in the body a new one is given.
func databaseTemplateWriteAsStored(
	app core.App, writerID string, kept storedDatabaseToolbarTemplate, operation databaseToolbarConfigMutationOperation,
) (databaseToolbarConfigMutationOperation, error) {
	names := newRestoredNames(readerCloser(app, writerID))
	names.takeWritten(kept.PropertySpans)
	var err error
	if operation.Properties, operation.PropertySpans, err = databaseTemplateValuesAsStored(
		app, names, writerID, kept.PropertySpans, operation.Properties, operation.PropertySpans,
	); err != nil {
		return operation, err
	}
	operation.Blocks = databaseTemplateBlocksAsStored(app, names, operation.Blocks)
	return operation, names.failed
}

// databaseTemplateValuesAsStored puts back the mentions of a template's
// values. A value given without its formatting tells them by their marks:
// the words as its writer reads the value kept are that value, and other
// words keep each mention whose marks they still hold (renamedWithMentions).
func databaseTemplateValuesAsStored(
	app core.App, names *restoredNames, writerID, keptSpans string, properties, propertySpans json.RawMessage,
) (json.RawMessage, json.RawMessage, error) {
	if !holdsMentionMarks(string(properties)) && !holdsMentionMarks(string(propertySpans)) {
		return properties, propertySpans, nil
	}
	values, spans, kept := map[string]json.RawMessage{}, map[string][]graphTextSpan{}, map[string][]graphTextSpan{}
	if len(properties) > 0 && json.Unmarshal(properties, &values) != nil || len(propertySpans) > 0 && json.Unmarshal(propertySpans, &spans) != nil {
		// What isn't values by property is refused where they are checked.
		return properties, propertySpans, nil
	}
	if keptSpans != "" {
		if err := json.Unmarshal([]byte(keptSpans), &kept); err != nil {
			return nil, nil, err
		}
	}
	closer := readerCloser(app, writerID)
	for propertyID, raw := range values {
		words := ""
		if !holdsMentionMarks(string(raw)) || json.Unmarshal(raw, &words) != nil {
			continue
		}
		written := spans[propertyID]
		if spelledName(written) == words {
			for index, span := range written {
				if searchMentionHasNoWords(span.Mention) && holdsMentionMarks(span.Text) {
					written[index].Text = names.wordsOfMarks(span.Text, span.Mention, span.PageID, span.BlockID, span.DatabaseID)
				}
			}
		} else if read, _ := typedSpansAsRead(kept[propertyID], closer); readAs(words, spelledName(read)) {
			written = kept[propertyID]
		} else {
			_, written = renamedWithMentions(words, read, kept[propertyID])
		}
		encoded, err := json.Marshal(spelledName(written))
		if err != nil {
			return nil, nil, err
		}
		values[propertyID], spans[propertyID] = encoded, written
	}
	storedValues, err := json.Marshal(values)
	if err != nil {
		return nil, nil, err
	}
	storedSpans, err := json.Marshal(spans)
	return storedValues, storedSpans, err
}

// databaseTemplateBlocksAsStored puts back what a reading left out of the
// body a new template is given. Words given plain (databaseTemplateBodyAsRead)
// say no more of a mention than its marks, which are not kept.
func databaseTemplateBlocksAsStored(app core.App, names *restoredNames, raw json.RawMessage) json.RawMessage {
	if !holdsReadersMarks(string(raw)) {
		return raw
	}
	blocks := []map[string]any{}
	if json.Unmarshal(raw, &blocks) != nil {
		return raw
	}
	for _, block := range blocks {
		content, ok := block["content"].(map[string]any)
		if !ok {
			continue
		}
		restoreContentAsStored(app, names, map[string]string{}, content, true)
		if text, plain := content["text"].(string); plain {
			content["text"] = withoutMentionMarks(text)
		}
	}
	encoded, err := json.Marshal(blocks)
	names.fail(err)
	return encoded
}
