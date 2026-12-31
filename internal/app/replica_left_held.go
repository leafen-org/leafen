package app

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/datafiles"
)

// What a server taken over took and the one that took over doesn't have can't
// be told from the time alone. A change has the time its writing began, and a
// piece of the replica the time it was put together, once its pages had been
// read: a change stored between the two isn't in the piece and is older than
// it, and one in ten takeovers told of one change fewer than had stayed. Nor is
// a newer time a change: a server started again puts a page's words together,
// which moves their time on. So the server that takes over says what the
// databases that came hold of the last minutes, each change in the state it is
// in there, and the one taken over tells of those it has that aren't among them.

// replicaHeldBefore is how long before a database's last change that came what
// it holds is said: longer than any write waits its turn and takes.
const replicaHeldBefore = 2 * time.Minute

// replicaHeldWithin is how long the looking may hold a takeover up. One that
// takes longer goes on without, and what stayed is told by the time.
const replicaHeldWithin = 20 * time.Second

// replicaHeld is what a database that came holds of the changes since a moment,
// in milliseconds, each named with its state.
type replicaHeld struct {
	Since  int64    `json:"since"`
	States []string `json:"states"`
}

// changesBeyond is from which moment on a server looks for the changes a
// database that came as of at doesn't have, and which of those it has.
func (asOf replicaLeftAsOf) changesBeyond(database string) (since time.Time, held map[string]bool) {
	came, said := asOf.Held[database]
	if !said {
		return time.UnixMilli(asOf.Databases[database]).UTC(), nil
	}
	held = make(map[string]bool, len(came.States))
	for _, state := range came.States {
		held[state] = true
	}
	return time.UnixMilli(came.Since).UTC(), held
}

// heldAsTakenOver is what the databases in a folder hold of the time about
// their last change, by the database's name.
func heldAsTakenOver(ctx context.Context, folder string, asOf map[string]int64) (map[string]replicaHeld, error) {
	ctx, cancel := context.WithTimeout(ctx, replicaHeldWithin)
	defer cancel()
	held := map[string]replicaHeld{}
	for database, at := range asOf {
		since, states := time.UnixMilli(at).Add(-replicaHeldBefore).UTC(), []string{}
		read := func(data *sql.DB) (err error) {
			states, err = documentsHeldSince(ctx, dbx.NewFromDB(data, "sqlite"), since)
			return err
		}
		if database != dataDatabaseFile {
			service, counts := serviceCounting(mountedServices, database)
			if !counts {
				continue
			}
			read = func(data *sql.DB) (err error) {
				states, err = service.ChangedSince(ctx, data, since)
				return err
			}
		}
		if err := datafiles.OpenAt(folder, datafiles.File{Name: database}, read); err != nil {
			return nil, err
		}
		held[database] = replicaHeld{Since: since.UnixMilli(), States: append([]string{}, states...)}
	}
	return held, nil
}

// serviceCounting is the service whose changes a database holds, of those that
// count them.
func serviceCounting(services []Service, database string) (Service, bool) {
	at := slices.IndexFunc(services, func(service Service) bool {
		return service.ChangedSince != nil && service.Name == replicaDatabaseService(database)
	})
	if at < 0 {
		return Service{}, false
	}
	return services[at], true
}

// takenPage is a page as a server's data holds it, and when it and its words,
// which are stored apart, were last written there.
type takenPage struct {
	ID         string `db:"id"`
	Title      string `db:"title"`
	Written    string `db:"written"`
	WordsAt    string `db:"words_at"`
	WordsState string `db:"words_state"`
}

func (page takenPage) state() string { return "page " + page.ID + " " + page.Written }

// words is how far the page's words go: putting them together moves their time
// on, and not the number their next change takes. One replaced whole begins at
// the first again, and is told by its time.
func (page takenPage) words() string { return "words " + page.ID + " " + page.WordsState }

// pagesTakenSince gives the pages written since a moment, the last first, and,
// with waiting, those whose words are still to be put together.
func pagesTakenSince(ctx context.Context, db dbx.Builder, since time.Time, waiting bool, each func(takenPage)) error {
	alsoWaiting := ""
	if waiting {
		alsoWaiting = ` OR [[words]].[[compaction_status]] = 'pending'`
	}
	rows, err := db.NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[title]], [[page]].[[updated]] AS [[written]], COALESCE([[words]].[[updated]], '') AS [[words_at]],
			COALESCE(CASE WHEN [[words]].[[next_sequence]] > 1 THEN CAST([[words]].[[next_sequence]] AS TEXT) ELSE [[words]].[[updated]] END, '') AS [[words_state]]
		FROM {{leafen_pages}} AS [[page]] LEFT JOIN {{leafen_ygo_documents}} AS [[words]] ON [[words]].[[room]] = [[page]].[[id]]
		WHERE NOT [[page]].[[notion_import_staging]] AND ([[page]].[[updated]] > {:since} OR [[words]].[[updated]] > {:since}` + alsoWaiting + `)
		ORDER BY [[page]].[[updated]] DESC, [[page]].[[id]]
	`).WithContext(ctx).Bind(dbx.Params{"since": since.Format(takenPageLayout)}).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		page := takenPage{}
		if err := rows.ScanStruct(&page); err != nil {
			return err
		}
		each(page)
	}
	return rows.Err()
}

const takenPageLayout = "2006-01-02 15:04:05.000Z"

// commentsTakenSince is the comments written since a moment, each in its state.
func commentsTakenSince(ctx context.Context, db dbx.Builder, since time.Time) ([]string, error) {
	states := []string{}
	err := db.NewQuery(`
		SELECT 'comment ' || [[id]] || ' ' || [[updated_at]] FROM {{leafen_comments}} WHERE julianday([[updated_at]]) > julianday({:since})
	`).WithContext(ctx).Bind(dbx.Params{"since": since.Format(time.RFC3339Nano)}).Column(&states)
	return states, err
}

// documentsHeldSince is what the documents' database that came holds.
func documentsHeldSince(ctx context.Context, db dbx.Builder, since time.Time) ([]string, error) {
	states, err := commentsTakenSince(ctx, db, since)
	if err != nil {
		return nil, err
	}
	return states, pagesTakenSince(ctx, db, since, true, func(page takenPage) { states = append(states, page.state(), page.words()) })
}

// changesLeftSince is what this server took that the databases that came to the
// server that took over don't have.
func changesLeftSince(ctx context.Context, app core.App, asOf replicaLeftAsOf) (*administratorChangesLeft, error) {
	left := &administratorChangesLeft{Pages: []administratorChangedPage{}, Services: []administratorServiceChanges{}}
	first := int64(0)
	for _, at := range asOf.Databases {
		if at > 0 && (first == 0 || at < first) {
			first = at
		}
	}
	left.Since = time.UnixMilli(first).UTC().Format(time.RFC3339)
	if asOf.Databases[dataDatabaseFile] > 0 {
		since, held := asOf.changesBeyond(dataDatabaseFile)
		after := since.Format(takenPageLayout)
		if err := pagesTakenSince(ctx, app.DB(), since, false, func(page takenPage) {
			if (page.Written <= after || held[page.state()]) && (page.WordsAt <= after || held[page.words()]) {
				return
			}
			if len(left.Pages) == replicaLeftPagesNamed {
				left.MorePages++
				return
			}
			left.Pages = append(left.Pages, administratorChangedPage{ID: page.ID, Title: page.Title})
		}); err != nil {
			return nil, err
		}
		comments, err := commentsTakenSince(ctx, app.DB(), since)
		if err != nil {
			return nil, err
		}
		left.Comments = countOther(comments, held)
	}
	for _, service := range servicesOn() {
		if service.ChangedSince == nil {
			continue
		}
		for database, at := range asOf.Databases {
			if at <= 0 || replicaDatabaseService(database) != service.Name {
				continue
			}
			since, held := asOf.changesBeyond(database)
			if err := datafiles.OpenAt(app.DataDir(), datafiles.File{Name: database}, func(data *sql.DB) error {
				states, err := service.ChangedSince(ctx, data, since)
				if count := countOther(states, held); err == nil && count > 0 {
					left.Services = append(left.Services, administratorServiceChanges{Service: service.Name, Count: count})
				}
				return err
			}); err != nil {
				return nil, err
			}
		}
	}
	return left, nil
}

func countOther(states []string, held map[string]bool) int {
	count := 0
	for _, state := range states {
		if !held[state] {
			count++
		}
	}
	return count
}
