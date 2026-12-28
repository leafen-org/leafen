package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/account"
)

// A platform app hears that rows of a database its person named changed
// (account.AppTables.Follow), wherever in the pages the database is. It goes
// two steps through the queue of the changes in the apps' own places
// (platform_app_table_events.go):
//
//   - the change itself leaves, in its own transaction, one event a database
//     for each app that follows it, which gathers the rows changed for a few
//     seconds: a save costs the same however many people follow;
//   - at that event's turn each of the app's people who follows the database
//     and sees one of those rows gets an event of their own, one a minute at
//     most, and the app is run for them. It names the database alone.
//
// Whether the app still reads the database as that person is asked as it runs
// for them (platformAppReads), and what the app changed itself is left out.

const (
	// The events' topics: a database's rows changed, and a person to be told.
	platformAppRowsTopic   = "rows:"
	platformAppFollowTopic = "follow:"
	// platformAppFollowGather is how long a database's changes gather, and
	// platformAppFollowRest how long a person told of one hears no more of it.
	platformAppFollowGather = 5 * time.Second
	platformAppFollowRest   = time.Minute
	// platformAppFollowRows bounds the rows one event remembers, by which who
	// sees none of them isn't told.
	platformAppFollowRows = 200
)

// platformAppFollows are the databases each app follows, by its id and their
// data source, and when each person was last told of one.
var platformAppFollows = struct {
	sync.RWMutex
	byApp map[string]map[string][]account.AppFollow
	told  map[string]time.Time
}{byApp: map[string]map[string][]account.AppFollow{}, told: map[string]time.Time{}}

// platformAppFollowed is what an event of the two steps holds: the rows
// changed, each with the properties whose values were, none for one added or
// taken out; or the person told and the data source.
type platformAppFollowed struct {
	Rows   map[string][]string `json:"rows,omitempty"`
	Person string              `json:"person,omitempty"`
	Source string              `json:"source,omitempty"`
}

func platformAppFollowTopicOf(follow account.AppFollow) string {
	return platformAppFollowTopic + follow.Person + ":" + follow.Source
}

// followPlatformApp has an app follow these databases, in place of those it
// followed, and drops what waits for someone who follows one no more.
func followPlatformApp(ctx context.Context, app core.App, appID string, follows []account.AppFollow) error {
	if _, named := platformAppInstallID(appID); !named {
		return errors.New("name the app")
	}
	bySource, topics := map[string][]account.AppFollow{}, []string{}
	for _, follow := range follows {
		bySource[follow.Source] = append(bySource[follow.Source], follow)
		topics = append(topics, follow.Rule+" "+platformAppFollowTopicOf(follow))
	}
	platformAppFollows.Lock()
	if platformAppFollows.byApp[appID] = bySource; len(bySource) == 0 {
		delete(platformAppFollows.byApp, appID)
	}
	platformAppFollows.Unlock()
	standing, err := json.Marshal(topics)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`DELETE FROM {{leafen_platform_app_events}} WHERE [[app_id]] = {:app} AND [[status]] = 'waiting'
		AND [[topic]] LIKE 'follow:%' AND [[rule]] || ' ' || [[topic]] NOT IN (SELECT [[value]] FROM json_each({:standing}))`).
		Bind(dbx.Params{"app": appID, "standing": string(standing)}).WithContext(ctx).Execute()
	return err
}

// platformAppFollowsOf are an app's follows of a data source by one rule.
func platformAppFollowsOf(appID, source, rule string) []account.AppFollow {
	platformAppFollows.RLock()
	defer platformAppFollows.RUnlock()
	return slices.DeleteFunc(slices.Clone(platformAppFollows.byApp[appID][source]), func(follow account.AppFollow) bool { return follow.Rule != rule })
}

// platformAppsFollowing are the rules by which apps watching now follow a data source.
func platformAppsFollowing(source string) map[string][]string {
	following := map[string][]string{}
	platformAppFollows.RLock()
	for appID, bySource := range platformAppFollows.byApp {
		for _, follow := range bySource[source] {
			if !slices.Contains(following[appID], follow.Rule) {
				following[appID] = append(following[appID], follow.Rule)
			}
		}
	}
	platformAppFollows.RUnlock()
	maps.DeleteFunc(following, func(appID string, _ []string) bool { return platformAppWatchOf(appID) == nil })
	return following
}

// noteFollowedRows tells the apps that follow a data source, in the
// transaction that changes them, which of its rows changed: each with the
// properties whose values did, none for one added or taken out. One that
// can't be kept is logged and the change goes on, as with every event of an
// app's.
func noteFollowedRows(app core.App, source string, rows map[string][]string) {
	if source == "" || len(rows) == 0 || transactionKeptFromApps(app) {
		return
	}
	following := platformAppsFollowing(source)
	if len(following) == 0 {
		return
	}
	by, err := platformAppChanging(app)
	if err != nil {
		app.Logger().Warn("leafen platform app follow not queued", "source", source, "error", err)
		return
	}
	for appID, rules := range following {
		if appID == by {
			continue
		}
		for _, rule := range rules {
			if err := queueFollowedRows(app, appID, rule, source, rows); err != nil {
				app.Logger().Warn("leafen platform app follow not queued", "app", appID, "source", source, "error", err)
			}
		}
	}
}

type platformAppChangingKey string

// platformAppChanging is the platform's app whose call the transaction writes
// for, as anyone or as itself; "" for any other change.
func platformAppChanging(app core.App) (string, error) {
	connection := pageHistoryConnectionOf(app)
	id, called := strings.CutPrefix(connection.ID, "mcp:")
	if !called || !connection.App {
		return "", nil
	}
	return writeLookup(app, platformAppChangingKey(id), func() (string, error) {
		by := ""
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[app_install_id]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": id}), &by); err != nil {
			return "", err
		}
		if appID, itself := platformAppOfInstall(by); itself {
			return appID, nil
		}
		return by, nil
	})
}

// queueFollowedRows adds rows to the event of a data source's changes that
// gathers for an app, or begins it.
func queueFollowedRows(app core.App, appID, rule, source string, rows map[string][]string) error {
	var id, held string
	waits, err := queryRow(app.DB().NewQuery(`SELECT [[id]], [[change]] FROM {{leafen_platform_app_events}} WHERE [[app_id]] = {:app}
		AND [[rule]] = {:rule} AND [[topic]] = {:topic} AND [[status]] = 'waiting' LIMIT 1`).
		Bind(dbx.Params{"app": appID, "rule": rule, "topic": platformAppRowsTopic + source}), &id, &held)
	if err != nil {
		return err
	}
	changed := platformAppFollowed{}
	if waits {
		_ = json.Unmarshal([]byte(held), &changed)
	}
	if !changed.take(rows) {
		return nil
	}
	if !waits {
		return insertFollowEvent(app, appID, rule, platformAppRowsTopic+source, changed, time.Now().Add(platformAppFollowGather))
	}
	encoded, err := json.Marshal(changed)
	if err == nil {
		_, err = app.DB().Update(platformAppEventsTable, dbx.Params{"change": string(encoded)}, dbx.HashExp{"id": id}).Execute()
	}
	return err
}

// take adds rows changed to those remembered, and says whether it learned
// anything: a row that came or went stands for any of its values.
func (changed *platformAppFollowed) take(rows map[string][]string) bool {
	if changed.Rows == nil {
		changed.Rows = map[string][]string{}
	}
	learned := false
	for _, id := range slices.Sorted(maps.Keys(rows)) {
		held, known := changed.Rows[id]
		switch {
		case !known && len(changed.Rows) >= platformAppFollowRows, known && len(held) == 0:
			continue
		case !known || len(rows[id]) == 0:
			changed.Rows[id], learned = rows[id], true
			continue
		}
		for _, propertyID := range rows[id] {
			if !slices.Contains(held, propertyID) {
				held, learned = append(held, propertyID), true
			}
		}
		changed.Rows[id] = held
	}
	return learned
}

func insertFollowEvent(app core.App, appID, rule, topic string, holds platformAppFollowed, turn time.Time) error {
	encoded, err := json.Marshal(holds)
	if err != nil {
		return err
	}
	_, err = app.DB().Insert(platformAppEventsTable, dbx.Params{
		"id": security.RandomString(20), "app_id": appID, "rule": rule, "topic": topic, "organization_id": "",
		"change": string(encoded), "status": "waiting", "next_attempt_at": turn.UnixMilli(), "received_at": time.Now().UnixMilli(),
	}).Execute()
	return err
}

// handPlatformAppEvent hands a watching app an event whose turn has come: a
// change in its places, a person to be told that a database they follow
// changed, or, of a database whose changes gathered, each person to be told.
func handPlatformAppEvent(ctx context.Context, app core.App, watch *platformAppWatch, row platformAppEventRow) error {
	event := account.AppEvent{Rule: row.Rule, OrganizationID: row.Organization, Change: json.RawMessage(row.Change),
		At: time.UnixMilli(row.ReceivedAt), Last: row.Attempts+1 >= platformAppEventTries}
	source, gathered := strings.CutPrefix(row.Topic, platformAppRowsTopic)
	if !gathered && !strings.HasPrefix(row.Topic, platformAppFollowTopic) {
		return watch.deliver(ctx, event)
	}
	holds := platformAppFollowed{}
	if err := json.Unmarshal([]byte(row.Change), &holds); err != nil {
		return nil
	}
	if gathered {
		return tellPlatformAppFollowers(ctx, app, row, source, holds.Rows)
	}
	follow := account.AppFollow{Rule: row.Rule, Person: holds.Person, Source: holds.Source}
	if !slices.Contains(platformAppFollowsOf(row.AppID, follow.Source, follow.Rule), follow) {
		return nil
	}
	platformAppFollows.Lock()
	platformAppFollows.told[row.AppID+" "+row.Rule+" "+row.Topic] = time.Now()
	platformAppFollows.Unlock()
	event.Change, event.Person, event.Source = nil, follow.Person, follow.Source
	return watch.deliver(ctx, event)
}

// tellPlatformAppFollowers has an app run for each of its people who follows
// a data source and sees one of the rows that changed, unless they wait to be
// told of it already.
func tellPlatformAppFollowers(ctx context.Context, app core.App, row platformAppEventRow, source string, rows map[string][]string) error {
	platformAppFollows.Lock()
	maps.DeleteFunc(platformAppFollows.told, func(_ string, at time.Time) bool { return time.Since(at) > platformAppFollowRest })
	told := maps.Clone(platformAppFollows.told)
	platformAppFollows.Unlock()
	failures := []error{}
	for _, follow := range platformAppFollowsOf(row.AppID, source, row.Rule) {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := func() error {
			topic := platformAppFollowTopicOf(follow)
			var waiting int
			if _, err := queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_platform_app_events}} WHERE [[app_id]] = {:app}
				AND [[rule]] = {:rule} AND [[topic]] = {:topic} AND [[status]] = 'waiting'`).
				Bind(dbx.Params{"app": row.AppID, "rule": row.Rule, "topic": topic}), &waiting); err != nil || waiting > 0 {
				return err
			}
			if sees, err := seesFollowedRows(app, follow.Person, source, rows); err != nil || !sees {
				return err
			}
			turn := time.Now()
			if last, was := told[row.AppID+" "+row.Rule+" "+topic]; was {
				turn = last.Add(platformAppFollowRest)
			}
			return insertFollowEvent(app, row.AppID, row.Rule, topic, platformAppFollowed{Person: follow.Person, Source: source}, turn)
		}()
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// seesFollowedRows says whether someone who reads a database sees one of the
// changes made to its rows: a row of it that isn't kept from them, by a value
// they see where only values changed. A row that left the database is one they
// saw there, but for one shared apart from it.
func seesFollowedRows(app core.App, userID, source string, rows map[string][]string) (bool, error) {
	hidden, err := databaseQueryHiddenRows(app, userID, source)
	if err != nil {
		return false, err
	}
	ids, err := json.Marshal(slices.Sorted(maps.Keys(rows)))
	if err != nil {
		return false, err
	}
	apart := []string{}
	if err := app.DB().NewQuery(`SELECT [[unlink]].[[page_id]] FROM {{leafen_page_share_unlinks}} [[unlink]]
		WHERE [[unlink]].[[page_id]] IN (SELECT [[value]] FROM json_each({:rows})) AND NOT EXISTS (
			SELECT 1 FROM {{leafen_database_rows}} [[row]] WHERE [[row]].[[id]] = [[unlink]].[[page_id]] AND [[row]].[[data_source_id]] = {:source})`).
		Bind(dbx.Params{"rows": string(ids), "source": source}).Column(&apart); err != nil {
		return false, err
	}
	kept := map[string]bool{}
	for _, id := range append(hidden, apart...) {
		kept[id] = true
	}
	sight := newDatabaseValueSight(app, userID)
	for id, properties := range rows {
		if kept[id] {
			continue
		}
		if len(properties) == 0 {
			return true, nil
		}
		for _, propertyID := range properties {
			if shown, err := sight.shows(id, propertyID); err != nil || shown {
				return shown, err
			}
		}
	}
	return false, nil
}

// platformAppReads says whether an app reads a data source's database as a
// person now: the same call the app itself would make as them
// (callForPersonApp), or in the app's own place there (callAsPlatformApp),
// which their connection, their organization's key policy and the database's
// own access all answer; and no organization that turned the app off.
func platformAppReads(ctx context.Context, app core.App, appID, userID, source string) (bool, error) {
	installID, named := platformAppInstallID(appID)
	if !named || userID == "" || source == "" {
		return false, nil
	}
	var pageID, workspaceID, ownerApp string
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[source]].[[page_id]], [[source]].[[workspace_id]], [[workspace]].[[app_install_id]]
		FROM {{leafen_data_sources}} [[source]] JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[source]].[[workspace_id]]
		WHERE [[source]].[[id]] = {:source}`).Bind(dbx.Params{"source": source}).WithContext(ctx), &pageID, &workspaceID, &ownerApp); err != nil || !found {
		return false, err
	}
	organizationID, err := workspaceOrganizationOf(app, workspaceID)
	if err != nil {
		return false, err
	}
	if organizationID != "" {
		if off, err := platformAppOff(ctx, app, appID, organizationID); err != nil || off {
			return false, err
		}
	}
	body, err := json.Marshal(map[string]any{"dataSourceId": source, "limit": 1})
	if err != nil {
		return false, err
	}
	target, header := apiRoot+"/pages/"+url.PathEscape(pageID)+"/database-query", http.Header{"Content-Type": {"application/json"}}
	answer := account.AppAnswer{}
	if ownerApp == installID {
		answer, err = callAsPlatformApp(ctx, app, appID, organizationID, account.AppRequest{Method: http.MethodPost, Target: target, Header: header,
			Body: body, Person: userID})
	} else {
		answer, err = callForPersonApp(ctx, app, account.AppCall{App: account.App{ID: appID}, Person: account.Identity{UserID: userID},
			Method: http.MethodPost, Target: target, Header: header, Body: body})
	}
	switch {
	case errors.Is(err, account.ErrAppNotAllowed), errors.Is(err, account.ErrAppNoWay), errors.Is(err, account.ErrAppNoSpace), errors.Is(err, account.ErrAppNoService):
		return false, nil
	case err != nil:
		return false, err
	case answer.Status >= http.StatusInternalServerError || answer.Status == http.StatusTooManyRequests:
		return false, fmt.Errorf("the database couldn't be asked now (%d)", answer.Status)
	}
	return answer.Status == http.StatusOK, nil
}
