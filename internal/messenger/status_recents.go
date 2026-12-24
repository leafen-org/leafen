package messenger

import (
	"encoding/json"
	"unicode/utf8"
)

// recentStatusesPref keeps the statuses a person set lately, newest first,
// as the status window offers them again under "Recent": each its emoji,
// its words, the suggestion it came from and how long it lasted. The
// window shows the first few; one taken off there lets the next come back.
const recentStatusesPref = "recent_statuses"

// mostRecentStatuses is how many are kept.
const mostRecentStatuses = 10

// recentStatusLasts are the lengths a status was set for, by the window's names.
var recentStatusLasts = map[string]bool{"never": true, "half": true, "hour": true, "four": true, "today": true, "week": true}

type recentStatus struct {
	Emoji     string `json:"emoji"`
	Text      string `json:"text"`
	Canonical string `json:"canonical,omitempty"`
	Lasts     string `json:"lasts"`
}

// recentStatusesRule takes the kept list as the window writes it.
func recentStatusesRule(value string) bool {
	if value == "" {
		return true
	}
	var list []recentStatus
	if len(value) > 8<<10 || json.Unmarshal([]byte(value), &list) != nil || len(list) > mostRecentStatuses {
		return false
	}
	for _, one := range list {
		if (one.Emoji == "" && one.Text == "") || (one.Emoji != "" && !emojiName.MatchString(one.Emoji)) ||
			utf8.RuneCountInString(one.Text) > profileLimits["status_text"] || !recentStatusLasts[one.Lasts] ||
			(one.Canonical != "" && canonicalStatus(one.Canonical) == "") {
			return false
		}
	}
	return true
}
