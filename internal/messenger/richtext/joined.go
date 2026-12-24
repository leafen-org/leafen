package richtext

import "encoding/json"

// Elements are the rich text elements of what someone wrote: its blocks', or
// the rich text its words say.
func Elements(text, blocks string) []any {
	elements := []any{}
	var list []map[string]any
	if blocks != "" && json.Unmarshal([]byte(blocks), &list) == nil {
		for _, block := range list {
			if parts, ok := block["elements"].([]any); ok && block["type"] == "rich_text" {
				elements = append(elements, parts...)
			}
		}
	}
	if len(elements) == 0 {
		elements = FromText(text)
	}
	return elements
}

// Joined is one's rich text elements after another's, as blocks.
func Joined(first, then []any) string {
	// Words after words go on a line of their own in the same section, as a
	// box keeps two lines of words: one line break, no empty line between.
	if last := len(first) - 1; last >= 0 && len(then) > 0 {
		before, _ := first[last].(map[string]any)
		after, _ := then[0].(map[string]any)
		if before["type"] == "rich_text_section" && after["type"] == "rich_text_section" {
			parts, _ := before["elements"].([]any)
			more, _ := after["elements"].([]any)
			words := append(append(append([]any{}, parts...), map[string]any{"type": "text", "text": "\n"}), more...)
			first = append(first[:last:last], map[string]any{"type": "rich_text_section", "elements": words})
			then = then[1:]
		}
	}
	blocks, err := json.Marshal([]any{map[string]any{"type": "rich_text", "elements": append(first, then...)}})
	if err != nil {
		return ""
	}
	return string(blocks)
}
