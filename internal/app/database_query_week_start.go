package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A week named from today — "this week" — starts on the day its reader's
// weeks do: Monday where the person starts their weeks on Monday (their
// display preferences, account_display_preferences.go), else Sunday (on a
// Tuesday "this week" keeps Monday to Sunday, in a calendar and its rows).
// Each query their person sends reads it — the screen's, the API's and an
// agent's alike — and it is kept apart in the query's hash, so rows kept for
// a week from Sunday are never given for one from Monday.

// inWeekOf is the reading with its person's week start; a query with no
// person, or one whose preferences can't be read, keeps Sunday.
func (mentions databaseQueryMentions) inWeekOf(app core.App, principalID string) databaseQueryMentions {
	if principalID == "" {
		return mentions
	}
	preferences, err := loadAccountDisplayPreferences(app, principalID)
	// dropped read: an unread preference keeps the week from Sunday, as before it was read; the query still answers
	if err != nil || !preferences.WeekStartsOnMonday {
		return mentions
	}
	mentions.weekStart = time.Monday
	mentions.key += "@monday"
	return mentions
}

// weekStartDay is the day the reading's weeks start on.
func (reading *databaseQueryMentionReading) weekStartDay() time.Weekday {
	if reading == nil {
		return time.Sunday
	}
	return reading.weekStart
}
