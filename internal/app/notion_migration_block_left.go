package app

import (
	"bytes"
	"encoding/json"
)

// notionMigrationBlockAsLeft says whether a block is as the run left it,
// which the ledger keeps (state): nobody changed it in Leafen since. What the
// editor reads once for a block and keeps on it as the page is opened — a
// picture's pixel size, a bookmark's name — is no one's change
// (graphBlockFillKeys): before 2026-12-29 a page only opened held on to a
// picture its source had deleted, as though someone had worked on it.
func notionMigrationBlockAsLeft(block storedNotionBlock, document *notionYgoDocument, state string) (bool, error) {
	now, err := notionMigrationBlockState(block, document)
	if err != nil || now == state {
		return err == nil, err
	}
	unfilled, filled := withoutGraphBlockFills(block.Type, block.Content)
	if !filled {
		return false, nil
	}
	block.Content = unfilled
	now, err = notionMigrationBlockState(block, document)
	return err == nil && now == state, err
}

// withoutGraphBlockFills is a block's content, as it is written, less what
// the editor read for it, and whether it held any.
func withoutGraphBlockFills(blockType, content string) (string, bool) {
	fills := graphBlockFillKeys[blockType]
	decoder := json.NewDecoder(bytes.NewReader([]byte(content)))
	if open, err := decoder.Token(); len(fills) == 0 || err != nil || open != json.Delim('{') {
		return content, false
	}
	kept, filled := bytes.NewBufferString("{"), false
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return content, false
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return content, false
		}
		key, _ := name.(string)
		if fills[key] {
			filled = true
			continue
		}
		if kept.Len() > 1 {
			kept.WriteByte(',')
		}
		encoded, err := json.Marshal(key)
		if err != nil {
			return content, false
		}
		kept.Write(encoded)
		kept.WriteByte(':')
		kept.Write(value)
	}
	kept.WriteByte('}')
	return kept.String(), filled
}
