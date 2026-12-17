package appdoc

import (
	"encoding/json"

	"go.yaml.in/yaml/v3"
)

// fromYAML is a manifest written in YAML, as Slack shows one too, in JSON.
func fromYAML(text string) (string, error) {
	values := map[string]any{}
	if err := yaml.Unmarshal([]byte(text), &values); err != nil {
		return "", err
	}
	kept, err := json.Marshal(values)
	return string(kept), err
}
