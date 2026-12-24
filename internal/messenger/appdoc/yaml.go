package appdoc

import (
	"encoding/json"
	"regexp"
	"strconv"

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

var yamlAt = regexp.MustCompile(`line (\d+)`)

// yamlLine is the line an error reading YAML names, as the whole text has it:
// after the lines above what was read; 0 where it names none.
func yamlLine(err error, above int) int {
	if found := yamlAt.FindStringSubmatch(err.Error()); found != nil {
		line, _ := strconv.Atoi(found[1])
		return above + line
	}
	return 0
}
