package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A date mention shows its date in one of its formats: the full date, the
// short date, month/day/year,
// day/month/year, year/month/day, or relative to today. A mention made in
// the editor takes its maker's default, the account's "날짜 형식"
// (account_display_preferences.go); one made through the API shows its
// full date. A mention without one reads as relative, as
// Leafen's mentions showed before they had a format.

const (
	dateMentionFormatFull     = "full"
	dateMentionFormatRelative = "relative"
)

var dateMentionFormats = map[string]struct{}{
	dateMentionFormatFull: {}, "short": {}, "month_day_year": {}, "day_month_year": {}, "year_month_day": {},
	dateMentionFormatRelative: {},
}

func validDateMentionFormat(format string) bool {
	_, ok := dateMentionFormats[format]
	return ok
}

// A date mention with a time shows it in 12 hours (its default, kept as no
// value), 24 hours or not at all ("시간 형식").
func validDateMentionTimeFormat(format string) bool {
	return format == "12" || format == "24" || format == "hidden"
}

// loadAccountDateFormat is the format an account has its days in, relative to
// today where it chose none: what a service writes it a date by.
func loadAccountDateFormat(app core.App, userID string) string {
	format := ""
	// dropped read: the format only words the days told; unread, they are worded as for one who chose none
	if err := app.DB().NewQuery(`
		SELECT [[date_mention_format]] FROM {{leafen_account_display_preferences}} WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": userID}).Row(&format); err != nil || !validDateMentionFormat(format) {
		return dateMentionFormatRelative
	}
	return format
}
