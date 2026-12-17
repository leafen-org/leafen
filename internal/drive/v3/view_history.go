package v3

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/directory"
)

// The activity dashboard's numbers, as the original's editors show them of a
// file: who opened it and when last, how many did each day, and how its
// comments came. Those who may edit a file of the organization's see them,
// as far as the organization lets its people see views. A person keeps their
// own views out, of one file or of all: none is kept while they do, and
// those kept before show again once they don't. It isn't the log (log.go),
// which keeps every view for the administrators whatever is hidden here.

const viewHistory = "drive_and_docs.view_history"

// hourLayout is an hour, as views are kept: the first of a day in any time
// zone is found among them.
const hourLayout = "2006-01-02T15"

// viewsShow says whether the organization lets the views of those a setting is
// for show.
func viewsShow(values directory.Values) bool { return values.Word("viewHistory") == "ON" }

// viewed keeps that someone opened a file, unless they keep it out or the
// organization keeps no views of its people.
func (api *API) viewed(ctx context.Context, q querier, one happening) error {
	if one.event != eventView || one.caller != directory.CallerUser || one.actorID == "" || one.actorID == AnonymousID || one.file == "" {
		return nil
	}
	values, err := api.directory.SettingFor(ctx, one.actorID, viewHistory)
	if err != nil || !viewsShow(values) {
		return err
	}
	at, err := time.Parse(timeLayout, one.time)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO file_views (file_id, user_id, hour, last_time)
		SELECT f.id, ?1, ?2, ?3 FROM files f WHERE f.id = ?4
			AND NOT EXISTS (SELECT 1 FROM file_views_hidden h WHERE h.file_id = f.id AND h.user_id = ?1)
			AND NOT EXISTS (SELECT 1 FROM user_settings s WHERE s.user_id = ?1 AND s.show_view_history = 0)
		ON CONFLICT (file_id, hour, user_id) DO UPDATE SET last_time = MAX(last_time, excluded.last_time)`,
		one.actorID, at.UTC().Format(hourLayout), one.time, one.file)
	return err
}

// ViewHistoryPath is where a file's activity dashboard is read, and a
// person's views of it are hidden.
const ViewHistoryPath = Root + "files/{fileId}/viewHistory"

// getViewHistory answers the dashboard's numbers of a file, or, for one who
// may not see them, only whether the person's own views are shown.
func (api *API) getViewHistory(response http.ResponseWriter, request *http.Request, person member) {
	ctx, db, id := request.Context(), api.store.DB(), request.PathValue("fileId")
	item, role, err := api.find(ctx, db, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	answer := map[string]any{"kind": "drive#viewHistory"}
	if answer["you"], err = api.ownViews(ctx, db, person, id); err != nil {
		writeBackendError(response)
		return
	}
	dashboard, err := api.seesDashboard(ctx, person, item, role)
	if err == nil && dashboard {
		err = api.dashboard(ctx, db, person, item, zoneOf(request), answer)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	answer["canSeeDashboard"] = dashboard
	writeJSON(response, http.StatusOK, answer)
}

// zoneOf is the asker's clock: minutes east of UTC.
func zoneOf(request *http.Request) *time.Location {
	minutes, err := strconv.Atoi(request.URL.Query().Get("utcOffset"))
	if err != nil || minutes < -14*60 || minutes > 14*60 {
		minutes = 0
	}
	return time.FixedZone("", minutes*60)
}

// seesDashboard says whether a file has a dashboard for a person: they may
// edit it, and both they and whoever owns it are of the organization.
func (api *API) seesDashboard(ctx context.Context, person member, item *file, role string) (bool, error) {
	if item.MimeType == FolderType || roleRank[role] < roleRank["writer"] {
		return false, nil
	}
	if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside {
		return false, err
	}
	outside, err := api.isOutside(ctx, item.Owner.String)
	return !outside, err
}

// ownViews is whether a person's own views are shown: by the organization,
// of all their files, and of this one.
func (api *API) ownViews(ctx context.Context, q querier, person member, id string) (map[string]any, error) {
	values, err := api.directory.SettingFor(ctx, person.UserID, viewHistory)
	if err != nil {
		return nil, err
	}
	var everywhere, here bool
	err = q.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM user_settings WHERE user_id = ?1 AND show_view_history = 0),
		NOT EXISTS (SELECT 1 FROM file_views_hidden WHERE user_id = ?1 AND file_id = ?2)`, person.UserID, id).Scan(&everywhere, &here)
	return map[string]any{"allowed": viewsShow(values), "everywhere": everywhere, "here": here}, err
}

// shownViews is the SQL of the views v of a file that show: those of people
// who don't keep theirs out.
const shownViews = `FROM file_views v WHERE v.file_id = ?1
	AND NOT EXISTS (SELECT 1 FROM file_views_hidden h WHERE h.file_id = v.file_id AND h.user_id = v.user_id)
	AND NOT EXISTS (SELECT 1 FROM user_settings s WHERE s.user_id = v.user_id AND s.show_view_history = 0)`

// viewersMost is how many of those who opened a file are listed, the last first.
const viewersMost = 500

// trendDays is how many days before today the dashboard's week of views
// reaches back: today and the seven before.
const trendDays = 7

func (api *API) dashboard(ctx context.Context, q querier, person member, item *file, zone *time.Location, answer map[string]any) error {
	comments, err := commentTrend(ctx, q, item.ID, zone)
	if err != nil {
		return err
	}
	answer["commentTrend"] = comments
	open := 0
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM comments WHERE file_id = ? AND deleted = 0 AND resolved = 0`, item.ID).Scan(&open); err != nil {
		return err
	}
	answer["openComments"] = open
	values, err := api.directory.SettingFor(ctx, person.UserID, viewHistory)
	if err != nil {
		return err
	}
	answer["canSeeViews"] = values.Word("viewHistoryAccess") == "ON"
	if values.Word("viewHistoryAccess") != "ON" {
		return nil
	}
	shows := api.showsViews(ctx)
	given, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return err
	}
	shared := map[string]bool{}
	for _, perm := range given {
		if perm.kind == "user" && perm.userID != "" {
			shared[perm.userID] = true
		}
	}
	// Who opened it, of the organization or shared with by name: someone from
	// outside who came by the link isn't told of.
	rows, err := q.QueryContext(ctx, `SELECT v.user_id, MAX(v.last_time) AS last `+shownViews+` GROUP BY v.user_id ORDER BY last DESC`, item.ID)
	if err != nil {
		return err
	}
	type seen struct{ userID, last string }
	var all []seen
	for rows.Next() {
		one := seen{}
		if err := rows.Scan(&one.userID, &one.last); err != nil {
			rows.Close()
			return err
		}
		all = append(all, one)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	// The dashboard's numbers are counted here, of everyone, not of the
	// people listed: the lists stop at viewersMost, and say so.
	viewers, told, counted, lastOf := []map[string]any{}, map[string]bool{}, map[string]bool{}, map[string]string{}
	for _, one := range all {
		shown, err := shows(one.userID)
		if err != nil {
			return err
		}
		outside, err := api.isOutside(ctx, one.userID)
		if err != nil {
			return err
		}
		if !shown || outside && !shared[one.userID] {
			continue
		}
		counted[one.userID], lastOf[one.userID] = true, one.last
		if len(viewers) < viewersMost {
			viewers = append(viewers, map[string]any{"user": api.userByID(ctx, q, one.userID, person), "lastViewTime": one.last, "shared": shared[one.userID]})
			told[one.userID] = true
		}
	}
	answer["viewerCount"] = len(counted)
	answer["viewersCut"] = len(counted) > viewersMost
	// Those shared with by name and not listed yet, the ones who opened it
	// first and the last of them first, then the others by who they are.
	rest := []string{}
	for userID := range shared {
		if !told[userID] {
			rest = append(rest, userID)
		}
	}
	slices.SortFunc(rest, func(a, b string) int {
		if byTime := strings.Compare(lastOf[b], lastOf[a]); byTime != 0 {
			return byTime
		}
		return strings.Compare(a, b)
	})
	sharedCut := false
	for _, userID := range rest {
		if len(viewers) >= 2*viewersMost {
			sharedCut = true
			break
		}
		one := map[string]any{"user": api.userByID(ctx, q, userID, person), "shared": true}
		if last, opened := lastOf[userID]; opened {
			one["lastViewTime"] = last
		}
		viewers = append(viewers, one)
	}
	others := len(shared)
	if shared[person.UserID] {
		others--
	}
	answer["sharedCount"], answer["sharedCut"] = others, sharedCut
	answer["viewers"] = viewers
	since := time.Now().In(zone).AddDate(0, 0, -trendDays).Format(time.DateOnly)
	answer["viewerTrend"], answer["weekViewers"], err = viewerTrend(ctx, q, item.ID, zone, counted, since)
	return err
}

// showsViews says whether the organization shows the views of someone, asked
// once of each.
func (api *API) showsViews(ctx context.Context) func(string) (bool, error) {
	known := map[string]bool{}
	return func(userID string) (bool, error) {
		if shown, asked := known[userID]; asked {
			return shown, nil
		}
		values, err := api.directory.SettingFor(ctx, userID, viewHistory)
		if err == nil {
			known[userID] = viewsShow(values)
		}
		return known[userID], err
	}
}

// viewerTrend is how many different people opened a file each day there were
// any, and how many different people opened it from the day since on.
func viewerTrend(ctx context.Context, q querier, id string, zone *time.Location, counted map[string]bool, since string) ([]map[string]any, int, error) {
	rows, err := q.QueryContext(ctx, `SELECT v.hour, v.user_id `+shownViews+` ORDER BY v.hour`, id)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	days, people, last, lately := []map[string]any{}, map[string]bool{}, "", map[string]bool{}
	for rows.Next() {
		var hour, userID string
		if err := rows.Scan(&hour, &userID); err != nil {
			return nil, 0, err
		}
		at, err := time.Parse(hourLayout, hour)
		if err != nil || !counted[userID] {
			continue
		}
		day := at.In(zone).Format(time.DateOnly)
		if day != last {
			days, people, last = append(days, map[string]any{"day": day}), map[string]bool{}, day
		}
		people[userID] = true
		days[len(days)-1]["viewers"] = len(people)
		if day >= since {
			lately[userID] = true
		}
	}
	return days, len(lately), rows.Err()
}

// commentTrend is how many threads and replies a file's comments gained each
// day there were any.
func commentTrend(ctx context.Context, q querier, id string, zone *time.Location) ([]map[string]any, error) {
	rows, err := q.QueryContext(ctx, `SELECT created_time, 0 FROM comments WHERE file_id = ?1 AND deleted = 0
		UNION ALL SELECT r.created_time, 1 FROM comment_replies r JOIN comments c ON c.id = r.comment_id WHERE c.file_id = ?1 AND c.deleted = 0 AND r.deleted = 0
		ORDER BY 1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	days, last := []map[string]any{}, ""
	for rows.Next() {
		var made string
		var reply bool
		if err := rows.Scan(&made, &reply); err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339, made)
		if err != nil {
			continue
		}
		if day := at.In(zone).Format(time.DateOnly); day != last {
			days, last = append(days, map[string]any{"day": day, "threads": 0, "replies": 0}), day
		}
		what := "threads"
		if reply {
			what = "replies"
		}
		days[len(days)-1][what] = days[len(days)-1][what].(int) + 1
	}
	return days, rows.Err()
}

// setViewHistory hides a person's views of a file, or shows them again.
func (api *API) setViewHistory(response http.ResponseWriter, request *http.Request, person member) {
	var wanted struct {
		Here *bool `json:"here"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Here == nil {
		writeInvalid(response, "Give here: whether the person's views of the file are shown.")
		return
	}
	ctx, db, id := request.Context(), api.store.DB(), request.PathValue("fileId")
	_, _, err := api.find(ctx, db, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	change := `INSERT INTO file_views_hidden (file_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`
	if *wanted.Here {
		change = `DELETE FROM file_views_hidden WHERE file_id = ? AND user_id = ?`
	}
	if _, err := db.ExecContext(ctx, change, id, person.UserID); err != nil {
		writeBackendError(response)
		return
	}
	api.getViewHistory(response, request, person)
}
