package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/blockkit"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Methods apps written for Slack call that the messenger's own screens don't:
// reminders by their older names (the messenger keeps them as to-dos), the
// search AI apps read by, and an app's way out.

func (w *web) registerOlder(api *slackapi.API) {
	api.Handle(remindersAddMethod, changing(w.remindersAdd))
	api.Handle(remindersListMethod, reading(w.remindersList))
	api.Handle(remindersInfoMethod, reading(w.remindersInfo))
	api.Handle(remindersCompleteMethod, changing(w.remindersOf(func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		return w.todosUpdate(ctx, with(call, map[string]any{"todo_id": arg(call, "todo_id"), "status": "completed"}))
	})))
	api.Handle(remindersDeleteMethod, changing(func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		// A channel's reminder and one that comes again and again go by
		// their own ID; a person's that comes once is a to-do.
		if id := arg(call, "reminder"); strings.HasPrefix(id, "Rm") {
			me, err := w.people.member(ctx, call)
			if err != nil {
				return nil, err
			}
			return w.reminderDelete(ctx, me, id)
		}
		return w.remindersOf(w.todosRemove)(ctx, call)
	}))
	api.Handle("assistant.search.context", reading(w.assistSearch))
	api.Handle("assistant.search.info", reading(func(context.Context, *slackapi.Call) (slackapi.Result, error) {
		return slackapi.Result{"is_ai_search_enabled": false}, nil
	}))
	api.Handle(appsUninstallMethod, changing(w.appsUninstall))
	api.Handle("blocks.validate", reading(w.blocksValidate))
	api.Handle("auth.teams.list", reading(w.authTeams))
	// The messenger's own, for its screens: a person's workspaces (the Web
	// API's method is an app's alone).
	api.Handle(clientTeamsMethod, reading(w.authTeams))
	api.Handle("migration.exchange", reading(w.migrationExchange))
	// Retired in the Web API (sunset 2025-11-12): answered as it is answered
	// there now, files.getUploadURLExternal and files.completeUploadExternal in
	// its place.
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

// reminderObject is a person's reminder, a to-do of theirs with a due time.
func reminderObject(me caller, todo todoWire) reminderWire {
	return reminderWire{ID: todo.ID, Creator: me.user.ID, User: me.user.ID, Text: todo.Title, Time: todo.DateDue, CompleteTS: todo.DateCompleted}
}

func (w *web) remindersAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	// One keeps reminders for oneself, as the Web API now has it.
	if user := arg(call, "user"); user != "" && user != me.user.ID {
		return nil, slackapi.Refuse("cannot_add_others")
	}
	zone, err := w.zoneOfCaller(ctx, me)
	if err != nil {
		return nil, err
	}
	at, repeat, err := w.timeGiven(ctx, me, call, zone)
	if err != nil {
		return nil, err
	}
	if arg(call, "channel") != "" {
		return w.channelReminderAdd(ctx, call, me, at, repeat)
	}
	if repeat != nil {
		return w.repeatingAdd(ctx, call, me, at, repeat)
	}
	added, err := w.todosCreate(ctx, with(call, map[string]any{"title": arg(call, "text"), "date_due": strconv.FormatInt(at.Unix(), 10)}))
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(reminderAnswer{Reminder: reminderObject(me, added["todo"].(todoWire))}), nil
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
	repeating, err := me.data.Reminders(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	reminders := []reminderWire{}
	for _, todo := range todos {
		if todo.DueAt != 0 {
			reminders = append(reminders, reminderObject(me, todoObject(todo, "", w.now())))
		}
	}
	for _, one := range repeating {
		reminders = append(reminders, repeatingObject(one, me.user.ID))
	}
	return slackapi.Answer(remindersListAnswer{Reminders: reminders}), nil
}

func (w *web) remindersInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if one, err := me.data.ReminderOf(ctx, me.user.PK, arg(call, "reminder")); err == nil {
		return slackapi.Answer(reminderAnswer{Reminder: repeatingObject(one, me.user.ID)}), nil
	}
	todo, err := me.data.TodoOf(ctx, me.user.PK, arg(call, "reminder"))
	if errors.Is(err, store.ErrNotFound) || err == nil && todo.DueAt == 0 {
		return nil, slackapi.Refuse("not_found")
	} else if err != nil {
		return nil, err
	}
	return slackapi.Answer(reminderAnswer{Reminder: reminderObject(me, todoObject(todo, "", w.now()))}), nil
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
	return slackapi.Result{}, w.uninstall(ctx, me, uninstalledByDeveloper, nil, me.installation)
}

// blocksValidate says what is wrong with blocks, a message's or a view's,
// without sending them: nothing more than ok when they are right, else
// invalid_blocks (invalid_message, invalid_view) with each thing wrong at its
// place.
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
	// A configuration token of one workspace is of that alone.
	if call.Token != nil && call.Token.Config && !me.orgLogin {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	var workspaces []store.Workspace
	if me.app != "" && me.installation.Workspace == "" {
		// An organization's installation's are those it is added to.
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
		// A person's are all the workspaces they are in.
		workspaces = me.places()
	}
	teams := []clientTeamWire{}
	for _, workspace := range workspaces {
		team := clientTeamWire{ID: workspace.ID, Name: workspace.Name, Domain: workspace.Domain}
		if flag(call, "include_icon") {
			icon := teamIcon(workspace)
			team.Icon = &icon
		}
		teams = append(teams, team)
	}
	return slackapi.Answer(clientTeamsAnswer{Teams: teams}), nil
}

// migrationExchange is migration.exchange, for workspaces that moved into an
// organization: a person's ID here is the organization's from the start, so
// each maps to itself; IDs of no one come back as invalid.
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
