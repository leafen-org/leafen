package v3

import (
	"errors"
	"strings"
)

// Fields is a parsed fields parameter: the fields wanted at one level, each
// with the fields wanted inside it, nil for all of it.
type Fields map[string]Fields

// ParseFields reads a fields parameter such as "nextPageToken, files(id,
// name)" or "*".
func ParseFields(text string) (Fields, error) {
	fields, rest, err := parseFieldList(strings.TrimSpace(text), 0)
	if err != nil {
		return nil, err
	}
	if rest != "" {
		return nil, errors.New("unbalanced")
	}
	return fields, nil
}

// fieldsNestMost is how deep a fields parameter's parentheses go: deeper
// than any resource's fields.
const fieldsNestMost = 16

func parseFieldList(text string, depth int) (Fields, string, error) {
	if depth > fieldsNestMost {
		return nil, "", errors.New("nested too deep")
	}
	fields := Fields{}
	for {
		text = strings.TrimLeft(text, " ")
		end := strings.IndexAny(text, ",()")
		if end < 0 {
			end = len(text)
		}
		name := strings.TrimSpace(text[:end])
		text = text[end:]
		var inner Fields
		if strings.HasPrefix(text, "(") {
			var err error
			inner, text, err = parseFieldList(text[1:], depth+1)
			if err != nil {
				return nil, "", err
			}
			if !strings.HasPrefix(text, ")") {
				return nil, "", errors.New("unbalanced")
			}
			text = text[1:]
		}
		if name == "" {
			return nil, "", errors.New("empty field")
		}
		for _, part := range strings.Split(name, "/") {
			if part == "" {
				return nil, "", errors.New("empty field")
			}
		}
		fields.add(strings.Split(name, "/"), inner)
		text = strings.TrimLeft(text, " ")
		if !strings.HasPrefix(text, ",") {
			return fields, text, nil
		}
		text = text[1:]
	}
}

// add records a field path, a/b/c, with what it wants inside.
func (fields Fields) add(path []string, inner Fields) {
	if len(path) == 1 {
		if existing, ok := fields[path[0]]; ok && existing == nil {
			return
		}
		fields[path[0]] = inner
		return
	}
	next, ok := fields[path[0]]
	if ok && next == nil {
		return
	}
	if !ok {
		next = Fields{}
		fields[path[0]] = next
	}
	next.add(path[1:], inner)
}

// Apply keeps of a resource only the fields selected.
func (fields Fields) Apply(value any) any {
	if fields == nil {
		return value
	}
	if _, all := fields["*"]; all {
		return value
	}
	switch value := value.(type) {
	case map[string]any:
		kept := map[string]any{}
		for name, inner := range fields {
			if field, ok := value[name]; ok {
				kept[name] = inner.Apply(field)
			}
		}
		return kept
	case []any:
		kept := make([]any, len(value))
		for i, item := range value {
			kept[i] = fields.Apply(item)
		}
		return kept
	default:
		return value
	}
}
