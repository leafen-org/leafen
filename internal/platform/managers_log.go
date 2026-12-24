package platform

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/account"
)

// The log of an app's management: who passed it on to whom, who took it back,
// and what the server's administrators did with it meanwhile that touches
// whoever manages it. Both sides read it. A line has the names of those it is
// about as they were then, so it says who long after an account is gone.

// What a line says was done.
const (
	didHand     = "handed"   // an administrator passed it on to people
	didChange   = "changed"  // an administrator changed who of them manage it
	didTake     = "taken"    // an administrator took it back
	didPass     = "passed"   // a manager passed their part to someone
	didLeave    = "left"     // a manager left it to those who manage it with them
	didReturn   = "returned" // its last manager gave it back to the administrators
	didGone     = "gone"     // a manager's account was deleted
	didNobody   = "nobody"   // no one who manages it can log in any more
	didSomebody = "somebody" // someone who manages it can again

	didVersion  = "version"  // another version was installed over it
	didLink     = "linked"   // it was let use another app, or another app it
	didUnlink   = "unlinked" // and cut off from it
	didAudience = "audience" // who may use it was changed
	didRemove   = "removed"  // it was removed, its data kept
	didEmpty    = "emptied"  // what it kept was deleted
	didRestore  = "restored" // its data, or its files, went back to a backup
	didRoom     = "room"     // a room of it went back to one of its copies
	didAddress  = "address"  // an address it reaches was changed
)

// managedNote is what a line says beside who did what, and when.
type managedNote struct {
	// By is the name of who did it, "" for the server itself.
	By     string          `json:"by,omitempty"`
	People []managedPerson `json:"people,omitempty"`
	// Version is the version installed, App the other app a line is about by its names, Backup the moment a backup was of.
	Version string            `json:"version,omitempty"`
	App     map[string]string `json:"app,omitempty"`
	Backup  string            `json:"backup,omitempty"`
	// Ended are those who managed it before the line and don't since.
	Ended []managedPerson `json:"ended,omitempty"`
	// Kept says that some of the app's files outlast its data, deleted: a
	// matter's hold or a retention rule keeps them.
	Kept bool `json:"kept,omitempty"`
	// Dropped says that what was given for the address before, a secret or an account, went with it.
	Dropped bool `json:"dropped,omitempty"`
	// Managers says of a restore whose word on who manages the app holds
	// since: as it was right before, the backup's, or no one's (managers_stay.go).
	Managers string `json:"managers,omitempty"`
	// Untold is a restore's line no one was told of yet (tellRestoredManaged).
	Untold bool `json:"untold,omitempty"`
}

// managedPerson is someone a line is about.
type managedPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// goesBy is what an account goes by in the log and to whoever manages an app
// with it: its name, its address only without one.
func goesBy(who account.Account) string { return cmp.Or(oneLine(who.Name), who.Email) }

// notedPeople are people by the names they go by now, for a line.
func (service *Service) notedPeople(ctx context.Context, people []string) []managedPerson {
	// dropped read: the names only; unread, the line has the ids
	found, _ := service.accountsNamed(ctx, people)
	noted := []managedPerson{}
	for _, person := range people {
		noted = append(noted, managedPerson{ID: person, Name: goesBy(found[person])})
	}
	return noted
}

// writeManaged adds a line to an app's log and answers its number.
func writeManaged(ctx context.Context, db executor, appID, did, by string, about managedNote) (int64, error) {
	raw, _ := json.Marshal(about)
	kept, err := db.ExecContext(ctx, `INSERT INTO app_management_log (app_id, did, about, user_id, at) VALUES (?, ?, ?, ?, ?)`,
		appID, did, string(raw), by, stamp(appNow()))
	if err != nil {
		return 0, err
	}
	return kept.LastInsertId()
}

// didWithHanded writes down what was done with an app that was passed on, and
// tells whoever manages it; nothing for an app that is the administrators'. by
// is who did it, "" for the server itself.
func (service *Service) didWithHanded(ctx context.Context, app managedApp, did, by string, about managedNote) {
	ctx = context.WithoutCancel(ctx)
	people, handed, err := service.managersOf(ctx, app.id)
	if err != nil || !handed {
		return
	}
	if named := service.notedPeople(ctx, []string{by}); by != "" && len(named) == 1 {
		about.By = named[0].Name
	}
	line, err := writeManaged(ctx, service.records(), app.id, did, by, about)
	if err != nil {
		panicLog.Error("leafen app's management: what was done with an app passed on wasn't written down", "service", Name, "app", app.id, "did", did, "error", err)
		return
	}
	service.tellManagers(ctx, app, manageTold[did], line, by, people, about)
}

// managedLine is a line of the log as both sides read it.
type managedLine struct {
	ID int64  `json:"id"`
	At string `json:"at"`
	// Did is what was done; By who did it, "" for the server itself.
	Did     string   `json:"did"`
	By      string   `json:"by,omitempty"`
	People  []string `json:"people,omitempty"`
	Version string   `json:"version,omitempty"`
	App     string   `json:"app,omitempty"`
	Backup  string   `json:"backup,omitempty"`
	Dropped bool     `json:"dropped,omitempty"`
	// Managers is a restore's: "stayed", "backup" or "unknown".
	Managers string `json:"managers,omitempty"`
}

// managedWindow is how many lines one read of the log answers.
const managedWindow = 50

// managedLog is a window of an app's log, the latest first: those before a
// line, or from the latest for 0; more says there are others before them.
// People go by their names now, one whose account is gone by the name they had.
func (service *Service) managedLog(ctx context.Context, appID, language string, before int64) (lines []managedLine, more bool, err error) {
	if before <= 0 {
		before = 1 << 62
	}
	rows, err := service.records().QueryContext(ctx, `SELECT id, did, about, user_id, at FROM app_management_log WHERE app_id = ? AND id < ? ORDER BY id DESC LIMIT ?`,
		appID, before, managedWindow+1)
	if err != nil {
		return nil, false, err
	}
	type kept struct {
		managedLine
		note managedNote
		who  string
	}
	all, people := []kept{}, []string{}
	for rows.Next() {
		one, about := kept{}, ""
		if err := rows.Scan(&one.ID, &one.Did, &about, &one.who, &one.At); err != nil {
			return nil, false, errors.Join(err, rows.Close())
		}
		// dropped read: a note that doesn't read says who did what, and when, alone
		_ = json.Unmarshal([]byte(about), &one.note)
		all = append(all, one)
		people = append(people, one.who)
		for _, each := range one.note.People {
			people = append(people, each.ID)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, false, err
	}
	people = slices.DeleteFunc(slices.Compact(slices.Sorted(slices.Values(people))), func(person string) bool { return person == "" })
	now, err := service.accountsNamed(ctx, people)
	if err != nil {
		return nil, false, err
	}
	named := func(id, then string) string {
		if each, there := now[id]; there {
			return goesBy(each)
		}
		return then
	}
	more = len(all) > managedWindow
	lines = []managedLine{}
	for _, one := range all[:min(len(all), managedWindow)] {
		line := one.managedLine
		line.Version, line.Backup, line.Dropped, line.Managers = one.note.Version, one.note.Backup, one.note.Dropped, one.note.Managers
		if one.who != "" {
			line.By = named(one.who, one.note.By)
		}
		if len(one.note.App) > 0 {
			line.App = nameIn(one.note.App, language)
		}
		for _, each := range one.note.People {
			line.People = append(line.People, named(each.ID, each.Name))
		}
		lines = append(lines, line)
	}
	return lines, more, nil
}

// readsManaged says how far a person reads an app's log: all of it (0) as one
// of the server's administrators or whoever manages the app, and as one who
// managed it before as far as the line their part ended with, -1 for nothing.
func (service *Service) readsManaged(ctx context.Context, appID, userID string) (upTo int64, err error) {
	if service.administers(ctx, userID) || service.managesHanded(ctx, appID, userID) {
		return 0, nil
	}
	err = service.records().QueryRowContext(ctx, `SELECT COALESCE(MAX(id), -1) FROM app_management_log WHERE app_id = ? AND (user_id = ? AND did IN (?, ?, ?)
		OR EXISTS (SELECT 1 FROM json_each(about, '$.ended') WHERE value ->> 'id' = ?))`, appID, userID, didPass, didLeave, didReturn, userID).Scan(&upTo)
	return upTo, err
}

// readManaged answers a window of an app's log, to the server's administrators
// and to whoever manages the app, or did: GET api/managed/log?app=app:<slug>&before=<id>.
func (service *Service) readManaged(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	ctx, query := request.Context(), request.URL.Query()
	app, found, err := service.managedNamed(ctx, query.Get("app"))
	upTo := int64(-1)
	if found && err == nil {
		upTo, err = service.readsManaged(ctx, app.id, identity.UserID)
	}
	switch {
	case err != nil:
		refuse(response, http.StatusInternalServerError, "managers_unread", "The log couldn't be read.")
		return
	case upTo < 0 && !(service.administers(ctx, identity.UserID) && !found):
		refuseAs(response, &account.AppRefusal{Status: http.StatusForbidden, Body: refusalBody("not_administrator", "Only whoever manages the app does this.")})
		return
	case !found:
		refuse(response, http.StatusNotFound, "app_not_found", "No such app.")
		return
	}
	before := int64(0)
	if from := query.Get("before"); from != "" {
		if before, err = strconv.ParseInt(from, 10, 64); err != nil || before <= 0 {
			refuse(response, http.StatusBadRequest, "before_invalid", "before is the next of the window before.")
			return
		}
	}
	if upTo > 0 && (before == 0 || before > upTo) {
		before = upTo + 1
	}
	lines, more, err := service.managedLog(ctx, app.id, service.language(ctx, identity.UserID), before)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "managers_unread", "The log couldn't be read.")
		return
	}
	body := map[string]any{"lines": lines}
	if more {
		body["next"] = lines[len(lines)-1].ID
	}
	answer(response, body)
}
