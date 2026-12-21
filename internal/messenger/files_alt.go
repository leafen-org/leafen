package messenger

import (
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// A picture's words for what it shows, as Slack's alt text: given as its
// upload begins (files.getUploadURLExternal's alt_txt) or completes, or by
// its uploader after (files.edit, files_edit.go — the screens' "ALT"), and written in the
// file's alt_txt.

// mostAlt is the longest a picture's words may be.
const mostAlt = 1000

// altArg is a call's words for a picture, refused when too long.
func altArg(words string) (string, error) {
	words = strings.TrimSpace(words)
	if utf8.RuneCountInString(words) > mostAlt {
		return "", slackapi.Refuse("invalid_arguments")
	}
	return words, nil
}
