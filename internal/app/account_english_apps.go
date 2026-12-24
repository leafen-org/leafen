package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// The app list a person adds apps from — the server's app market, which the
// start screen's "앱 추가" opens, and an organization's page plugins — shows
// the apps that speak the person's screen language, and those in English as
// well once the person turns "영어 앱도 보기" on (the web app's
// appMarketLanguages.ts). The choice is the person's, on every device of
// theirs: the account keeps it in the JSON that keeps their start screen
// (account_start_screen.go), and their display preferences carry it as
// englishAppsShown (account_display_preferences.go).

// startScreenShowsEnglishApps reads the choice from the start screen the
// account keeps; off where it keeps none or can't be read.
func startScreenShowsEnglishApps(stored string) bool {
	return startScreenKeptIn(stored).EnglishApps
}

// keepEnglishAppsShown keeps the choice with the start screen.
func keepEnglishAppsShown(app core.App, userID string, on bool) error {
	return keepInStartScreen(app, userID, func(kept *keptStartScreen) { kept.EnglishApps = on })
}
