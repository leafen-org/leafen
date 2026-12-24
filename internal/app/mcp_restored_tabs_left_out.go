package app

import (
	"encoding/json"
	"fmt"
	"strings"
)

// mcpRestoredTabsNote adds to a restore's note the tabs of other databases a
// database came back without (databaseTabsLeftOut).
func mcpRestoredTabsNote(note, id string, result nativeOperationResult) string {
	restored := deletedDatabaseRestored{}
	encoded, err := json.Marshal(result.Body)
	if err != nil || json.Unmarshal(encoded, &restored) != nil || restored.LinkedTabsLeftOut == 0 {
		return note
	}
	tabs := "a tab"
	if restored.LinkedTabsLeftOut > 1 {
		tabs = fmt.Sprintf("%d tabs", restored.LinkedTabsLeftOut)
	}
	return strings.TrimSpace(fmt.Sprintf(
		"%s Database %s came back with its own rows and without %s it had of another database, which is gone or closed to you.",
		note, id, tabs,
	))
}
