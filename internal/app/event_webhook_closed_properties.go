package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An event is told to a webhook as the person it is for reads the database
// (database_value_sight.go): a property that shows them nothing isn't named
// among those a change made, changed or deleted, one whose value they don't
// see isn't among those a page changed, and a discussion on such a value isn't
// told. An event with nothing left to tell isn't sent.

// eventWebhookValueKey holds the value a comment's event is on, for judging
// who it is told to; it is taken out of what is sent.
const eventWebhookValueKey = "onValue"

// eventWebhookValueNoted keeps the value a comment's discussion is on in its
// event: a deleted comment tells it no more.
func eventWebhookValueNoted(app core.App, input *eventWebhookEventInput, comment storedComment) error {
	body := struct {
		PropertyID string `json:"propertyId"`
	}{}
	if comment.TargetKind != commentTargetDatabaseRow {
		return nil
	}
	if comment.ParentID == "" {
		_ = json.Unmarshal([]byte(comment.BodyJSON), &body)
	} else {
		on, err := commentValues(app, []string{comment.ParentID})
		if err != nil {
			return err
		}
		body.PropertyID = on[comment.ParentID].PropertyID
	}
	if body.PropertyID != "" {
		input.OnValue = databaseValuePlace{RowID: comment.TargetID, PropertyID: body.PropertyID}
	}
	return nil
}

// eventWebhookAsRead is an event as readerID reads what it tells, and whether
// anything of it is left to tell them.
func eventWebhookAsRead(app core.App, readerID string, event storedEventWebhookEvent) (storedEventWebhookEvent, bool, error) {
	data := map[string]any{}
	// Most events name no property.
	if !strings.Contains(event.DataJSON, `"updated_schema"`) && !strings.Contains(event.DataJSON, `"updated_properties"`) &&
		!strings.Contains(event.DataJSON, `"`+eventWebhookValueKey+`"`) || json.Unmarshal([]byte(event.DataJSON), &data) != nil {
		return event, true, nil
	}
	place, on := data[eventWebhookValueKey].(map[string]any)
	delete(data, eventWebhookValueKey)
	ruled, err := anyPropertyAccessRule(app)
	if err != nil {
		return event, false, err
	}
	if ruled {
		sight := newDatabaseValueSight(app, readerID)
		if on {
			if shown, err := sight.shows(mapString(place, "rowId"), mapString(place, "propertyId")); err != nil || !shown {
				return event, false, err
			}
		}
		for key, closed := range map[string]func(any) (bool, error){
			"updated_schema": func(change any) (bool, error) {
				property, _ := change.(map[string]any)
				shown, err := sight.property(mapString(property, "id"))
				return !shown.Named, err
			},
			"updated_properties": func(change any) (bool, error) {
				name, _ := change.(string)
				propertyID, value := strings.CutPrefix(name, "values.")
				if !value {
					return false, nil
				}
				shown, err := sight.shows(event.EntityID, propertyID)
				return !shown, err
			},
		} {
			changes, listed := data[key].([]any)
			if !listed {
				continue
			}
			left := slices.DeleteFunc(slices.Clone(changes), func(change any) bool {
				is, closedErr := closed(change)
				if closedErr != nil {
					err = closedErr
				}
				return is
			})
			if err != nil || len(left) == 0 && len(changes) > 0 {
				return event, false, err
			}
			data[key] = left
		}
	}
	encoded, err := json.Marshal(data)
	event.DataJSON = string(encoded)
	return event, err == nil, err
}
