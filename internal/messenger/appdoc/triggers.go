package appdoc

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Trigger is what starts one of an app's workflows, as the app makes it
// (workflows.triggers.create): someone opening its link (shortcut), a
// schedule, something happening in the messenger (event), a web request.
type Trigger struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Workflow names the workflow it starts: #/workflows/<callback_id>.
	Workflow string                  `json:"workflow"`
	Inputs   map[string]TriggerInput `json:"inputs,omitempty"`
	Shortcut *TriggerShortcut        `json:"shortcut,omitempty"`
	Schedule *Schedule               `json:"schedule,omitempty"`
	Event    *TriggerEvent           `json:"event,omitempty"`
	Webhook  *TriggerWebhook         `json:"webhook,omitempty"`
}

// TriggerInput is what a trigger tells one of its workflow's inputs: a value,
// which may name what happened ({{data.…}}), or what whoever starts it gives.
type TriggerInput struct {
	Value        json.RawMessage `json:"value,omitempty"`
	Customizable bool            `json:"customizable,omitempty"`
}

// TriggerShortcut is how a link's card looks.
type TriggerShortcut struct {
	Button string `json:"button_text,omitempty"`
}

// TriggerWebhook keeps a web request's trigger to those its filter passes.
type TriggerWebhook struct {
	Filter *Filter `json:"filter,omitempty"`
}

// TriggerEvent is what an event's trigger is of, and where.
type TriggerEvent struct {
	Type     string   `json:"event_type"`
	Channels []string `json:"channel_ids,omitempty"`
	// Everywhere is every channel the app is in.
	Everywhere bool     `json:"all_resources,omitempty"`
	Teams      []string `json:"team_ids,omitempty"`
	Metadata   string   `json:"metadata_event_type,omitempty"`
	Filter     *Filter  `json:"filter,omitempty"`
}

// The kinds of triggers.
const (
	TriggerLink     = "shortcut"
	TriggerSchedule = "scheduled"
	TriggerOnEvent  = "event"
	TriggerHook     = "webhook"
)

// WorkflowNamed is what a trigger's workflow begins with.
const WorkflowNamed = "#/workflows/"

// TriggerEvents are the events a trigger may be of, without what their names
// begin with (slack#/events/), and whether each is of a channel.
var TriggerEvents = map[string]bool{
	"app_mentioned": true, "channel_shared": true, "channel_unshared": true, "message_metadata_posted": true, "message_posted": true,
	"pin_added": true, "pin_removed": true, "reaction_added": true, "reaction_removed": true, "user_joined_channel": true, "user_left_channel": true,
	"channel_archived": false, "channel_created": false, "channel_deleted": false, "channel_renamed": false, "channel_unarchived": false,
	"dnd_updated": false, "emoji_changed": false, "shared_channel_invite_accepted": false, "shared_channel_invite_approved": false,
	"shared_channel_invite_declined": false, "shared_channel_invite_received": false, "user_joined_team": false,
}

// Of is the event without what its name begins with.
func (event TriggerEvent) Of() string { return strings.TrimPrefix(event.Type, "slack#/events/") }

// Callback is the callback_id of the workflow a trigger starts.
func (trigger Trigger) Callback() string {
	_, callback, _ := strings.Cut(trigger.Workflow, WorkflowNamed)
	return callback
}

// The most a trigger holds.
const (
	mostTriggerName  = 255
	mostCustomizable = 10
	mostTriggerPlace = 100
)

// CheckTrigger says what keeps a trigger of an app's from being made, at now.
func (manifest Manifest) CheckTrigger(trigger Trigger, now time.Time) []Problem {
	problems := []Problem{}
	wrong := func(pointer, format string, args ...any) {
		problems = append(problems, Problem{Message: fmt.Sprintf(format, args...), Pointer: pointer})
	}
	if name := strings.TrimSpace(trigger.Name); name == "" || utf8.RuneCountInString(name) > mostTriggerName {
		wrong("/name", "Must be 1 to %d characters", mostTriggerName)
	}
	workflow, ok := manifest.Workflows[trigger.Callback()]
	if !ok {
		wrong("/workflow", "Unknown workflow `%s`", trigger.Workflow)
		return problems
	}
	customizable := 0
	for name, input := range trigger.Inputs {
		at := slices.IndexFunc(workflow.Inputs, func(one Parameter) bool { return one.Name == name })
		if at < 0 {
			wrong("/inputs/"+name, "The workflow has no such input")
			continue
		}
		if input.Customizable {
			customizable++
			if trigger.Type != TriggerLink || len(input.Value) > 0 {
				wrong("/inputs/"+name, "Only a link's input is customizable, and has no value then")
			} else if kind := workflow.Inputs[at].Kind(); kind != "string" && kind != "channel_id" && kind != "user_id" {
				wrong("/inputs/"+name, "A customizable input is a string, a channel or a user")
			}
		}
	}
	if customizable > mostCustomizable {
		wrong("/inputs", "At most %d customizable inputs", mostCustomizable)
	}
	for _, one := range workflow.Inputs {
		if given, ok := trigger.Inputs[one.Name]; one.Required && (!ok || !given.Customizable && len(given.Value) == 0) {
			wrong("/inputs/"+one.Name, "Missing required field `%s`", one.Name)
		}
	}
	trigger.checkKind(wrong, now)
	return problems
}

func (trigger Trigger) checkKind(wrong func(pointer, format string, args ...any), now time.Time) {
	filtered := func(pointer string, filter *Filter) {
		if filter != nil {
			if said := filter.Root.problem(1); said != "" {
				wrong(pointer, "%s", said)
			}
		}
	}
	switch trigger.Type {
	case TriggerLink:
	case TriggerHook:
		if trigger.Webhook != nil {
			filtered("/webhook/filter", trigger.Webhook.Filter)
		}
	case TriggerSchedule:
		if trigger.Schedule == nil {
			wrong("/schedule", "Missing required field `schedule`")
		} else if pointer, said := trigger.Schedule.problem(); said != "" {
			wrong("/schedule"+pointer, "%s", said)
		} else if trigger.Schedule.Next(now).IsZero() {
			wrong("/schedule/start_time", "Must be in the future")
		}
	case TriggerOnEvent:
		event := trigger.Event
		if event == nil {
			wrong("/event", "Missing required field `event`")
			return
		}
		inChannel, known := TriggerEvents[event.Of()]
		if !known {
			wrong("/event/event_type", "Unknown event `%s`", event.Type)
			return
		}
		if inChannel && (len(event.Channels) > 0) == event.Everywhere {
			wrong("/event/channel_ids", "One of `channel_ids` and `all_resources` must be there")
		}
		if len(event.Channels) > mostTriggerPlace {
			wrong("/event/channel_ids", "At most %d", mostTriggerPlace)
		}
		if event.Of() == "message_posted" && event.Filter == nil {
			wrong("/event/filter", "Missing required field `filter`")
		}
		if event.Of() == "message_metadata_posted" && event.Metadata == "" {
			wrong("/event/metadata_event_type", "Missing required field `metadata_event_type`")
		}
		filtered("/event/filter", event.Filter)
	default:
		wrong("/type", "Must be shortcut, scheduled, event or webhook")
	}
}
