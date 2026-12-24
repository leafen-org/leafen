package messenger

import (
	"encoding/json"
	"slices"
	"unicode/utf8"
)

// A person's own views of their Activity, tabs beside its own: kept whole in
// their preference activity_views as a JSON list, in the tabs' order, so every
// device of theirs has them. Each picks what the list picks by (activity.feed).

// mostActivityViews is how many one may make.
const mostActivityViews = 50

type activityView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Emoji string `json:"emoji"`
	// The suggestion it was made from ("unread", "reactions", "starred"), which
	// names it in the reader's language while it has no name of its own.
	Made    string   `json:"made"`
	Unread  bool     `json:"unread"`
	From    string   `json:"from"`
	Kinds   []string `json:"kinds"`
	VIPs    bool     `json:"vips"`
	Cleared bool     `json:"cleared"`
	// Conversations by their IDs, and sections of the sidebar as "section:<id>".
	Places []string `json:"places"`
}

// activityViewsOK says whether a value is views the screens can read: "" for
// none.
func activityViewsOK(value string) bool {
	if value == "" {
		return true
	}
	var views []activityView
	if len(value) > mostListed || json.Unmarshal([]byte(value), &views) != nil || len(views) > mostActivityViews {
		return false
	}
	made := map[string]bool{}
	for _, one := range views {
		if one.ID == "" || len(one.ID) > 32 || made[one.ID] || utf8.RuneCountInString(one.Name) > 80 || one.Emoji != "" && !emojiRule.MatchString(one.Emoji) ||
			one.Name == "" && one.Made == "" || !slices.Contains([]string{"", "unread", "reactions", "starred"}, one.Made) ||
			!slices.Contains([]string{"", "people", "apps"}, one.From) || len(one.Places) > 1000 ||
			slices.ContainsFunc(one.Kinds, func(kind string) bool { return !activityKinds[kind] }) ||
			slices.ContainsFunc(one.Places, func(place string) bool { return place == "" || len(place) > 64 }) {
			return false
		}
		made[one.ID] = true
	}
	return true
}
