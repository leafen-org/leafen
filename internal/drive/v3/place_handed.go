package v3

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// The places of apps the server's administrators passed on to someone else.
// Who manages an app is whose its files are to see (place.go), and the drive's
// own administration goes round no one: its log tells of a file there without
// its name, or whom the app gave it to; a legal matter's search finds none of
// them, and its export gives none; an alert of a data protection rule names
// none. The rules themselves hold as before — what a hold or a retention rule
// keeps is kept, and what a data protection rule stops is stopped. Once an
// administrator takes the app back, which is told to whoever managed it, all
// of it shows again.
//
// useDomainAdminAccess opens no app's place to anyone, passed on or not
// (placeRole), and a transfer of a person's files has none of them, which no
// person owns (transferInTurns).

// handedPlace is a place whose app was passed on, with the app's name.
type handedPlace struct{ id, name string }

// handedPlaces are those places, named for a reader. Where the server can't say
// which were passed on, every app's is held as one.
func (api *API) handedPlaces(ctx context.Context, q querier, reader string) ([]handedPlace, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, app_id, name FROM drives WHERE app_id IS NOT NULL ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	places, apps := []handedPlace{}, []string{}
	for rows.Next() {
		var one handedPlace
		var app string
		if err := rows.Scan(&one.id, &app, &one.name); err != nil {
			rows.Close()
			return nil, err
		}
		places, apps = append(places, one), append(apps, app)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(places) == 0 {
		return nil, err
	}
	if api.appPeople.Handed == nil {
		return places, nil
	}
	handed, err := api.appPeople.Handed(ctx, reader)
	if err != nil {
		return places, nil
	}
	kept := places[:0]
	for at, one := range places {
		if name, passed := handed[apps[at]]; passed {
			if name != "" {
				one.name = name
			}
			kept = append(kept, one)
		}
	}
	return kept, nil
}

// readerOf is who a request is, for what is named for them.
func readerOf(ctx context.Context) string {
	identity, _ := account.FromContext(ctx)
	return identity.UserID
}

// handedDrives are their shared drives' IDs, as a query takes a list (listed).
func handedDrives(places []handedPlace) string {
	ids := make([]string, 0, len(places))
	for _, one := range places {
		ids = append(ids, one.id)
	}
	return listed(ids)
}

func inHanded(places []handedPlace, driveID string) bool {
	return driveID != "" && slices.ContainsFunc(places, func(one handedPlace) bool { return one.id == driveID })
}

// handedNames are the apps', as an answer says whose files it leaves out.
func handedNames(places []handedPlace) []string {
	names := make([]string, 0, len(places))
	for _, one := range places {
		names = append(names, one.name)
	}
	return names
}

// handedTitles are what a file of such a place is called where its name would
// stand, by language, with the app's name in it.
var handedTitles = map[string]string{"en": "A file of the app “%s”", "ko": "‘%s’ 앱의 파일"}

// unnamed answers for whoever reads what a file in a shared drive is called
// without its name, false for one whose name they may read.
func (api *API) unnamed(ctx context.Context, userID string, places []handedPlace) func(driveID string) (string, bool) {
	if len(places) == 0 {
		return func(string) (string, bool) { return "", false }
	}
	language, _, _ := strings.Cut(api.languageOf(ctx, userID), "-")
	title := handedTitles[language]
	if title == "" {
		title = handedTitles["en"]
	}
	return func(driveID string) (string, bool) {
		at := slices.IndexFunc(places, func(one handedPlace) bool { return driveID != "" && one.id == driveID })
		if at < 0 {
			return "", false
		}
		return fmt.Sprintf(title, places[at].name), true
	}
}

// handedDetail are the parts of an event the log tells of a file in such a
// place: what a rule was and did, never a name, a folder or a person.
var handedDetail = []string{"rule_id", "rule_name", "severity", "scan_type", "triggered_action", "outcome"}

// withoutNames is an event of the log as it is told of a file in such a place.
func (one happening) withoutNames(title string) happening {
	one.title, one.detail = title, detailOnly(one.detail, handedDetail)
	return one
}
