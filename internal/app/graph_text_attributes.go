package app

import (
	"maps"

	"github.com/reearth/ygo/crdt"
)

// graphTextAttributes is a span's formatting with every key named, one the
// span doesn't have as nil, which takes it off words that have it.
func graphTextAttributes(span graphTextSpan) crdt.Attributes {
	attributes := crdt.Attributes{
		"bold": nil, "italic": nil, "underline": nil, "strikethrough": nil, "code": nil,
		"color": nil, "background": nil, "link": nil, "commentId": nil, "mention": nil,
		"pageId": nil, "blockId": nil, "databaseId": nil, "customEmojiId": nil,
		"date": nil, "dateStartUnset": nil, "dateEnd": nil, "dateTimeZone": nil, "dateReminder": nil, "dateFormat": nil, "dateTimeFormat": nil,
		"userId": nil, "iconUrl": nil, "provider": nil, "description": nil, "imageUrl": nil, "equation": nil, "template": nil,
		"suggestion": nil, "suggestionId": nil, "suggestionBefore": nil, textSuggestionAlso: nil, graphTextPieceKey: nil,
	}
	maps.Copy(attributes, graphTextFormatting(span))
	return attributes
}

// graphTextFormatting is the formatting a span has, and no more.
func graphTextFormatting(span graphTextSpan) crdt.Attributes {
	attributes := crdt.Attributes{}
	if span.Bold {
		attributes["bold"] = true
	}
	if span.Italic {
		attributes["italic"] = true
	}
	if span.Underline {
		attributes["underline"] = true
	}
	if span.Strikethrough {
		attributes["strikethrough"] = true
	}
	if span.Code {
		attributes["code"] = true
	}
	if span.Color != "" {
		attributes["color"] = span.Color
	}
	if span.Background != "" {
		attributes["background"] = span.Background
	}
	if span.Link != "" {
		attributes["link"] = span.Link
	}
	if span.CommentID != "" {
		attributes["commentId"] = span.CommentID
	}
	if span.Mention != "" {
		attributes["mention"] = span.Mention
	}
	if span.PageID != "" {
		attributes["pageId"] = span.PageID
	}
	if span.BlockID != "" {
		attributes["blockId"] = span.BlockID
	}
	if span.DatabaseID != "" {
		attributes["databaseId"] = span.DatabaseID
	}
	if span.CustomEmojiID != "" {
		attributes["customEmojiId"] = span.CustomEmojiID
	}
	if span.Date != "" || span.Mention == "date" {
		// A date mention keeps its date even empty, as Markdown may write it
		// (notionMarkdownDateSpan).
		attributes["date"] = span.Date
	}
	if span.DateStartUnset {
		attributes["dateStartUnset"] = true
	}
	if span.DateEnd != "" {
		attributes["dateEnd"] = span.DateEnd
	}
	if span.DateTimeZone != "" {
		attributes["dateTimeZone"] = span.DateTimeZone
	}
	if span.DateReminder != "" {
		attributes["dateReminder"] = span.DateReminder
	}
	if span.DateFormat != "" {
		attributes["dateFormat"] = span.DateFormat
	}
	if span.DateTimeFormat != "" {
		attributes["dateTimeFormat"] = span.DateTimeFormat
	}
	if span.UserID != "" {
		attributes["userId"] = span.UserID
	}
	if span.IconURL != "" {
		attributes["iconUrl"] = span.IconURL
	}
	for key, value := range map[string]string{"provider": span.Provider, "description": span.Description, "imageUrl": span.ImageURL} {
		if value != "" {
			attributes[key] = value
		}
	}
	if span.Equation != "" {
		attributes["equation"] = span.Equation
	}
	if span.Template != "" {
		attributes["template"] = span.Template
	}
	suggested := map[string]string{"suggestion": span.Suggestion, "suggestionId": span.SuggestionID,
		"suggestionBefore": span.SuggestionBefore, textSuggestionAlso: span.SuggestionAlso}
	for key, value := range suggested {
		if value != "" {
			attributes[key] = value
		}
	}
	return attributes
}
