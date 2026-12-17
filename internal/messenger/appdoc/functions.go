package appdoc

import (
	"bytes"
	"encoding/json"
	"fmt"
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

// UnmarshalJSON reads them by name.
func (parameters *Parameters) UnmarshalJSON(raw []byte) error {
	*parameters = nil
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

// MarshalJSON writes them by name again, in their order.
func (parameters Parameters) MarshalJSON() ([]byte, error) {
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
	"timestamp": true, "date": true, "rich_text": true, "expanded_rich_text": true, "message_ts": true, "message_context": true, "user_permission": true, "file_id": true, "blocks": true, "canvas_id": true, "list_id": true}

// Kind is a parameter's type without what Slack's own begin with
// ("slack#/types/user_id").
func (parameter Parameter) Kind() string { return strings.TrimPrefix(parameter.Type, "slack#/types/") }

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
				if !parameterTypes[one.Kind()] {
					wrong(fmt.Sprintf("%s/%s/%s/type", place, kind, one.Name), "Unknown type `%s`", one.Type)
				}
			}
		}
	}
	if len(manifest.Functions) > 0 && manifest.Settings.Events.URL == "" && !manifest.Settings.Socket && !manifest.Hosted() {
		wrong("/functions", "Functions require either Request URL or Socket Mode Enabled")
	}
}
