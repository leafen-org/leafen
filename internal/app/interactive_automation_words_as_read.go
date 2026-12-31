package app

import "encoding/json"

// The words whoever set a run up wrote in it — a message, a variable's, a
// page's its steps add — may mention a page by its name, and a page they add
// may take a template's. Whoever it runs as may not open that page, and reads
// its mention by no name wherever it stands as one. A formula makes text of
// it, and a mail and a Slack message are text: so what a run's formulas read of
// such words, and what it sends as text, is as its runner reads them, as a
// page's own cells are (rowAsRead). What a step writes keeps the mention.

// spansAsRead is words with their mentions as whoever the run runs as reads
// them, and those words' text; false where they read each by its name.
func (formulas *interactiveAutomationFormulas) spansAsRead(spans []graphTextSpan) ([]graphTextSpan, string, bool) {
	if len(spans) == 0 {
		return spans, "", false
	}
	if formulas.mentions == nil {
		formulas.mentions = databaseQueryMentions{}.reading(formulas.app, formulas.authorization.Workspace.PrincipalID)
	}
	if formulas.mentions == nil {
		return spans, "", false
	}
	return formulas.mentions.spansAsRead(spans)
}

// wordsAsRead is a variable's value as a formula reads it.
func (formulas *interactiveAutomationFormulas) wordsAsRead(value any) any {
	switch typed := value.(type) {
	case databaseFormulaRichText:
		if spans, _, hid := formulas.spansAsRead(typed); hid {
			return databaseFormulaRichText(spans)
		}
	case []any:
		for index := range typed {
			typed[index] = formulas.wordsAsRead(typed[index])
		}
	}
	return value
}

// sentWords is a mention written in a message a run sends as text.
func (formulas *interactiveAutomationFormulas) sentWords(actionType string, span interactiveAutomationMessageSpan) interactiveAutomationMessageSpan {
	if span.Mention != "page" || actionType != interactiveAutomationActionSendEmail && actionType != interactiveAutomationActionSendSlack {
		return span
	}
	if _, words, hid := formulas.spansAsRead([]graphTextSpan{{Text: span.Text, Mention: span.Mention, PageID: span.PageID}}); hid {
		span.Text = words
	}
	return span
}

// addedPageAsRead is what a page the run adds holds, as whoever it runs as reads it.
func (formulas *interactiveAutomationFormulas) addedPageAsRead(row *plannedInteractiveAutomationRow) (map[string]graphRowValue, error) {
	context, read := formulas.addedTo[row.DatabaseID]
	if !read {
		var err error
		if context, err = loadDatabaseQueryContext(formulas.app, storedDatabaseQueryJob{
			PrincipalID: formulas.authorization.Workspace.PrincipalID, WorkspaceID: formulas.authorization.Workspace.WorkspaceID,
			ContentOwnerID: formulas.authorization.Workspace.OwnerID, PageID: row.PageID, DataSourceID: row.DatabaseID,
		}); err != nil {
			return nil, err
		}
		if formulas.addedTo == nil {
			formulas.addedTo = map[string]databaseQueryContext{}
		}
		formulas.addedTo[row.DatabaseID] = context
	}
	values := make(map[string]graphRowValue, len(row.Values))
	for propertyID, cell := range row.Values {
		values[propertyID] = graphRowValue{Type: cell.Type, Value: json.RawMessage(cell.Value), Spans: cell.Spans}
	}
	return context.rowAsRead(storedDatabaseQueryRow{ID: row.ID, Values: values}).Values, nil
}
