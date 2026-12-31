package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// Tables and events (docs/platform-apps.md "Tables and events"), as a page
// plugin's data and events: an app has a place of its own in each
// organization of the pages it is used in — a workspace its own account
// owns, with the tables the manifest declares, and the organization's
// people who use the app as its members, a locked table theirs to read, a
// hidden one the app's alone. The pages keep that place
// (account.AppTables); the platform says when to make it and what the app
// asks of it:
//
//   - a place is made only in an organization the run's person is one of the
//     own people of, as they use the app — never by an organization's id
//     alone — and a run with no person (a schedule, a webhook, an event)
//     reaches only a place made already;
//   - the worker reads and writes there as the app's account with
//     leafen_call {"as": "app", "organization", …}, nowhere else, and in a
//     person's own tables (perPerson) only as that person, in a run for
//     them, with "person": true — what asks them first waits for their yes
//     as their other requests do;
//   - the changes its events ask for come to the event's action, run as
//     the app itself, and those of the databases its people have it follow
//     (perPerson), as each of them (follows.go);
//   - an organization that turned the app off in its pages gets no place
//     and sends no event (place and deliver, the one door of each);
//   - who may use the app is kept in its places hourly and as it changes,
//     the app removed takes everyone out, and its data emptied ends its
//     places for good.

const (
	// tablesPrefix holds the tables' setup files: an app folder's data/
	// holds the SQL steps of its own file (leafen app build).
	tablesPrefix = "tables/"
	maxTables    = 16
	maxEvents    = 16
	placeWait    = 30 * time.Second
	membersTick  = time.Hour
	// placedAgain is how long a person's opening the app again makes its places again.
	placedAgain = 10 * time.Minute
)

// tablePart is a table the app keeps in each organization, as a page
// plugin's data entry: its key, its setup file under tables/ — Leafen's
// creation calls, one keyed Key making the table — and whether its people
// may only read it (locked) or not see it (hidden) — or that each person
// who lets the app use the pages keeps one of their own (perPerson).
type tablePart struct {
	Key       string `json:"key"`
	File      string `json:"file"`
	Locked    bool   `json:"locked,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
	PerPerson bool   `json:"perPerson,omitempty"`
}

// eventPart is a change the app hears of in its places, run by an action
// of its: the change's types, and for a table's rows (dataSource, its key)
// the properties changed and the values that hold. With PerPerson it is a
// change to the rows of a database someone's run named instead, wherever in
// the pages it is, run as them (follows.go).
type eventPart struct {
	Key        string           `json:"key"`
	Types      []string         `json:"types"`
	Action     string           `json:"action"`
	DataSource string           `json:"dataSource,omitempty"`
	Properties []string         `json:"properties,omitempty"`
	Where      []eventCondition `json:"where,omitempty"`
	PerPerson  bool             `json:"perPerson,omitempty"`
}

type eventCondition struct {
	Property  string  `json:"property"`
	Equals    *string `json:"equals,omitempty"`
	NotEquals *string `json:"notEquals,omitempty"`
	Empty     *bool   `json:"empty,omitempty"`
}

func (manifest Manifest) checkTables(files map[string][]byte) error {
	if len(manifest.Tables) > maxTables || len(manifest.Events) > maxEvents {
		return fmt.Errorf("tables and events may each list at most %d", maxTables)
	}
	keys := map[string]bool{}
	for _, table := range manifest.Tables {
		if !seatKeyPattern.MatchString(table.Key) || keys[table.Key] {
			return fmt.Errorf("tables key %q is invalid or repeated", table.Key)
		}
		keys[table.Key] = true
		if !strings.HasPrefix(table.File, tablesPrefix) || !json.Valid(files[table.File]) {
			return fmt.Errorf("tables %s must name its setup file, JSON under tables/ in the package", table.Key)
		}
		if !makesTable(files[table.File], table.Key) {
			return fmt.Errorf(`tables %s: its setup file %s holds {"steps": […]}, one of them {"key": %q, "tool": "create-database", "args": {…}} making it`,
				table.Key, table.File, table.Key)
		}
		if table.PerPerson && (table.Locked || table.Hidden) {
			return fmt.Errorf("tables %s: a table each person keeps (perPerson) is theirs to edit, neither locked nor hidden", table.Key)
		}
	}
	events := map[string]bool{}
	for _, event := range manifest.Events {
		if !seatKeyPattern.MatchString(event.Key) || events[event.Key] {
			return fmt.Errorf("events key %q is invalid or repeated", event.Key)
		}
		events[event.Key] = true
		if !slices.Contains(manifest.Actions, event.Action) {
			return fmt.Errorf("events %s must name one of the app's actions", event.Key)
		}
		if event.DataSource != "" && !keys[event.DataSource] {
			return fmt.Errorf("events %s dataSource must be one of the app's tables", event.Key)
		}
		if !event.PerPerson {
			continue
		}
		if len(event.Types)+len(event.Properties)+len(event.Where) > 0 || event.DataSource != "" {
			return fmt.Errorf("events %s: one with perPerson is a change to the rows of the databases its people's runs name (leafen_follow), and takes no types, dataSource, properties or where",
				event.Key)
		}
		if manifest.Uses.Services[account.AppPages] == "" {
			return fmt.Errorf(`events %s: one with perPerson is of what the app reads of the pages as its people: ask for "uses": {"pages": "read"}`, event.Key)
		}
	}
	return nil
}

// makesTable says a setup file has a step keyed as the table that makes it;
// the pages check the rest as they take the file (tablesFit).
func makesTable(file []byte, key string) bool {
	type step struct {
		Key  string          `json:"key"`
		Tool string          `json:"tool"`
		Args json.RawMessage `json:"args"`
	}
	setup := struct {
		Steps []step `json:"steps"`
	}{}
	if json.Unmarshal(file, &setup) != nil {
		return false
	}
	return slices.ContainsFunc(setup.Steps, func(each step) bool {
		return each.Key == key && each.Tool == "create-database" && len(each.Args) > 2
	})
}

// keepsPlaces says the app has a place in organizations: it declares tables,
// or events there. Those of its people's own databases (perPerson) need none.
func (manifest Manifest) keepsPlaces() bool {
	return len(manifest.Tables) > 0 || slices.ContainsFunc(manifest.Events, func(each eventPart) bool { return !each.PerPerson })
}

// appTables are the app's tables as the pages take them, their setup files read from the package.
func (manifest Manifest) appTables(files func(name string) []byte) []account.AppTable {
	tables := []account.AppTable{}
	for _, table := range manifest.Tables {
		tables = append(tables, account.AppTable{Key: table.Key, Template: files(table.File), Locked: table.Locked, Hidden: table.Hidden,
			PerPerson: table.PerPerson})
	}
	return tables
}

// eventRules are the app's events as the pages hear them.
func (manifest Manifest) eventRules() []account.AppEventRule {
	rules := []account.AppEventRule{}
	for _, event := range manifest.Events {
		rule := account.AppEventRule{Key: event.Key, Types: event.Types, Table: event.DataSource, Properties: event.Properties,
			PerPerson: event.PerPerson}
		for _, where := range event.Where {
			rule.Where = append(rule.Where, account.AppEventCondition(where))
		}
		rules = append(rules, rule)
	}
	return rules
}

// tablesFit holds a package's tables and events to the pages' own rules,
// before it is installed.
func (service *Service) tablesFit(pack Package) error {
	follows := slices.ContainsFunc(pack.Manifest.Events, func(each eventPart) bool { return each.PerPerson })
	if follows && (service.checks.AppTables.Follow == nil || service.checks.AppTables.Reads == nil) {
		return errors.New("this server tells apps of no changes to databases")
	}
	if !pack.Manifest.keepsPlaces() && !follows {
		return nil
	}
	if service.checks.AppTables.Problems == nil || service.checks.AppTables.Ensure == nil {
		return errors.New("this server keeps no tables for apps")
	}
	tables := pack.Manifest.appTables(func(name string) []byte { return pack.Files[name] })
	if problems := service.checks.AppTables.Problems(tables, pack.Manifest.eventRules()); len(problems) > 0 {
		return fmt.Errorf("the app's tables and events: %s", strings.Join(problems, "; "))
	}
	return nil
}

// tablesOf are an installed app's tables with their setup files.
func (service *Service) tablesOf(ctx context.Context, app *installed) []account.AppTable {
	return app.manifest.appTables(func(name string) []byte {
		data, _, _ := service.file(ctx, app.manifest.Slug, name)
		return data
	})
}

var (
	errOrganizationOff = errors.New("this organization turned the app off in its pages")
	errNotOrganization = errors.New("the person isn't one of this organization's own people")
	errNoPlace         = errors.New(`the app has no place in this organization yet: one of its people opens the app there first`)
)

// organizationsOf are the organizations an app has a place in for a person, those that turned it off left out.
func (service *Service) organizationsOf(ctx context.Context, app *installed, userID string) ([]account.AppOrganization, error) {
	if !app.manifest.keepsPlaces() || userID == "" || service.checks.AppTables.Organizations == nil {
		return nil, nil
	}
	all, err := service.checks.AppTables.Organizations(ctx, actorID(app.manifest.ID), userID)
	return slices.DeleteFunc(all, func(each account.AppOrganization) bool { return each.Off }), err
}

// place makes, or brings up to its tables, the app's place in an
// organization for a person who uses it there, and lets them in — the one
// door a place is made by: never in an organization that turned the app off,
// nor in one the person isn't one of the own people of.
func (service *Service) place(ctx context.Context, app *installed, userID, organizationID string) (account.AppSpace, error) {
	tables := service.checks.AppTables
	if tables.Ensure == nil || tables.Organizations == nil {
		return account.AppSpace{}, errors.New("this server keeps no tables for apps")
	}
	all, err := tables.Organizations(ctx, actorID(app.manifest.ID), userID)
	if err != nil {
		return account.AppSpace{}, err
	}
	index := slices.IndexFunc(all, func(each account.AppOrganization) bool { return each.ID == organizationID })
	switch {
	case index < 0:
		return account.AppSpace{}, errNotOrganization
	case all[index].Off:
		return account.AppSpace{}, errOrganizationOff
	}
	return tables.Ensure(ctx, account.AppRef{ID: actorID(app.manifest.ID), Name: app.manifest.Name}, organizationID, service.tablesOf(ctx, app),
		[]string{userID})
}

// offIn says an organization turned the app off.
func (service *Service) offIn(ctx context.Context, app *installed, organizationID string) (bool, error) {
	if service.checks.AppTables.Off == nil {
		return true, nil
	}
	return service.checks.AppTables.Off(ctx, actorID(app.manifest.ID), organizationID)
}

// placeOnOpen makes the app's places for a person who opened it, in each of
// their organizations, behind their answer: they find its tables in their
// pages as its members.
func (service *Service) placeOnOpen(app *installed, userID string) {
	if !app.manifest.keepsPlaces() || service.checks.AppTables.Ensure == nil {
		return
	}
	key := app.manifest.ID + "\x00" + userID
	if last, held := service.placed.Load(key); held && time.Since(last.(time.Time)) < placedAgain {
		return
	}
	service.placed.Store(key, time.Now())
	ctx := service.openings.Now()
	ctx.Go("an app's places", func() {
		guarded("an app's places", func() {
			within, cancel := context.WithTimeout(ctx, placeWait)
			defer cancel()
			organizations, err := service.organizationsOf(within, app, userID)
			if err != nil {
				return
			}
			for _, organization := range organizations {
				_, _ = service.place(within, app, userID, organization.ID)
			}
		})
	})
}

// callAsApp is leafen_call {"as": "app", "organization", …}: the pages' API
// as the app's account in its place there. A run for a person makes the
// place first; one for no one reaches only a place made already.
func (service *Service) callAsApp(ctx context.Context, app *installed, person account.Identity, made *http.Request, organizationID string,
	request account.AppRequest) (account.AppAnswer, error) {
	tables := service.checks.AppTables
	for _, part := range []string{"tables", "events"} {
		// What the administrator keeps closed is told as such, the tables also where the app hears of changes in them.
		if shut := app.keptShut(part); shut != nil && (part == "tables" || !app.manifest.keepsPlaces()) {
			return account.AppAnswer{}, shut
		}
	}
	switch {
	case !app.manifest.keepsPlaces():
		return account.AppAnswer{}, errors.New(`leafen_call "as": "app" is for an app that declares tables or events`)
	case tables.Call == nil:
		return account.AppAnswer{}, errors.New("this server keeps no tables for apps")
	case organizationID == "":
		return account.AppAnswer{}, errors.New(`leafen_call "as": "app" names the organization, one of told.organizations`)
	}
	if person.UserID != "" && !strings.HasPrefix(person.UserID, "guest:") {
		if _, err := service.place(ctx, app, person.UserID, organizationID); err != nil {
			return account.AppAnswer{}, err
		}
	} else if off, err := service.offIn(ctx, app, organizationID); err != nil || off {
		return account.AppAnswer{}, errOrganizationOff
	}
	request.For = made
	answer, err := tables.Call(ctx, actorID(app.manifest.ID), organizationID, request)
	if errors.Is(err, account.ErrAppNoSpace) {
		return answer, errNoPlace
	}
	return answer, err
}

// watchTables has the pages hand an app the changes its events ask for while
// it runs, in place of what it heard before: as it is installed or updated,
// stopped or turned on again, and as the server starts. It goes by how the
// app stands as it looks, one look at a time, so calls that come together
// leave what it hears as the app stands last. A stopped app hears no change
// made meanwhile, and what waited for it waits on until it is on again.
func (service *Service) watchTables(slug string) {
	service.watching.Lock()
	defer service.watching.Unlock()
	app, held := service.app(slug)
	if !held {
		// Removed: what it heard ends with it (stopTables).
		return
	}
	appID := app.manifest.ID
	// First what it follows for its people, as its version names it: what waited is held to it as the app watches again.
	if err := service.keepFollows(context.Background(), app); err != nil {
		log.Printf("leafen: what the app %s follows in the pages couldn't be read, so it hears of no change to its people's databases: %v", slug, err)
	}
	if !app.runs() || len(app.manifest.Events) == 0 || service.checks.AppTables.Watch == nil {
		service.unwatch(appID)
		return
	}
	stop := service.checks.AppTables.Watch(actorID(appID), app.manifest.eventRules(), func(ctx context.Context, event account.AppEvent) error {
		return service.handed(ctx, slug, event)
	})
	service.tableWatches.Store(appID, stop)
}

// stopTables ends what an app removed hears of its places.
func (service *Service) stopTables(appID string) {
	service.watching.Lock()
	defer service.watching.Unlock()
	service.unwatch(appID)
}

// unwatch ends what an app hears, with service.watching held.
func (service *Service) unwatch(appID string) {
	if stop, held := service.tableWatches.LoadAndDelete(appID); held {
		stop.(func())()
	}
}

// deliver runs an event's action as the app itself — the one door of the
// changes the pages hand: an app no longer installed, or turned off in the
// organization, also as the event waited for its place, hears nothing. A
// change to a database it follows for someone runs it as them, while they let
// it and it reads the database as them (followsAs), and names the database
// alone. One
// the app, or the engine, was too busy for, whose app was stopped meanwhile,
// or whose organization couldn't be read, is the pages' to hand again:
// nothing ran.
func (service *Service) deliver(ctx context.Context, slug string, event account.AppEvent) error {
	app, held := service.app(slug)
	if !held {
		return nil
	}
	index := slices.IndexFunc(app.manifest.Events, func(each eventPart) bool {
		return each.Key == event.Rule && each.PerPerson == (event.Person != "")
	})
	if index < 0 {
		return nil
	}
	at := event.At.UTC().Format(time.RFC3339)
	told := map[string]any{"rule": event.Rule, "organization": event.OrganizationID, "change": event.Change, "at": at}
	person := account.Identity{}
	hears := func(ctx context.Context, app *installed) error {
		off, err := service.offIn(ctx, app, event.OrganizationID)
		switch {
		case err != nil:
			return fmt.Errorf("%w: %w", account.ErrAppNotRun, err)
		case off:
			return errOrganizationOff
		}
		return nil
	}
	if event.Person != "" {
		told = map[string]any{"rule": event.Rule, "dataSourceId": event.Source, "at": at}
		hears = func(ctx context.Context, app *installed) (err error) {
			person, err = service.followsAs(ctx, app, event)
			return err
		}
	}
	err := hears(ctx, app)
	if err == nil {
		_, err = service.perform(ctx, performance{app: app, person: person, action: app.manifest.Events[index].Action, by: byEvent,
			told: map[string]any{"event": told}, stands: hears, line: eventRun})
	}
	stopped := appPaused{}
	switch {
	case errors.Is(err, errOtherVersion):
		return service.deliver(ctx, slug, event)
	case errors.Is(err, errAppGone), errors.Is(err, errOrganizationOff), errors.Is(err, errPersonMayNot), errors.Is(err, errReadsNoMore):
		return nil
	case tooBusy(err), errors.As(err, &stopped):
		return fmt.Errorf("%w: %w", account.ErrAppNotRun, err)
	}
	return err
}

// keepMembers keeps each app's places to the people who may use it now.
func (service *Service) keepMembers(ctx context.Context, apps ...*installed) {
	if service.checks.AppTables.Members == nil {
		return
	}
	for _, app := range apps {
		if !app.manifest.keepsPlaces() {
			continue
		}
		_ = service.checks.AppTables.Members(ctx, actorID(app.manifest.ID), func(userID string) (bool, error) {
			return service.mayUse(ctx, app, userID), nil
		})
	}
}

// startTables has every installed app hear its events, and keeps their
// places' members hourly, while platform.db is open.
func (service *Service) startTables(ctx *datafiles.Opening) {
	for _, app := range service.installedApps() {
		service.watchTables(app.manifest.Slug)
	}
	ctx.Go("the apps' places", func() {
		service.guardedLoop("the apps' places", func() {
			ticks := time.NewTicker(membersTick)
			defer ticks.Stop()
			for !ctx.Over() {
				select {
				case <-ticks.C:
					if service.Answers(ctx) {
						service.keepMembers(ctx, service.installedApps()...)
					}
				case <-ctx.Stopping():
				}
			}
		})
	})
}
