package app

import (
	"context"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who wrote after the backup a server was put back to. What they wrote isn't
// on the server any more, and only their own devices say so, to them: the
// administrator who had it restored is shown their names, to tell them or to
// take the restore back (2026-12-30). They are read from the data the restore
// put aside, as long as it is kept.

const (
	restoredOverStoreKey = "leafenRestoredOver"
	restoredOverPeople   = 50
	restoredOverWait     = 5 * time.Second
)

// restoredOverRead is what one folder of data put aside said.
type restoredOverRead struct {
	folder string
	over   *administratorRestoredOver
}

// readRestoredOver is who changed pages in the data the last restore put
// aside, past the moment the backup is of; nil where none did, for a takeover,
// whose data aside is the server's own from before, and where it can't be told.
func readRestoredOver(app core.App, state restoredState) *administratorRestoredOver {
	if state.Before == "" || state.keptLong() {
		return nil
	}
	if read, ok := app.Store().Get(restoredOverStoreKey).(restoredOverRead); ok && read.folder == state.Before {
		return read.over
	}
	over, err := changedPagesIn(filepath.Join(restoreWorkDir(app.DataDir()), state.Before), currentRestoredMoment(app))
	if err != nil {
		// The settings go on without it.
		app.Logger().Warn("leafen restore: who wrote after the backup couldn't be read", "error", err)
	}
	app.Store().Set(restoredOverStoreKey, restoredOverRead{folder: state.Before, over: over})
	return over
}

func currentRestoredMoment(app core.App) time.Time {
	made, anew := readDataMoment(app.DataDir(), currentDataEpoch(app))
	if anew {
		return time.Time{}
	}
	return made
}

func changedPagesIn(dataDir string, since time.Time) (*administratorRestoredOver, error) {
	if since.IsZero() {
		return nil, nil
	}
	opened, err := openDataBeside(dataDir)
	if err != nil {
		return nil, err
	}
	defer opened.Close()
	ctx, cancel := context.WithTimeout(context.Background(), restoredOverWait)
	defer cancel()
	people := []struct {
		Name  string `db:"name"`
		Email string `db:"email"`
		Pages int    `db:"pages"`
		All   int    `db:"people"`
	}{}
	if err := dbx.NewFromDB(opened, "sqlite").NewQuery(`
		SELECT [[person.name]], [[person.email]], COUNT(DISTINCT [[activity.page_id]]) AS [[pages]], COUNT(*) OVER () AS [[people]]
		FROM {{leafen_workspace_activity}} AS [[activity]]
		JOIN {{users}} AS [[person]] ON [[person.id]] = [[activity.actor_id]]
		WHERE [[activity.last_at]] > {:since}
		GROUP BY [[person.id]] ORDER BY [[pages]] DESC, [[person.name]], [[person.id]] LIMIT {:most}
	`).WithContext(ctx).Bind(dbx.Params{"since": since.UnixMilli(), "most": restoredOverPeople}).All(&people); err != nil || len(people) == 0 {
		return nil, err
	}
	over := &administratorRestoredOver{Since: since.UTC().Format(time.RFC3339), People: make([]administratorPersonWrote, 0, len(people))}
	for _, person := range people {
		over.People = append(over.People, administratorPersonWrote{Name: person.Name, Email: person.Email, Pages: person.Pages})
		over.MorePeople = person.All - len(people)
	}
	return over, nil
}
