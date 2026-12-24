package messenger

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Meetings an app holds elsewhere (the Web API's calls.*): the app says where
// one is joined and who is in it, and a message with its block shows that as it
// stands.

func (w *web) registerCalls(api *slackapi.API) {
	api.Handle("calls.add", changing(w.callsAdd))
	api.Handle("calls.update", changing(w.callsUpdate))
	api.Handle("calls.end", changing(w.callsEnd))
	api.Handle("calls.info", reading(w.callsInfo))
	api.Handle("calls.participants.add", changing(w.callsPeople(true)))
	api.Handle("calls.participants.remove", changing(w.callsPeople(false)))
	api.Handle("calls.reject", changing(w.callsReject))
}

// callsReject is someone declining a call an app shared with them in a
// direct message (the messenger's own method, the card's Decline): the app
// hears Slack's call_rejected.
func (w *web) callsReject(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if me.app != "" || me.bot != "" {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	one, _, err := me.data.CallByID(ctx, arg(call, "id"))
	if err != nil {
		return nil, found(err, "invalid_call_id")
	}
	if app, err := me.data.AppByID(ctx, one.App); err != nil || app.Org != me.workspace.Org {
		return nil, errors.Join(found(err, "invalid_call_id"), slackapi.Refuse("invalid_call_id"))
	}
	if one.EndedAt != 0 || one.CreatedBy == me.user.PK {
		return nil, slackapi.Refuse("cannot_reject")
	}
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if channel.Kind != "im" || !channel.IsMember {
		return nil, slackapi.Refuse("channel_not_found")
	}
	installation, err := me.data.InstallationIn(ctx, one.App, me.workspace)
	if err != nil {
		return nil, found(err, "invalid_call_id")
	}
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return nil, err
	}
	for _, heard := range installed {
		if heard.installation.ID != installation.ID {
			continue
		}
		if asBot, _ := heard.manifest.Hears("call_rejected"); asBot && heard.installation.BotUser != 0 {
			w.apps.tell(ctx, heard, realtime.Event{"type": "call_rejected", "call_id": one.ID, "user_id": me.user.ID, "channel_id": channel.ID,
				"external_unique_id": one.External}, heard.bot.ID, true)
		}
	}
	return slackapi.Result{}, nil
}

// callObject is a call as the Web API answers it.
func (w *web) callObject(ctx context.Context, me caller, id string) (map[string]any, error) {
	one, people, err := me.data.CallByID(ctx, id)
	if err != nil {
		return nil, found(err, "invalid_call_id")
	}
	pks := []int64{one.CreatedBy}
	for _, person := range people {
		pks = append(pks, person.User)
	}
	known, err := me.data.PeopleByPK(ctx, me.workspace, pks)
	if err != nil {
		return nil, err
	}
	users := []map[string]any{}
	for _, person := range people {
		if person.User != 0 {
			users = append(users, map[string]any{"slack_id": known[person.User].ID})
		} else {
			users = append(users, map[string]any{"external_id": person.External, "display_name": person.Name})
		}
	}
	object := map[string]any{"id": one.ID, "date_start": one.StartedAt, "external_unique_id": one.External, "join_url": one.JoinURL, "title": one.Title, "created_by": known[one.CreatedBy].ID, "users": users}
	if one.EndedAt != 0 {
		object["date_end"] = one.EndedAt
	}
	return object, nil
}

// callPeople reads who a call's users argument names.
func (w *web) callPeople(ctx context.Context, me caller, call *slackapi.Call) ([]store.CallPerson, error) {
	var asked []struct {
		Slack    string `json:"slack_id"`
		External string `json:"external_id"`
		Name     string `json:"display_name"`
	}
	if _, err := structured(call, "users", &asked); err != nil || len(asked) > 500 {
		return nil, slackapi.Refuse("invalid_users")
	}
	people := []store.CallPerson{}
	for _, one := range asked {
		if one.Slack != "" {
			person, err := me.data.PersonByID(ctx, me.workspace, one.Slack)
			if err != nil {
				return nil, found(err, "user_not_found")
			}
			people = append(people, store.CallPerson{User: person.PK})
		} else if one.External != "" && len(one.External) <= 200 && len(one.Name) <= 200 {
			people = append(people, store.CallPerson{External: one.External, Name: one.Name})
		} else {
			return nil, slackapi.Refuse("invalid_users")
		}
	}
	return people, nil
}

func (w *web) callsAdd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	one := store.Call{App: me.app, External: arg(call, "external_unique_id"), JoinURL: arg(call, "join_url"), Title: arg(call, "title"), CreatedBy: me.user.PK, StartedAt: w.now().Unix()}
	if one.External == "" || len(one.External) > 250 || !richtext.Opens(one.JoinURL) || len(one.JoinURL) > 2000 || len(one.Title) > 500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if id := arg(call, "created_by"); id != "" {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return nil, found(err, "user_not_found")
		}
		one.CreatedBy = person.PK
	}
	if start := arg(call, "date_start"); start != "" {
		if one.StartedAt, err = strconv.ParseInt(start, 10, 64); err != nil || one.StartedAt <= 0 {
			return nil, slackapi.Refuse("invalid_start_time")
		}
	}
	people, err := w.callPeople(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if one.ID, err = ids.Named("R", 15); err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddCall(one); err != nil {
			return err
		}
		return writer.PutCallPeople(one.ID, people, true, w.now())
	}); errors.Is(err, store.ErrTaken) {
		return nil, slackapi.Refuse("call_already_exists")
	} else if err != nil {
		return nil, err
	}
	object, err := w.callObject(ctx, me, one.ID)
	return slackapi.Result{"call": object}, err
}

// ownCall is a call the caller's app added.
func (w *web) ownCall(ctx context.Context, call *slackapi.Call) (caller, store.Call, error) {
	me, err := appMe(call)
	if err != nil {
		return me, store.Call{}, err
	}
	one, _, err := me.data.CallByID(ctx, arg(call, "id"))
	if err != nil || one.App != me.app {
		return me, one, errors.Join(found(err, "invalid_call_id"), slackapi.Refuse("invalid_call_id"))
	}
	return me, one, nil
}

// callChanged answers a call as it stands and has the screens that show it
// read it anew.
func (w *web) callChanged(ctx context.Context, me caller, id string) (slackapi.Result, error) {
	object, err := w.callObject(ctx, me, id)
	if err != nil {
		return nil, err
	}
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "call_changed", "call": object})
	return slackapi.Result{"call": object}, nil
}

func (w *web) callsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.ownCall(ctx, call)
	if err != nil {
		return nil, err
	}
	if title := strings.TrimSpace(arg(call, "title")); title != "" {
		one.Title = title
	}
	if join := arg(call, "join_url"); join != "" {
		one.JoinURL = join
	}
	if !richtext.Opens(one.JoinURL) || len(one.JoinURL) > 2000 || len(one.Title) > 500 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.ChangeCall(one.ID, one.Title, one.JoinURL) }); err != nil {
		return nil, err
	}
	return w.callChanged(ctx, me, one.ID)
}

func (w *web) callsEnd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.ownCall(ctx, call)
	if err != nil {
		return nil, err
	}
	at := w.now()
	if seconds, err := strconv.ParseInt(arg(call, "duration"), 10, 64); err == nil && seconds > 0 {
		at = time.Unix(one.StartedAt+seconds, 0)
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.EndCall(one.ID, at) }); err != nil {
		return nil, err
	}
	_, err = w.callChanged(ctx, me, one.ID)
	return slackapi.Result{}, err
}

func (w *web) callsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	one, _, err := me.data.CallByID(ctx, arg(call, "id"))
	if err != nil || me.app != "" && one.App != me.app {
		return nil, errors.Join(found(err, "invalid_call_id"), slackapi.Refuse("invalid_call_id"))
	}
	// An app of another organization's is none of this one's.
	if app, err := me.data.AppByID(ctx, one.App); err != nil || app.Org != me.workspace.Org {
		return nil, errors.Join(found(err, "invalid_call_id"), slackapi.Refuse("invalid_call_id"))
	}
	object, err := w.callObject(ctx, me, one.ID)
	return slackapi.Result{"call": object}, err
}

func (w *web) callsPeople(in bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, one, err := w.ownCall(ctx, call)
		if err != nil {
			return nil, err
		}
		people, err := w.callPeople(ctx, me, call)
		if err != nil {
			return nil, err
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.PutCallPeople(one.ID, people, in, w.now()) }); err != nil {
			return nil, err
		}
		_, err = w.callChanged(ctx, me, one.ID)
		return slackapi.Result{}, err
	}
}
