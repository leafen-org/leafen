package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// The start screen's "칭찬 한마디 남겨 주세요" card, Leafen's one ask in the app
// and its administrators' alone, opens a discussion where people leave a kind
// word, and beside it Leafen's repository for a star
// (web/src/components/startScreen/PraiseCard.tsx). An administrator who
// pressed either half once has a small pill in its place, on every device of
// theirs: the account keeps that they did in the JSON that keeps their start
// screen (account_start_screen.go), and their display preferences carry it as
// praiseCardPressed (account_display_preferences.go). It is kept apart from
// githubSupportOpened (account_github_support.go), so whoever pressed what
// asked for a star before sees this card whole once. The server's one
// decision for the card — the administrator's switch, or
// LEAFEN_SPONSOR_CREDIT=off over it — takes it away for everyone
// (sponsorCreditShown, sponsor_credit.go).

// startScreenPraiseCardPressed reads it from the start screen the account
// keeps; not pressed where it keeps none or can't be read.
func startScreenPraiseCardPressed(stored string) bool {
	return startScreenKeptIn(stored).PraiseCardPressed
}

// keepPraiseCardPressed keeps it with the start screen.
func keepPraiseCardPressed(app core.App, userID string, pressed bool) error {
	return keepInStartScreen(app, userID, func(kept *keptStartScreen) { kept.PraiseCardPressed = pressed })
}
