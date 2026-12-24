package listdoc

import (
	"encoding/json"

	"leafen.org/leafen/internal/messenger/richtext"
)

// Field is a cell as the Web API answers an item's fields, in the shape the
// messenger's lists contract gives it (contracts/messenger-lists-wire.json,
// ListField): its column, its value by the name of its kind — one of them —,
// and its value in the older untyped way. Its fields in name order, as a map's.
type Field struct {
	Attachment json.RawMessage `json:"attachment,omitempty"`
	Canvas     json.RawMessage `json:"canvas,omitempty"`
	Channel    json.RawMessage `json:"channel,omitempty"`
	Checkbox   json.RawMessage `json:"checkbox,omitempty"`
	Column     string          `json:"column_id"`
	Date       json.RawMessage `json:"date,omitempty"`
	Email      json.RawMessage `json:"email,omitempty"`
	Key        string          `json:"key"`
	Link       json.RawMessage `json:"link,omitempty"`
	Message    json.RawMessage `json:"message,omitempty"`
	Number     json.RawMessage `json:"number,omitempty"`
	Phone      json.RawMessage `json:"phone,omitempty"`
	Rating     json.RawMessage `json:"rating,omitempty"`
	Reference  json.RawMessage `json:"reference,omitempty"`
	RichText   json.RawMessage `json:"rich_text,omitempty"`
	Select     json.RawMessage `json:"select,omitempty"`
	// Text is a rich text's words.
	Text *string `json:"text,omitempty"`
	// Timestamp is when an item was made or last changed, for the columns
	// the list fills.
	Timestamp json.RawMessage `json:"timestamp,omitempty"`
	User      json.RawMessage `json:"user,omitempty"`
	// Value is the older untyped way: a rich text's blocks as their JSON,
	// one of a single value as that value, else the value itself.
	Value any             `json:"value"`
	Vote  json.RawMessage `json:"vote,omitempty"`
}

// by is where a field holds a value of a kind.
func (field *Field) by(kind string) *json.RawMessage {
	return map[string]*json.RawMessage{
		"attachment": &field.Attachment, "canvas": &field.Canvas, "channel": &field.Channel, "checkbox": &field.Checkbox,
		"date": &field.Date, "email": &field.Email, "link": &field.Link, "message": &field.Message, "number": &field.Number,
		"phone": &field.Phone, "rating": &field.Rating, "reference": &field.Reference, "rich_text": &field.RichText,
		"select": &field.Select, "timestamp": &field.Timestamp, "user": &field.User, "vote": &field.Vote,
	}[kind]
}

// Cell is a cell as the Web API answers it: its column, its value by the name
// of its kind, and its value in the older untyped way.
func (column Column) Cell(value json.RawMessage) Field {
	name := column.Holds()
	switch column.Type {
	case "created_by", "last_edited_by":
		name = "user"
	case "created_time", "last_edited_time":
		name = "timestamp"
	}
	field := Field{Key: column.Key, Column: column.ID}
	if slot := field.by(name); slot != nil {
		*slot = value
	}
	switch name {
	case "rich_text":
		words := richtext.Words(string(value))
		field.Value, field.Text = string(value), &words
	case "checkbox":
		field.Value = value
	default:
		several := []json.RawMessage{}
		if json.Unmarshal(value, &several) == nil && len(several) == 1 {
			field.Value = several[0]
		} else {
			field.Value = value
		}
	}
	return field
}
