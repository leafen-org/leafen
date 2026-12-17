package messenger

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// What an app hands the messenger to draw is looked over as it comes: a
// value that isn't of the kind its place takes is refused, so the app's
// maker hears of it, and never reaches a screen that couldn't draw it.

// fieldShape is a Work Object's field.
type fieldShape struct {
	Value    any    `json:"value"`
	Type     string `json:"type"`
	Label    string `json:"label"`
	Key      string `json:"key"`
	Link     string `json:"link"`
	TagColor string `json:"tag_color"`
	Format   string `json:"format"`
	Long     bool   `json:"long"`
	ImageURL string `json:"image_url"`
	AltText  string `json:"alt_text"`
	User     struct {
		ID   string `json:"user_id"`
		Text string `json:"text"`
	} `json:"user"`
	Boolean *bool `json:"boolean"`
	Edit    struct {
		Enabled bool `json:"enabled"`
	} `json:"edit"`
}

type actionShape struct {
	Text     string `json:"text"`
	ActionID string `json:"action_id"`
	Value    string `json:"value"`
	Style    string `json:"style"`
	URL      string `json:"url"`
	Label    string `json:"accessibility_label"`
}

// entityShape is a Work Object as the screens read it.
type entityShape struct {
	Link string `json:"app_unfurl_url"`
	URL  string `json:"url"`
	Type string `json:"entity_type"`
	Ref  struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"external_ref"`
	Payload struct {
		Attributes struct {
			Title struct {
				Text string `json:"text"`
			} `json:"title"`
			ID      string `json:"display_id"`
			Type    string `json:"display_type"`
			Product string `json:"product_name"`
			Icon    struct {
				URL     string `json:"url"`
				AltText string `json:"alt_text"`
			} `json:"product_icon"`
		} `json:"attributes"`
		Fields  map[string]fieldShape `json:"fields"`
		Custom  []fieldShape          `json:"custom_fields"`
		Order   []string              `json:"display_order"`
		Actions struct {
			Primary  []actionShape `json:"primary_actions"`
			Overflow []actionShape `json:"overflow_actions"`
		} `json:"actions"`
	} `json:"entity_payload"`
	Comments struct {
		Count int `json:"count"`
	} `json:"entity_comments"`
}

// shaped reads a value as a place takes it, false for one it can't.
func shaped(value, into any) bool {
	raw, err := json.Marshal(value)
	return err == nil && json.Unmarshal(raw, into) == nil
}

// entityShaped says whether a Work Object can be drawn: each part of the
// kind its place takes, and a time one a clock shows.
func entityShaped(entity map[string]any) bool {
	read := entityShape{}
	if !shaped(entity, &read) {
		return false
	}
	fields := read.Payload.Custom
	for _, one := range read.Payload.Fields {
		fields = append(fields, one)
	}
	for _, one := range fields {
		switch one.Value.(type) {
		case nil, string, float64, bool:
		default:
			return false
		}
		if one.Type == "slack#/types/timestamp" && one.Value != nil && !clockTime(one.Value) {
			return false
		}
	}
	return true
}

// clockTime says whether a value is a time in Unix seconds.
func clockTime(value any) bool {
	at, ok := value.(float64)
	if words, written := value.(string); written {
		var err error
		at, err = strconv.ParseFloat(words, 64)
		ok = err == nil
	}
	return ok && !math.IsNaN(at) && at >= 0 && at < 1e11
}

// commentsShaped says whether a Work Object's comments can be drawn.
func commentsShaped(comments ...map[string]any) bool {
	for _, one := range comments {
		read := struct {
			ID     string `json:"id"`
			Sender struct {
				ID   string `json:"user_id"`
				Name string `json:"name"`
			} `json:"sender"`
			Timestamp any `json:"timestamp"`
			Comment   struct {
				Value string `json:"value"`
			} `json:"comment"`
			CanDelete bool `json:"can_delete"`
			CanEdit   bool `json:"can_edit"`
		}{}
		if !shaped(one, &read) || read.Timestamp != nil && !clockTime(read.Timestamp) {
			return false
		}
	}
	return true
}

type optionShape struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// dialogShaped says whether a dialog's parts are of the kinds they take.
func dialogShaped(dialog map[string]any) bool {
	read := struct {
		Title       string `json:"title"`
		Callback    string `json:"callback_id"`
		SubmitLabel string `json:"submit_label"`
		State       string `json:"state"`
		Elements    []struct {
			Type        string        `json:"type"`
			Name        string        `json:"name"`
			Label       string        `json:"label"`
			Value       string        `json:"value"`
			Placeholder string        `json:"placeholder"`
			Hint        string        `json:"hint"`
			Subtype     string        `json:"subtype"`
			Source      string        `json:"data_source"`
			Optional    bool          `json:"optional"`
			Min         int           `json:"min_length"`
			Max         int           `json:"max_length"`
			Options     []optionShape `json:"options"`
			Groups      []struct {
				Label   string        `json:"label"`
				Options []optionShape `json:"options"`
			} `json:"option_groups"`
		} `json:"elements"`
	}{}
	return shaped(dialog, &read)
}

// shapeCard has an app's attachment hold what its card takes: words where
// words stand — a number said as one is its digits —, fields where fields
// do. What is of another kind is left out, as Slack leaves it.
func shapeCard(card map[string]any) {
	words := func(of map[string]any, names ...string) {
		for _, name := range names {
			switch value := of[name].(type) {
			case nil, string:
			case float64, bool:
				of[name] = fmt.Sprint(value)
			default:
				delete(of, name)
			}
		}
	}
	words(card, "fallback", "color", "pretext", "author_name", "author_subname", "author_link", "author_icon", "title", "title_link", "text", "image_url", "thumb_url",
		"footer", "footer_icon", "callback_id")
	switch at := card["ts"].(type) {
	case nil:
	default:
		if words, written := at.(string); written && strings.TrimSpace(words) == "" || !clockTime(at) {
			delete(card, "ts")
		}
	}
	if card["fields"] == nil {
		return
	}
	fields := []map[string]any{}
	for _, field := range objects(card["fields"]) {
		words(field, "title", "value")
		field["short"] = field["short"] == true
		fields = append(fields, field)
	}
	card["fields"] = fields
}
