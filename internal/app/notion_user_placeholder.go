package app

import (
	"fmt"
	"strconv"
	"strings"
)

// notionUserPlaceholder is what a Notion person an import kept without a
// name is called, on the screens (web/src/lib/notionUserPlaceholder.ts) and
// in what the server writes alike: a Notion user named by a short code that
// tells two of them apart; "" for any other ID.
func notionUserPlaceholder(language, id string) string {
	notionID, imported := strings.CutPrefix(id, importedPeopleSourcePrefix)
	if !imported || notionID == "" {
		return ""
	}
	hash := uint32(0x811c9dc5)
	for index := 0; index < len(notionID); index++ {
		hash ^= uint32(notionID[index])
		hash *= 0x01000193
	}
	code := strings.ToUpper(strconv.FormatUint(uint64(hash), 36))
	code = strings.Repeat("0", max(0, 7-len(code))) + code
	if language == accountLanguageKo {
		return fmt.Sprintf("Notion %s 사용자", code)
	}
	return fmt.Sprintf("Notion %s user", code)
}
