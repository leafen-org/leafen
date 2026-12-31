package app

import "encoding/json"

// The names a database's block keeps for Leafen alone — its own beside its
// source's (full_page_database_own_name.go), and the one it was made with
// (database_block_title.go) — are no words a screen shows, but a block's
// content carries them. A mention closed to the reader in them stands in
// marks as in its other names, and the two without spans, which spell the
// same names, are left out for them; a block written without what its writer
// wasn't given keeps it.

// databaseKeptNamesAsRead reads them as their reader does.
func databaseKeptNamesAsRead(content map[string]any, closer func() searchMentionCloser) {
	graphNameAsRead(content, databaseOwnTitleKey, databaseOwnTitleSpansKey, closer)
	for _, key := range []string{databaseOwnTitleSpansKey, "pageTitleSpans"} {
		spans, _ := content[key].([]any)
		for _, raw := range spans {
			if span, ok := raw.(map[string]any); ok && span[publicMentionUnavailableKey] == true {
				delete(content, databaseOwnTitleForKey)
				delete(content, databaseBlockTitleKey)
				return
			}
		}
	}
}

// databaseKeptNamesAsStored is a database block's content as written, with
// those of the names it was read without, or in marks, as they are stored.
func databaseKeptNamesAsStored(stored string, raw json.RawMessage) json.RawMessage {
	kept, content := map[string]any{}, map[string]any{}
	if len(raw) == 0 || json.Unmarshal([]byte(stored), &kept) != nil || json.Unmarshal(raw, &content) != nil {
		return raw
	}
	changed := false
	put := func(key string, asRead bool) {
		if value, there := kept[key]; asRead && there {
			content[key], changed = value, true
		} else if _, sent := content[key]; asRead && sent {
			delete(content, key)
			changed = true
		}
	}
	marked := func(key string) bool {
		encoded, err := json.Marshal(content[key])
		return err == nil && holdsMentionMarks(string(encoded))
	}
	own := marked(databaseOwnTitleKey) || marked(databaseOwnTitleSpansKey)
	put(databaseOwnTitleKey, own)
	put(databaseOwnTitleSpansKey, own)
	for _, key := range []string{databaseOwnTitleForKey, databaseBlockTitleKey} {
		_, sent := content[key]
		put(key, !sent)
	}
	if encoded, err := json.Marshal(content); changed && err == nil {
		return encoded
	}
	return raw
}
