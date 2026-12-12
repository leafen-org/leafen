package app

import (
	"encoding/json"
	"strings"
)

// pageDuplicationClosedToggle starts a copy's toggles closed: which
// toggles are open is how a reader left the
// original, not part of what is copied.
func pageDuplicationClosedToggle(blockType, content string) string {
	if !isToggleBlockType(blockType) {
		return content
	}
	fields := map[string]any{}
	if err := json.Unmarshal([]byte(content), &fields); err != nil {
		return content
	}
	if !closeCopiedToggle(blockType, fields) {
		return content
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return content
	}
	return string(encoded)
}

// closeCopiedToggle closes a copied toggle's or toggle heading's content in
// place, as every copy's starts — a page's, a block's duplicate or paste, a
// button's inserted blocks, open or closed in what was copied — and says
// whether it changed it.
func closeCopiedToggle(blockType string, content map[string]any) bool {
	if !isToggleBlockType(blockType) || content == nil {
		return false
	}
	if collapsed, _ := content["collapsed"].(bool); collapsed {
		return false
	}
	content["collapsed"] = true
	return true
}
func isToggleBlockType(blockType string) bool {
	return blockType == graphBlockTypeToggle || strings.HasPrefix(blockType, "toggle_heading_")
}
