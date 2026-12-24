package messenger

import (
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// The forms of an app's workflows (open_form), shown as the messenger's own.

// formField is one of open_form's fields, as Slack's form_input_object has
// it.
type formField struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Long        bool   `json:"long"`
	Default     any    `json:"default"`
	Enum        []any  `json:"enum"`
	Choices     []struct {
		Value any    `json:"value"`
		Title string `json:"title"`
	} `json:"choices"`
	Items struct {
		Type    string `json:"type"`
		Enum    []any  `json:"enum"`
		Choices []struct {
			Value any    `json:"value"`
			Title string `json:"title"`
		} `json:"choices"`
	} `json:"items"`
}

// picks are a field's choices as they are shown, each with what it is.
func (field formField) picks() ([]string, map[string]any) {
	choices, values := field.Choices, field.Enum
	if field.Type == "array" {
		choices, values = field.Items.Choices, field.Items.Enum
	}
	shown, of := []string{}, map[string]any{}
	for _, value := range values {
		name := appdoc.Written(value)
		for _, choice := range choices {
			if appdoc.Written(choice.Value) == name && choice.Title != "" {
				name = choice.Title
				break
			}
		}
		if _, there := of[name]; !there {
			shown = append(shown, name)
		}
		of[name] = value
	}
	return shown, of
}

// formStep is an open_form step as the messenger's own form: its fields are
// the form's questions, and what each choice shown is (choices) is kept for
// the steps after it.
func formStep(one appdoc.WorkflowStep) (workflowdoc.Step, error) {
	fields := struct {
		Elements []formField `json:"elements"`
		Required []string    `json:"required"`
	}{}
	if err := json.Unmarshal(one.Inputs["fields"], &fields); err != nil || len(fields.Elements) == 0 {
		return workflowdoc.Step{}, &slackapi.Error{Code: "invalid_trigger_config", Detail: one.ID + ": fields"}
	}
	questions, choices, begins := []workflowdoc.Question{}, map[string]map[string]any{}, map[string]any{}
	for _, field := range fields.Elements {
		question := workflowdoc.Question{ID: field.Name, Label: cmpOr(field.Title, field.Name), Hint: field.Description, Required: slices.Contains(fields.Required, field.Name), Type: "short"}
		inside := strings.TrimPrefix(cmpOr(field.Items.Type, "string"), "slack#/types/")
		shown, of := field.picks()
		switch kind := strings.TrimPrefix(field.Type, "slack#/types/"); {
		case kind == "array" && inside == "user_id":
			question.Type = "users"
		case kind == "array" && inside == "channel_id":
			question.Type = "channels"
		case kind == "array" && inside == "file_id":
			question.Type = "files"
		case kind == "array" && len(shown) > 0:
			question.Type, question.Options = "multi_select", shown
		case len(shown) > 0:
			question.Type, question.Options = "select", shown
		case kind == "boolean":
			question.Type, question.Options = "checkboxes", []string{question.Label}
		case kind == "integer" || kind == "number":
			question.Type = "number"
		case kind == "user_id":
			question.Type = "user"
		case kind == "channel_id":
			question.Type = "channel"
		case kind == "date":
			question.Type = "date"
		case kind == "timestamp":
			question.Type = "datetime"
		case kind == "rich_text":
			question.Type = "rich_text"
		case field.Long:
			question.Type = "long"
		}
		if len(shown) > 0 {
			choices[field.Name] = of
		}
		if field.Default != nil {
			begins[field.Name] = field.Default
		}
		questions = append(questions, question)
	}
	step := workflowdoc.Step{ID: one.ID, Type: "form", Inputs: map[string]json.RawMessage{"title": one.Inputs["title"]}}
	for _, name := range []string{"description", "submit_label"} {
		if raw, there := one.Inputs[name]; there {
			step.Inputs[name] = raw
		}
	}
	for name, value := range map[string]any{"questions": questions, "choices": choices, "begins": begins} {
		raw, err := json.Marshal(value)
		if err != nil {
			return step, err
		}
		step.Inputs[name] = raw
	}
	return step, nil
}

// formSays puts on a form what the app says of it beside its questions: its
// title and words, its button's, and what its fields begin with — a choice
// as it is shown.
func (state *runState) formSays(step workflowdoc.Step, form *runFormWire) {
	said := func(name string) *string {
		raw, there := step.Inputs[name]
		if !there {
			return nil
		}
		words := appdoc.Written(appdoc.Fill(raw, state.named))
		return &words
	}
	if title := said("title"); title != nil {
		form.Title = *title
	}
	form.Description, form.SubmitLabel = said("description"), said("submit_label")
	choices, begins := map[string]map[string]any{}, map[string]any{}
	step.Input("choices", &choices)
	given, _ := appdoc.Fill(step.Inputs["begins"], state.named).(map[string]any)
	for _, question := range step.Questions() {
		value, of := given[question.ID], choices[question.ID]
		list, many := value.([]any)
		switch {
		case value == nil:
		case question.Type == "checkboxes":
			if value == true {
				begins[question.ID] = question.Options
			}
		case many && len(of) > 0:
			picked := []string{}
			for _, one := range list {
				picked = append(picked, shownAs(one, of)...)
			}
			begins[question.ID] = picked
		case len(of) > 0:
			for _, name := range shownAs(value, of) {
				begins[question.ID] = name
			}
		default:
			begins[question.ID] = value
		}
	}
	if len(begins) > 0 {
		form.Answers = begins
	}
}

// shownAs is the name a choice goes by on a form, none for no choice of its.
func shownAs(value any, choices map[string]any) []string {
	for name, is := range choices {
		if appdoc.Written(is) == appdoc.Written(value) {
			return []string{name}
		}
	}
	return nil
}

// fields are what someone answered in a form, by its fields' names: a choice
// as what it is, not as it was shown.
func (state *runState) fields(step workflowdoc.Step) map[string]any {
	choices := map[string]map[string]any{}
	step.Input("choices", &choices)
	answers := map[string]any{}
	for _, question := range step.Questions() {
		is := state.Vars[step.ID+"."+question.ID].Is
		switch of := choices[question.ID]; {
		case is == nil:
		case question.Type == "checkboxes":
			// A yes or no.
			list, _ := is.([]any)
			is = len(list) > 0
		case len(of) > 0:
			if list, ok := is.([]any); ok {
				picked := make([]any, 0, len(list))
				for _, one := range list {
					picked = append(picked, of[appdoc.Written(one)])
				}
				is = picked
			} else {
				is = of[appdoc.Written(is)]
			}
		}
		answers[question.ID] = is
	}
	return answers
}
