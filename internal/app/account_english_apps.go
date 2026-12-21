package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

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
	kept := keptStartScreen{}
	return stored != "" && json.Unmarshal([]byte(stored), &kept) == nil && kept.EnglishApps
}

// keepEnglishAppsShown keeps the choice beside the start screen's order and
// hidden places, which stay as they are. The person's row of display
// preferences is there already: the change is saved with them.
func keepEnglishAppsShown(app core.App, userID string, on bool) error {
	kept, err := loadKeptStartScreen(app, userID)
	if err != nil {
		return err
	}
	kept.EnglishApps = on
	stored, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_account_display_preferences}} SET [[start_screen]] = {:startScreen}, [[updated_at]] = {:updatedAt}
		WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": userID, "startScreen": string(stored), "updatedAt": time.Now().UnixMilli()}).Execute()
	return err
}
