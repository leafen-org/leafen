package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// serviceLanguages is the language each of the people named reads Leafen in
// (account.Checks.Languages), by the rule one person's is read by
// (languageCodeFor): what they chose and what their screens last named are
// read in one question, however many they are.
func serviceLanguages(ctx context.Context, app core.App, userIDs []string) (map[string]string, error) {
	languages := make(map[string]string, len(userIDs))
	if len(userIDs) == 0 {
		return languages, nil
	}
	people, err := json.Marshal(userIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID     string `db:"id"`
		Chosen string `db:"chosen"`
		Screen string `db:"screen"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[person]].[[value]] AS [[id]],
			COALESCE([[choice]].[[language_preference]], '') AS [[chosen]],
			COALESCE([[screen]].[[language]], '') AS [[screen]]
		FROM json_each({:people}) [[person]]
		LEFT JOIN {{leafen_account_preferences}} [[choice]] ON [[choice]].[[owner_id]] = [[person]].[[value]]
		LEFT JOIN {{` + personScreenLanguageTable + `}} [[screen]] ON [[screen]].[[owner_id]] = [[person]].[[value]]
	`).WithContext(ctx).Bind(dbx.Params{"people": string(people)}).All(&rows); err != nil {
		return nil, err
	}
	memory := personLanguageMemoryOf(app)
	for _, row := range rows {
		// Kept as reading it alone keeps it (lastScreenLanguage), so the rule
		// asks for none of them again; one named since is the newer.
		memory.screens.LoadOrStore(row.ID, row.Screen)
		requested, _ := requestLanguageFor(ctx, row.ID)
		languages[row.ID] = languageCodeFor(app, row.ID, row.Chosen, requested)
	}
	return languages, nil
}
