// Package richtext reads Block Kit's rich text blocks — what a message, a
// draft's box and a list's cell hold — as far as the server needs to: the plain
// words in them, and whether their links lead where a link may.
package richtext

import (
	"encoding/json"
	"strings"
)

// LinksAllowed says whether every link in a block leads where a message's
// link may: an http, https or mailto address, the rule the screens draw
// links by — any other kind (file:, javascript:, an app's own scheme) makes
// the blocks invalid.
func LinksAllowed(node any) bool {
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			if !LinksAllowed(item) {
				return false
			}
		}
	case map[string]any:
		if value["type"] == "link" {
			address, _ := value["url"].(string)
			if !Opens(address) {
				return false
			}
		}
		for _, child := range value {
			if !LinksAllowed(child) {
				return false
			}
		}
	}
	return true
}

// Opens says whether an address is one a link may open.
func Opens(address string) bool {
	lower := strings.ToLower(strings.TrimSpace(address))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")
}

// Words are the plain words of rich text blocks: what search and notices
// read of a message sent with blocks and no text, and a cell's own text.
func Words(blocks string) string {
	return wordsOf(blocks, true)
}

// Plain are the words of rich text blocks as they read, without whom they
// call on: the people, channels and groups in them left out, a broadcast
// its word after "!" (!here) — what a code channel made of a message is named.
func Plain(blocks string) string {
	return wordsOf(blocks, false)
}

// wordsOf are the words of rich text blocks, those called on in them as mrkdwn
// writes them (called) or left out.
func wordsOf(blocks string, called bool) string {
	var list []any
	if json.Unmarshal([]byte(blocks), &list) != nil {
		return ""
	}
	var words strings.Builder
	var walk func(node any)
	walk = func(node any) {
		switch value := node.(type) {
		case []any:
			for _, item := range value {
				walk(item)
			}
		case map[string]any:
			switch value["type"] {
			case "text", "link":
				if text, ok := value["text"].(string); ok {
					words.WriteString(text)
				} else if url, ok := value["url"].(string); ok {
					words.WriteString(url)
				}
			case "user":
				if id, ok := value["user_id"].(string); ok && called {
					words.WriteString("<@" + id + ">")
				}
			case "channel":
				if id, ok := value["channel_id"].(string); ok && called {
					words.WriteString("<#" + id + ">")
				}
			case "usergroup":
				if id, ok := value["usergroup_id"].(string); ok && called {
					words.WriteString("<!subteam^" + id + ">")
				}
			case "broadcast":
				if everyone, ok := value["range"].(string); ok && called {
					words.WriteString("<!" + everyone + ">")
				} else if ok {
					words.WriteString("!" + everyone)
				}
			case "emoji":
				if name, ok := value["name"].(string); ok {
					words.WriteString(":" + name + ":")
				}
			}
			if elements, ok := value["elements"]; ok {
				walk(elements)
				if kind, _ := value["type"].(string); kind != "rich_text" && kind != "rich_text_list" {
					words.WriteString("\n")
				}
			}
		}
	}
	walk(list)
	return strings.TrimSpace(words.String())
}

// Of is plain text as rich text blocks, "" as none.
func Of(text string) string {
	if strings.TrimSpace(text) == "" {
		return "[]"
	}
	blocks, err := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": []any{
		map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "text", "text": text}}},
	}}})
	if err != nil {
		return "[]"
	}
	return string(blocks)
}
