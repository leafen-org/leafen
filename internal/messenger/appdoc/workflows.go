package appdoc

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Workflow is a workflow an app brings (its manifest's workflows, by
// callback_id): what it is told, and its steps in their order. What starts
// it, its triggers, the app makes as it runs (Trigger).
type Workflow struct {
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Inputs      Parameters      `json:"input_parameters,omitempty"`
	Steps       []WorkflowStep  `json:"steps"`
	Suggested   json.RawMessage `json:"suggested_triggers,omitempty"`
}

// WorkflowStep is one of a workflow's steps: a function of the app's
// (#/functions/…) or one of Slack's own (slack#/functions/…), and what it is
// told, which may name the workflow's inputs ({{inputs.…}}) and what the
// steps before it gave ({{steps.<id>.…}}).
type WorkflowStep struct {
	ID       string                     `json:"id"`
	Function string                     `json:"function_id"`
	Type     string                     `json:"type,omitempty"`
	Inputs   map[string]json.RawMessage `json:"inputs,omitempty"`
}

// What a step's function begins with: the app's own, and Slack's.
const (
	OwnFunction   = "#/functions/"
	SlackFunction = "slack#/functions/"
)

// MostWorkflows is the most an app brings, and MostWorkflowSteps one has.
const (
	MostWorkflows     = 100
	MostWorkflowSteps = 100
)

// SlackFunctions are Slack's own functions a step may be, each with what it
// can't do without.
var SlackFunctions = map[string][]string{
	"add_bookmark":               {"channel_id", "name", "link"},
	"add_pin":                    {"channel_id", "message"},
	"add_reaction":               {"message_context", "emoji"},
	"add_user_to_usergroup":      {"usergroup_id", "user_ids"},
	"archive_channel":            {"channel_id"},
	"canvas_copy":                {"canvas_id", "title", "owner_id"},
	"canvas_create":              {"title", "owner_id"},
	"canvas_update_content":      {"action", "content"},
	"channel_canvas_create":      {"channel_id"},
	"create_channel":             {"channel_name"},
	"create_usergroup":           {"usergroup_handle", "usergroup_name"},
	"delay":                      {"minutes_to_delay"},
	"invite_user_to_channel":     {"channel_ids"},
	"open_form":                  {"title", "fields", "interactivity"},
	"remove_reaction":            {"message_context", "emoji"},
	"remove_user_from_usergroup": {"usergroup_id", "user_ids"},
	"reply_in_thread":            {"message_context", "message"},
	"send_dm":                    {"user_id", "message"},
	"send_ephemeral_message":     {"channel_id", "user_id", "message"},
	"send_message":               {"channel_id", "message"},
	"share_canvas":               {"canvas_id", "access_level"},
	"share_canvas_in_thread":     {"canvas_id", "message_context", "access_level"},
	"update_channel_topic":       {"channel_id", "topic"},
}

var stepID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// checkWorkflows says what is wrong with an app's workflows (wrong), and which
// bot scopes the built-in functions in them lack (lacks).
func (manifest Manifest) checkWorkflows(wrong, lacks func(pointer, format string, args ...any)) {
	if len(manifest.Workflows) > MostWorkflows {
		wrong("/workflows", "At most %d", MostWorkflows)
	}
	for _, callback := range slices.Sorted(maps.Keys(manifest.Workflows)) {
		workflow := manifest.Workflows[callback]
		place := "/workflows/" + callback
		if callback == "" || len(callback) > 100 || strings.ContainsAny(callback, "/ ") {
			wrong(place, "Must be named by a word of at most 100 characters")
		}
		if strings.TrimSpace(workflow.Title) == "" {
			wrong(place+"/title", "Missing required field `title`")
		}
		if len(workflow.Steps) == 0 || len(workflow.Steps) > MostWorkflowSteps {
			wrong(place+"/steps", "Must have 1 to %d", MostWorkflowSteps)
		}
		seen := []string{}
		for at, step := range workflow.Steps {
			there := fmt.Sprintf("%s/steps/%d", place, at)
			if !stepID.MatchString(step.ID) || slices.Contains(seen, step.ID) {
				wrong(there+"/id", "Must be an ID of its own")
			}
			if step.Type != "" && step.Type != "function" {
				wrong(there+"/type", "Steps of type `%s` aren't supported", step.Type)
				continue
			}
			manifest.checkStep(step, there, wrong)
			if name, builtin := strings.CutPrefix(step.Function, SlackFunction); builtin {
				if missing := manifest.missingBuiltinScopes(name); missing != "" {
					lacks(place+"/steps/"+step.Function, "Slack Function `%s` requires scopes that are not present in bot_scopes: [%s]. To use this function, add these bot scopes to your manifest.", name, missing)
				}
			}
			for _, name := range namesIn(step.Inputs) {
				if from, ok := strings.CutPrefix(name, "steps."); ok {
					if of, _, _ := strings.Cut(from, "."); !slices.Contains(seen, of) {
						wrong(there+"/inputs", "`{{%s}}` names no step before it", name)
					}
				} else if from, ok := strings.CutPrefix(name, "inputs."); ok {
					of, _, _ := strings.Cut(from, ".")
					if !slices.ContainsFunc(workflow.Inputs, func(one Parameter) bool { return one.Name == of }) {
						wrong(there+"/inputs", "`{{%s}}` names no input of the workflow", name)
					}
				}
			}
			seen = append(seen, step.ID)
		}
	}
}

// checkStep says what keeps a step from being done: a function there isn't,
// or something it must be told left out.
func (manifest Manifest) checkStep(step WorkflowStep, there string, wrong func(pointer, format string, args ...any)) {
	needs := []string{}
	if callback, own := strings.CutPrefix(step.Function, OwnFunction); own {
		function, ok := manifest.Functions[callback]
		if !ok {
			wrong(there+"/function_id", "Unknown function `%s`", step.Function)
			return
		}
		for _, one := range function.Inputs {
			if one.Required {
				needs = append(needs, one.Name)
			}
		}
	} else if name, slacks := strings.CutPrefix(step.Function, SlackFunction); slacks && SlackFunctions[name] != nil {
		needs = SlackFunctions[name]
	} else {
		wrong(there+"/function_id", "Unknown function `%s`", step.Function)
		return
	}
	for _, name := range needs {
		if raw := strings.TrimSpace(string(step.Inputs[name])); raw == "" || raw == "null" {
			wrong(there+"/inputs/"+name, "Missing required field `%s`", name)
		}
	}
}
