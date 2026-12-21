package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/blockkit"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Methods apps written for Slack call that the messenger's own screens don't:
// reminders by their older names (the messenger keeps them as to-dos), the
// search AI apps read by, and an app's way out.

func (w *web) registerOlder(api *slackapi.API) {
	api.Handle("reminders.add", changing(w.remindersAdd))
	api.Handle("reminders.list", reading(w.remindersList))
	api.Handle("reminders.info", reading(w.remindersInfo))
	api.Handle("reminders.complete", changing(w.remindersOf(func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		return w.todosUpdate(ctx, with(call, map[string]any{"todo_id": arg(call, "todo_id"), "status": "completed"}))
	})))
	api.Handle("reminders.delete", changing(func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		// A channel's reminder goes by its own ID; a person's is a to-do.
		if id := arg(call, "reminder"); strings.HasPrefix(id, "Rm") {
			me, err := w.people.member(ctx, call)
			if err != nil {
				return nil, err
			}
			return w.channelReminderDelete(ctx, me, id)
		}
		return w.remindersOf(w.todosRemove)(ctx, call)
	}))
	api.Handle("assistant.search.context", reading(w.assistSearch))
	api.Handle("assistant.search.info", reading(func(context.Context, *slackapi.Call) (slackapi.Result, error) {
		return slackapi.Result{"is_ai_search_enabled": false}, nil
	}))
	api.Handle("apps.uninstall", changing(w.appsUninstall))
	api.Handle("blocks.validate", reading(w.blocksValidate))
	api.Handle("auth.teams.list", reading(w.authTeams))
	// The messenger's own, for its screens: a person's workspaces (Slack's
	// method is an app's alone).
	api.Handle("client.teams", reading(w.authTeams))
	api.Handle("migration.exchange", reading(w.migrationExchange))
	// Retired by Slack (sunset 2025-11-12): answered as Slack answers it now,
	// files.getUploadURLExternal and files.completeUploadExternal its way.
	api.Handle("files.upload", changing(func(context.Context, *slackapi.Call) (slackapi.Result, error) {
		return nil, slackapi.Refuse("method_deprecated")
	}))
}

// with is a call as it is with other arguments.
func with(call *slackapi.Call, args map[string]any) *slackapi.Call {
	other := *call
	other.Args = args
	return &other
}

// later finds a time said in words, as reminders.add takes: "in 5 minutes",
// "tomorrow".
var later = regexp.MustCompile(`^(?:in )?(\d+|an?) (minute|hour|day|week)s?$`)

// timeSaid reads when a reminder is for: Unix seconds, seconds from now (up
// to a day), or words.
func timeSaid(said string, now time.Time) (time.Time, bool) {
	said = strings.ToLower(strings.TrimSpace(said))
	if number, err := strconv.ParseInt(said, 10, 64); err == nil && number > 0 {
		if number <= 86400 {
			return now.Add(time.Duration(number) * time.Second), true
		}
		return time.Unix(number, 0), true
	}
	if said == "tomorrow" {
		day := now.AddDate(0, 0, 1)
		return time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, now.Location()), true
	}
	match := later.FindStringSubmatch(said)
	if match == nil {
		return time.Time{}, false
	}
	count, err := strconv.Atoi(match[1])
	if err != nil {
		count = 1
	}
	return now.Add(time.Duration(count) * map[string]time.Duration{"minute": time.Minute, "hour": time.Hour, "day": 24 * time.Hour, "week": 7 * 24 * time.Hour}[match[2]]), true
}

func reminderObject(me caller, todo map[string]any) map[string]any {
	object := map[string]any{"id": todo["id"], "creator": me.user.ID, "user": me.user.ID, "text": todo["title"], "recurring": false, "time": 0, "complete_ts": 0}
	if due := todo["date_due"]; due != nil {
		object["time"] = due
	}
	if done := todo["date_completed"]; done != nil {
		object["complete_ts"] = done
	}
	return object
}

func (w *web) remindersAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// One keeps reminders for oneself, as Slack now has it.
	if user := arg(call, "user"); user != "" && user != me.user.ID {
		return nil, slackapi.Refuse("cannot_add_others")
	}
	zone, err := w.zoneOfCaller(ctx, me)
	if err != nil {
		return nil, err
	}
	at, ok := timeSaid(arg(call, "time"), w.now().In(zone))
	if ok && strings.ToLower(strings.TrimSpace(arg(call, "time"))) == "tomorrow" {
		// A day alone is at the time the person set for reminders.
		if prefs, err := me.data.Prefs(ctx, me.user.PK); err == nil {
			if minutes, set := clockMinutes(prefs["reminder_time"]); set {
				at = time.Date(at.Year(), at.Month(), at.Day(), minutes/60, minutes%60, 0, 0, at.Location())
			}
		}
	}
	if !ok {
		return nil, slackapi.Refuse("cannot_parse")
	}
	if arg(call, "channel") != "" {
		return w.channelReminderAdd(ctx, call, me, zone, at)
	}
	added, err := w.todosCreate(ctx, with(call, map[string]any{"title": arg(call, "text"), "date_due": strconv.FormatInt(at.Unix(), 10)}))
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"reminder": reminderObject(me, added["todo"].(map[string]any))}, nil
}

func (w *web) remindersList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if arg(call, "channel") != "" {
		return w.channelRemindersList(ctx, call, me)
	}
	todos, err := me.data.Todos(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	reminders := []map[string]any{}
	for _, todo := range todos {
		if todo.DueAt != 0 {
			reminders = append(reminders, reminderObject(me, todoObject(todo, "", w.now())))
		}
	}
	return slackapi.Result{"reminders": reminders}, nil
}

func (w *web) remindersInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	todo, err := me.data.TodoOf(ctx, me.user.PK, arg(call, "reminder"))
	if errors.Is(err, store.ErrNotFound) || err == nil && todo.DueAt == 0 {
		return nil, slackapi.Refuse("not_found")
	} else if err != nil {
		return nil, err
	}
	return slackapi.Result{"reminder": reminderObject(me, todoObject(todo, "", w.now()))}, nil
}

// remindersOf is a to-do's method under its reminder's name.
func (w *web) remindersOf(method func(context.Context, *slackapi.Call) (slackapi.Result, error)) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		_, err := method(ctx, with(call, map[string]any{"todo_id": arg(call, "reminder")}))
		refusal := &slackapi.Error{}
		if errors.As(err, &refusal) && refusal.Code == "todo_not_found" {
			return nil, slackapi.Refuse("not_found")
		}
		return slackapi.Result{}, err
	}
}

// appsUninstall takes an app out by its own word.
func (w *web) appsUninstall(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	app, err := me.data.AppByID(ctx, me.app)
	if err != nil {
		return nil, err
	}
	if arg(call, "client_id") != app.ClientID || !app.ProvedBy(arg(call, "client_secret")) {
		return nil, slackapi.Refuse("bad_client_secret")
	}
	return slackapi.Result{}, w.uninstall(ctx, me, me.installation, uninstalledByDeveloper)
}

// blocksValidate says what is wrong with blocks, a message's or a view's,
// without sending them, as Slack's: nothing more than ok when they are
// right, else invalid_blocks (invalid_message, invalid_view) with each
// thing wrong at its place.
func (w *web) blocksValidate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.people.member(ctx, call); err != nil {
		return nil, err
	}
	given := 0
	for _, name := range []string{"blocks", "message", "view"} {
		if arg(call, name) != "" || (call.Args[name] != nil && arg(call, name) == "") {
			given++
		}
	}
	if given != 1 {
		return nil, &slackapi.Error{Code: "invalid_arguments", Messages: []string{"[ERROR] exactly one of blocks, view or message must be given"}}
	}
	code, surface, raw := "invalid_blocks", blockkit.Message, call.Args["blocks"]
	for name, kind := range map[string]blockkit.Surface{"message": blockkit.Message, "view": blockkit.Modal} {
		if call.Args[name] == nil {
			continue
		}
		var held map[string]any
		if _, err := structured(call, name, &held); err != nil {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		code, surface, raw = "invalid_"+name, kind, held["blocks"]
		if name == "view" && held["type"] == "home" {
			surface = blockkit.Home
		}
	}
	text, isText := raw.(string)
	if !isText {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		text = string(encoded)
	}
	list, err := blockkit.Read([]byte(text))
	if err != nil {
		return nil, &slackapi.Error{Code: code, Errors: []map[string]any{{"code": "invalid_json", "message": "the blocks aren't a JSON list of blocks", "pointer": ""}}}
	}
	if err := blockkit.Check(list, surface, richtext.Opens); err != nil {
		wrong := &blockkit.Wrong{}
		if errors.As(err, &wrong) {
			return nil, &slackapi.Error{Code: code, Errors: []map[string]any{{"code": "failed_constraint", "message": wrong.Message, "pointer": wrong.Pointer}}}
		}
		return nil, slackapi.Refuse(code)
	}
	return slackapi.Result{}, nil
}

// authTeams are the workspaces a token is for.
func (w *web) authTeams(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var workspaces []store.Workspace
	if me.app != "" && me.installation.Workspace == "" {
		// An organization's installation's are those it is added to, as
		// Slack's approved workspaces.
		all, err := me.data.Workspaces(ctx)
		if err != nil {
			return nil, err
		}
		for _, workspace := range all {
			if me.installation.Covers(workspace.ID) {
				workspaces = append(workspaces, workspace)
			}
		}
	} else {
		// A person's are all the workspaces they are in, as Slack's
		// screens of an organization list them.
		workspaces = me.places()
	}
	teams := []map[string]any{}
	for _, workspace := range workspaces {
		team := map[string]any{"id": workspace.ID, "name": workspace.Name, "domain": workspace.Domain}
		if flag(call, "include_icon") {
			team["icon"] = teamIcon(workspace)
		}
		teams = append(teams, team)
	}
	return slackapi.Result{"teams": teams, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

// migrationExchange is migration.exchange, as Slack's for workspaces that
// moved into an organization: a person's ID here is the organization's from
// the start, so each maps to itself; IDs of no one come back as invalid.
func (w *web) migrationExchange(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	ids := strings.FieldsFunc(arg(call, "users"), func(letter rune) bool { return letter == ',' || letter == ' ' })
	if len(ids) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if len(ids) > 400 {
		return nil, slackapi.Refuse("too_many_users")
	}
	mapped, invalid := map[string]string{}, []string{}
	for _, id := range ids {
		if person, err := me.data.PersonByID(ctx, me.workspace, id); err == nil && person.Role != "" {
			mapped[id] = id
		} else {
			invalid = append(invalid, id)
		}
	}
	return slackapi.Result{"team_id": me.workspace.ID, "enterprise_id": me.workspace.Org, "user_id_map": mapped, "invalid_user_ids": invalid}, nil
}
