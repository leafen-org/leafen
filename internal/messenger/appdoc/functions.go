package appdoc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Function is a step an app does in people's workflows: what it is told and
// what it gives those after it.
type Function struct {
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	Inputs      Parameters `json:"input_parameters,omitempty"`
	Outputs     Parameters `json:"output_parameters,omitempty"`
}

// Parameter is one thing a function is told or gives.
type Parameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Hint        string `json:"hint,omitempty"`
	Required    bool   `json:"is_required,omitempty"`
	// What else it says of itself, kept as the app wrote it.
	Hidden  bool            `json:"is_hidden,omitempty"`
	Default json.RawMessage `json:"default,omitempty"`
	Items   json.RawMessage `json:"items,omitempty"`
	Enum    json.RawMessage `json:"enum,omitempty"`
	Choices json.RawMessage `json:"choices,omitempty"`
	Inside  json.RawMessage `json:"properties,omitempty"`
	// Provider is the outside service a credential is of, by its key.
	Provider string `json:"oauth2_provider_key,omitempty"`
	// listed says it came among properties, beside a list of the required
	// ones, as a manifest of major version 2 writes it, and is written so.
	listed bool
}

// Called is what people see a parameter as.
func (parameter Parameter) Called() string {
	if parameter.Title != "" {
		return parameter.Title
	}
	return parameter.Name
}

// Parameters are a manifest's, each under its name, in the order they are
// written there, which is the order people fill them in.
type Parameters []Parameter

// UnmarshalJSON reads them by name: each under its own, or all under
// properties with the names of the required ones beside them.
func (parameters *Parameters) UnmarshalJSON(raw []byte) error {
	*parameters = nil
	among := struct {
		Properties json.RawMessage `json:"properties"`
		Required   []string        `json:"required"`
	}{}
	if json.Unmarshal(raw, &among) == nil && len(among.Properties) > 0 && !isParameter(among.Properties) {
		if err := parameters.read(among.Properties); err != nil {
			return err
		}
		for at := range *parameters {
			one := &(*parameters)[at]
			one.listed, one.Required = true, one.Required || slices.Contains(among.Required, one.Name)
		}
		return nil
	}
	return parameters.read(raw)
}

// isParameter says whether something is one parameter, not some by name: it
// has a type that is a word.
func isParameter(raw json.RawMessage) bool {
	one := struct {
		Type string `json:"type"`
	}{}
	return json.Unmarshal(raw, &one) == nil && one.Type != ""
}

func (parameters *Parameters) read(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if start, err := decoder.Token(); err != nil || start == nil {
		return err
	} else if start != json.Delim('{') {
		return &json.UnmarshalTypeError{Value: "parameters", Field: "functions"}
	}
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return err
		}
		one := Parameter{}
		if err := decoder.Decode(&one); err != nil {
			return err
		}
		one.Name, _ = name.(string)
		*parameters = append(*parameters, one)
	}
	return nil
}

// MarshalJSON writes them by name again, in their order and the way they
// were written.
func (parameters Parameters) MarshalJSON() ([]byte, error) {
	if len(parameters) > 0 && parameters[0].listed {
		plain, required := slices.Clone(parameters), []string{}
		for at := range plain {
			if plain[at].Required {
				required = append(required, plain[at].Name)
			}
			plain[at].listed, plain[at].Required = false, false
		}
		return json.Marshal(map[string]any{"properties": plain, "required": required})
	}
	text := bytes.NewBufferString("{")
	for at, one := range parameters {
		name, err := json.Marshal(one.Name)
		if err != nil {
			return nil, err
		}
		said, err := json.Marshal(one)
		if err != nil {
			return nil, err
		}
		if at > 0 {
			text.WriteByte(',')
		}
		text.Write(name)
		text.WriteByte(':')
		text.Write(said)
	}
	text.WriteByte('}')
	return text.Bytes(), nil
}

// The most an app's functions are, and each takes or gives.
const (
	MostFunctions  = 100
	MostParameters = 50
)

// parameterTypes are the kinds of what a function is told and gives, with
// Slack's own without what they begin with.
var parameterTypes = map[string]bool{"string": true, "boolean": true, "integer": true, "number": true, "array": true, "object": true, "user_id": true, "channel_id": true, "usergroup_id": true,
	"timestamp": true, "date": true, "rich_text": true, "expanded_rich_text": true, "message_ts": true, "message_context": true, "user_permission": true, "file_id": true, "blocks": true, "canvas_id": true, "list_id": true,
	"interactivity": true, "user_context": true, "team_id": true, "canvas_template_id": true, "form_input_object": true, Credential: true}

// Kind is a parameter's type without what Slack's own begin with
// ("slack#/types/user_id").
func (parameter Parameter) Kind() string { return strings.TrimPrefix(parameter.Type, "slack#/types/") }

// Where a manifest is told what its functions need of its settings.
const (
	FunctionEventAt = "/settings/event_subscriptions/bot_events"
	FunctionOrgAt   = "/settings/org_deploy_enabled"
)

func (manifest Manifest) checkFunctions(wrong func(pointer, format string, args ...any)) {
	if len(manifest.Functions) > MostFunctions {
		wrong("/functions", "At most %d", MostFunctions)
	}
	for callback, function := range manifest.Functions {
		place := "/functions/" + callback
		if callback == "" || len(callback) > 100 || strings.ContainsAny(callback, "/ ") {
			wrong(place, "Must be named by a word of at most 100 characters")
		}
		if strings.TrimSpace(function.Title) == "" {
			wrong(place+"/title", "Missing required field `title`")
		}
		for kind, parameters := range map[string]Parameters{"input_parameters": function.Inputs, "output_parameters": function.Outputs} {
			if len(parameters) > MostParameters {
				wrong(place+"/"+kind, "At most %d", MostParameters)
			}
			for _, one := range parameters {
				if own, ok := strings.CutPrefix(one.Type, "#/types/"); !parameterTypes[one.Kind()] && (!ok || manifest.Types[own] == nil) {
					wrong(fmt.Sprintf("%s/%s/%s/type", place, kind, one.Name), "Unknown type `%s`", one.Type)
				}
			}
		}
	}
	if len(manifest.Functions) > 0 && manifest.Settings.Events.URL == "" && !manifest.Settings.Socket && !manifest.Hosted() {
		wrong("/functions", "Functions require either Request URL or Socket Mode Enabled")
	}
	// Those the app runs itself are told of each run by an event, wherever the app is let in.
	if len(manifest.Functions) > 0 && !manifest.Hosted() && !slices.Contains(manifest.Settings.Events.Bot, "function_executed") {
		wrong(FunctionEventAt, "A settings/event_subscriptions/bot_events function_executed event subscription is required when app has at least 1 function")
	}
	if manifest.Settings.Runtime == RuntimeRemote && !manifest.Settings.OrgDeploy {
		wrong(FunctionOrgAt, "Function_runtime requires /settings/org_deploy_enabled to be true")
	}
}
