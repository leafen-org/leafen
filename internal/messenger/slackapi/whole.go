package slackapi

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Whole gives an app addresses it can open: the messenger's screens read a
// file's, a picture's or an upload's by its path on the server they are on,
// and an app is elsewhere. prefix is what those paths begin with.
func Whole(value any, origin, prefix string) (any, error) {
	encoded, err := json.Marshal(value)
	if err != nil || origin == "" || !bytes.Contains(encoded, []byte(`"`+prefix)) {
		return value, err
	}
	var plain any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&plain); err != nil {
		return nil, err
	}
	return whole(plain, origin, prefix), nil
}

// addresses says whether a field holds an address rather than someone's
// words.
func addresses(name string) bool {
	for _, start := range []string{"url", "thumb_", "image_", "permalink"} {
		if strings.HasPrefix(name, start) {
			return true
		}
	}
	return strings.HasSuffix(name, "_url")
}

func whole(node any, origin, prefix string) any {
	switch node := node.(type) {
	case []any:
		for at, one := range node {
			node[at] = whole(one, origin, prefix)
		}
	case map[string]any:
		for name, value := range node {
			// An emoji's address is under its own name.
			if named, ok := value.(map[string]any); ok && name == "emoji" {
				for emoji, address := range named {
					if word, ok := address.(string); ok && strings.HasPrefix(word, prefix) {
						named[emoji] = origin + word
					}
				}
			}
			if word, ok := value.(string); ok && strings.HasPrefix(word, prefix) && addresses(name) {
				node[name] = origin + word
			} else if !ok {
				node[name] = whole(value, origin, prefix)
			}
		}
	}
	return node
}
