package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// An action's words — a notification's, a mail's, Slack's or a bot's
// message — are written out, or one formula, as the message box takes one
// with Σ: computed when the action runs from the page
// that triggered it, the run's names (executionActor, pageCreator,
// executionTime, executionDate, triggerPage) and its variables, and sent as
// text as format() writes it. Written words may hold mentions, as "@" puts
// them in: a person, a page or a date, and what
// the run gives — the trigger page, one of its properties, who ran it, when,
// a variable — as the formula that reads it. Words keep their marks — bold,
// italic, underline, strikethrough, code and a link — as the message box
// keeps those typed or pasted. A notification and a
// button's confirmation show the mentions and marks; a mail, Slack and a bot
// read their text. A formula keeps the words it was made from, which come
// back when it is made words again.

// How a date mention shows its date (the editor's DATE_MENTION_FORMATS).
var automationMessageDateFormats = map[string]bool{"full": true, "short": true, "month_day_year": true, "day_month_year": true,
	"year_month_day": true, "relative": true}

var automationMessageDatePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d{1,3})?)?(?:Z|[+-]\d{2}:\d{2})?)?$`)

// normalizeAutomationMessage checks an action's words; with a formula, its
// written words go, but for the mentions it was made from.
func normalizeAutomationMessage(action *interactiveAutomationAction) bool {
	action.Message, action.MessageFormula = strings.TrimSpace(action.Message), strings.TrimSpace(action.MessageFormula)
	if len(action.MessageSpans) > 0 {
		text, ok := normalizeAutomationMessageSpans(action.MessageSpans)
		if !ok {
			return false
		}
		action.Message = text
	}
	if action.MessageFormula == "" {
		return boundedAutomationString(action.Message, interactiveAutomationMaxMessageRunes)
	}
	action.Message = ""
	formula := interactiveAutomationValueExpression{Kind: "formula", Expression: action.MessageFormula}
	return normalizeInteractiveAutomationFormula(&formula) == nil
}

// normalizeAutomationMessageSpans checks words with mentions in place and
// gives their text.
func normalizeAutomationMessageSpans(spans []interactiveAutomationMessageSpan) (string, bool) {
	if len(spans) > maxGraphTextPieces {
		return "", false
	}
	var text strings.Builder
	for index := range spans {
		span := &spans[index]
		if !utf8.ValidString(span.Text) {
			return "", false
		}
		kept := interactiveAutomationMessageSpan{Text: span.Text, Mention: span.Mention, Bold: span.Bold, Italic: span.Italic,
			Underline: span.Underline, Strikethrough: span.Strikethrough, Code: span.Code, Link: span.Link}
		if kept.Link != "" && (!validGraphHeldTextLink(kept.Link) || !boundedAutomationString(kept.Link, interactiveAutomationMaxMessageRunes)) {
			return "", false
		}
		switch span.Mention {
		case "":
		case "person":
			kept.UserID = span.UserID
			if !boundedAutomationString(kept.UserID, interactiveAutomationMaxIdentifierRunes) {
				return "", false
			}
		case "page":
			kept.PageID = span.PageID
			if !boundedAutomationString(kept.PageID, interactiveAutomationMaxIdentifierRunes) {
				return "", false
			}
		case "date":
			kept.Date, kept.DateEnd, kept.DateTimeZone = span.Date, span.DateEnd, span.DateTimeZone
			if automationMessageDateFormats[span.DateFormat] {
				kept.DateFormat = span.DateFormat
			}
			if !automationMessageDatePattern.MatchString(kept.Date) || (kept.DateEnd != "" && !automationMessageDatePattern.MatchString(kept.DateEnd)) ||
				(kept.DateTimeZone != "" && !boundedAutomationString(kept.DateTimeZone, interactiveAutomationMaxIdentifierRunes)) {
				return "", false
			}
		case "automation":
			formula := interactiveAutomationValueExpression{Kind: "formula", Expression: span.Automation}
			if normalizeInteractiveAutomationFormula(&formula) != nil ||
				(span.AutomationType != "" && !boundedAutomationString(span.AutomationType, interactiveAutomationMaxIdentifierRunes)) {
				return "", false
			}
			kept.Automation, kept.AutomationType = formula.Expression, span.AutomationType
		default:
			return "", false
		}
		*span = kept
		text.WriteString(span.Text)
	}
	return strings.TrimSpace(text.String()), true
}

// normalizeAutomationTextValue checks words with mentions written as a
// value — a text variable's, as "@" puts them in — and keeps their text as
// the value; words without a mention
// are their text alone.
func normalizeAutomationTextValue(value *interactiveAutomationValueExpression) error {
	var written string
	if json.Unmarshal(value.Value, &written) != nil {
		return automationRefused("value is the text its spans spell")
	}
	if _, ok := normalizeAutomationMessageSpans(value.Spans); !ok {
		return automationRefused("spans are at most %d, each text or a mention of a person, page or date", maxGraphTextPieces)
	}
	var text strings.Builder
	for _, span := range value.Spans {
		text.WriteString(span.Text)
	}
	if !automationMessageSpansShaped(value.Spans) {
		value.Spans = nil
	}
	value.Value, _ = json.Marshal(text.String())
	return nil
}

// resolveTextValue computes words with mentions as the run gives them, as
// rich text: a person, a page or a date as its mention, and what the run
// gives as a message reads it. Its mentions stay mentions where the value is
// set or said, as a variable's do, and all its words are given: a message's
// bound is a message's alone, and cut the value a property was set to. More
// words than a text value holds are refused as they come to so many: a step of
// a thousand mentions of one long text made gigabytes of them first.
func (formulas *interactiveAutomationFormulas) resolveTextValue(
	spans []interactiveAutomationMessageSpan, variables map[string]json.RawMessage,
) (json.RawMessage, error) {
	resolved, over, err := formulas.resolvedSpans(interactiveAutomationAction{MessageSpans: spans}, variables, maxGraphTextCharacters)
	if err != nil {
		return nil, automationFieldSaidAs(err, "messageSpans", "spans")
	}
	if over {
		return nil, automationRefused("spans give more than the %d characters a text holds", maxGraphTextCharacters)
	}
	text := make([]graphTextSpan, 0, len(resolved))
	for _, span := range resolved {
		text = append(text, graphTextSpan{Text: span.Text, Mention: span.Mention, UserID: span.UserID, PageID: span.PageID,
			Date: span.Date, DateEnd: span.DateEnd, DateTimeZone: span.DateTimeZone, Bold: span.Bold, Italic: span.Italic,
			Underline: span.Underline, Strikethrough: span.Strikethrough, Code: span.Code, Link: span.Link})
	}
	return json.Marshal(databaseFormulaOutput(databaseFormulaRich(text), true))
}

// resolveMessage computes an action's words from its formula, or its
// mentions of what the run gives, as the run plans it.
func (formulas *interactiveAutomationFormulas) resolveMessage(
	action interactiveAutomationAction, variables map[string]json.RawMessage,
) (interactiveAutomationAction, error) {
	if action.MessageFormula == "" {
		if len(action.MessageSpans) == 0 {
			return action, nil
		}
		return formulas.resolveMessageSpans(action, variables)
	}
	// A page, person or date the formula gives, alone or joined to words,
	// stays its mention, as the inbox shows one.
	if raw, err := formulas.evaluateValue(action.MessageFormula, variables); err == nil {
		switch raw.(type) {
		case databaseFormulaRichText, databaseFormulaReference, databaseFormulaDate, []any:
			dateText := formulas.messageDateText(action.MessageFormula, raw, variables)
			if spans := formulas.messageSpansOf(raw, dateText); hasAutomationMessageMentions(spans) {
				action.MessageFormula = ""
				action.Message, action.MessageSpans = boundedAutomationMessageSpans(spans)
				return action, nil
			}
		}
	}
	result, err := formulas.evaluateValue("format("+action.MessageFormula+")", variables)
	if err != nil {
		return action, automationFieldSaidAs(err, "expression", "messageFormula")
	}
	text := ""
	switch value := result.(type) {
	case string:
		text = value
	case databaseFormulaRichText:
		text = value.shown()
	default:
		encoded, _ := json.Marshal(databaseFormulaOutput(value, true))
		text = string(encoded)
	}
	if runes := []rune(strings.TrimSpace(text)); len(runes) > interactiveAutomationMaxMessageRunes {
		text = string(runes[:interactiveAutomationMaxMessageRunes])
	}
	action.Message, action.MessageFormula, action.MessageSpans = strings.TrimSpace(text), "", nil
	return action, nil
}

// messageDateText writes a date as format() writes the formula giving it, in
// the run's time zone.
func (formulas *interactiveAutomationFormulas) messageDateText(
	expression string, value any, variables map[string]json.RawMessage,
) func(any) string {
	if _, date := value.(databaseFormulaDate); date {
		if formatted, err := formulas.evaluateValue("format("+expression+")", variables); err == nil {
			return func(any) string { return databaseFormulaFormat(formatted) }
		}
	}
	return databaseFormulaFormat
}

// messageSpansOf is automationMessageSpansOf with a database's mention, which
// a message has none of, as one of the page holding it, by the database's
// name: whoever can't open that page doesn't read the name, and who can goes
// to it.
func (formulas *interactiveAutomationFormulas) messageSpansOf(value any, dateText func(any) string) []interactiveAutomationMessageSpan {
	spans := automationMessageSpansOf(value, dateText)
	for index, span := range spans {
		if span.Mention != "database" {
			continue
		}
		spans[index].Mention, spans[index].PageID = "page", mentionHolderPageID(formulas.app, "database", span.PageID)
		if spans[index].PageID == "" {
			spans[index] = interactiveAutomationMessageSpan{Text: notionUnresolvedMentionTitle}
		}
	}
	return spans
}

// automationMessageSpansOf is a value as a message's words: a person or a
// page as its mention, a date as a date's, rich text's mentions as they are,
// anything else as format() writes it. A database's is by its own ID
// (messageSpansOf).
func automationMessageSpansOf(value any, dateText func(any) string) []interactiveAutomationMessageSpan {
	switch typed := value.(type) {
	case databaseFormulaReference:
		switch typed.Kind {
		case "person":
			return []interactiveAutomationMessageSpan{{Text: "@" + typed.Name, Mention: "person", UserID: typed.ID}}
		case "page":
			return []interactiveAutomationMessageSpan{{Text: typed.Name, Mention: "page", PageID: typed.ID}}
		}
	case databaseFormulaRichText:
		spans := make([]interactiveAutomationMessageSpan, 0, len(typed))
		for _, span := range typed {
			switch span.Mention {
			case "page":
				spans = append(spans, interactiveAutomationMessageSpan{Text: span.Text, Mention: "page", PageID: span.PageID})
			case "database":
				spans = append(spans, interactiveAutomationMessageSpan{Text: span.Text, Mention: "database", PageID: span.DatabaseID})
			case "person":
				spans = append(spans, interactiveAutomationMessageSpan{Text: span.Text, Mention: "person", UserID: span.UserID})
			case "date":
				spans = append(spans, interactiveAutomationMessageSpan{Text: span.Text, Mention: "date",
					Date: span.Date, DateEnd: span.DateEnd, DateTimeZone: span.DateTimeZone, DateFormat: "full"})
			default:
				if span.Text != "" {
					spans = append(spans, interactiveAutomationMessageSpan{Text: span.Text})
				}
			}
		}
		return spans
	case []any:
		var spans []interactiveAutomationMessageSpan
		for index, item := range typed {
			if index > 0 {
				spans = append(spans, interactiveAutomationMessageSpan{Text: ", "})
			}
			spans = append(spans, automationMessageSpansOf(item, dateText)...)
		}
		return spans
	case databaseFormulaDate:
		start, end, _ := strings.Cut(typed.Text, "/")
		if automationMessageDatePattern.MatchString(start) && (end == "" || automationMessageDatePattern.MatchString(end)) {
			// The day written out, as the inbox shows the run's date.
			return []interactiveAutomationMessageSpan{{Text: "@" + dateText(typed), Mention: "date",
				Date: start, DateEnd: end, DateTimeZone: typed.Zone, DateFormat: "full"}}
		}
	}
	if text := databaseFormulaFormat(value); text != "" {
		return []interactiveAutomationMessageSpan{{Text: text}}
	}
	return nil
}

// boundedAutomationMessageSpans keeps the words a message holds and gives
// their text.
func boundedAutomationMessageSpans(spans []interactiveAutomationMessageSpan) (string, []interactiveAutomationMessageSpan) {
	var text strings.Builder
	runes := 0
	for index, span := range spans {
		count := utf8.RuneCountInString(span.Text)
		if runes+count > interactiveAutomationMaxMessageRunes {
			spans = spans[:index]
			break
		}
		runes += count
		text.WriteString(span.Text)
	}
	return strings.TrimSpace(text.String()), spans
}

// resolveMessageSpans resolves a message's words (resolvedSpans), as many as
// a message holds, and gives their text.
func (formulas *interactiveAutomationFormulas) resolveMessageSpans(
	action interactiveAutomationAction, variables map[string]json.RawMessage,
) (interactiveAutomationAction, error) {
	resolved, _, err := formulas.resolvedSpans(action, variables, interactiveAutomationMaxMessageRunes)
	if err != nil {
		return action, err
	}
	action.Message, action.MessageSpans = boundedAutomationMessageSpans(resolved)
	return action, nil
}

// resolvedSpans puts what each mention of the run reads in its place: a
// person or a page as its mention, a date as a date's, anything else as
// format() writes it. It gathers no words after those that take them past
// `most` characters, and says so; what the rest reads is worked out still, as
// one that can't be is refused wherever it stands.
func (formulas *interactiveAutomationFormulas) resolvedSpans(
	action interactiveAutomationAction, variables map[string]json.RawMessage, most int,
) ([]interactiveAutomationMessageSpan, bool, error) {
	resolved := make([]interactiveAutomationMessageSpan, 0, len(action.MessageSpans))
	characters, over := 0, false
	gather := func(span interactiveAutomationMessageSpan) {
		if over {
			return
		}
		resolved = append(resolved, span)
		characters += utf8.RuneCountInString(span.Text)
		// A mention of a page without a name has no characters.
		over = characters > most || len(resolved) > most
	}
	for index, span := range action.MessageSpans {
		if span.Mention != "automation" {
			gather(formulas.sentWords(action.Type, span))
			continue
		}
		value, err := formulas.evaluateValue(span.Automation, variables)
		if err != nil {
			return nil, false, automationFieldSaidAs(err, "expression", fmt.Sprintf("messageSpans[%d].automation", index))
		}
		if over {
			continue
		}
		// What it reads keeps the marks its mention had.
		for _, read := range formulas.messageSpansOf(value, formulas.messageDateText(span.Automation, value, variables)) {
			read.Bold, read.Italic, read.Underline = read.Bold || span.Bold, read.Italic || span.Italic, read.Underline || span.Underline
			read.Strikethrough, read.Code = read.Strikethrough || span.Strikethrough, read.Code || span.Code
			if read.Link == "" && read.Mention == "" {
				read.Link = span.Link
			}
			gather(read)
		}
	}
	return resolved, over, nil
}

// automationMessageSpansShaped is whether words hold more than their text:
// a mention or a mark, which a notification and a confirmation show.
func automationMessageSpansShaped(spans []interactiveAutomationMessageSpan) bool {
	for _, span := range spans {
		if span.Mention != "" || span.Bold || span.Italic || span.Underline || span.Strikethrough || span.Code || span.Link != "" {
			return true
		}
	}
	return false
}

// hasAutomationMessageMentions is whether words name a person, a page or a date.
func hasAutomationMessageMentions(spans []interactiveAutomationMessageSpan) bool {
	for _, span := range spans {
		if span.Mention != "" {
			return true
		}
	}
	return false
}
