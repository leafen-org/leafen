package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/blockkit"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/richtext"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Views: what an app draws for one person — a window opened by something they
// just did (its trigger), one pushed over it, and the app's home.

const (
	// triggerLife is how long after someone did something an app may open a
	// window for it, with the time to get there.
	triggerLife = 5 * time.Second
	// mostViews is how many windows stand over each other.
	mostViews = 3
	viewLife  = 24 * time.Hour
)

// trigger is something a person just did that an app may answer with a
// window, over the one it came from.
type trigger struct {
	user         int64
	account      string
	installation string
	over         string
	// screen is the one of the person's screens it was done on, the one a
	// window opened for it shows on.
	screen  string
	expires time.Time
}

// newTrigger makes the trigger_id of something a person just did.
func (apps *apps) newTrigger(one trigger) string {
	now := apps.web.now()
	one.expires = now.Add(triggerLife)
	id := newSecret("", 6) + "." + newSecret("", 16)
	apps.mu.Lock()
	defer apps.mu.Unlock()
	for key, old := range apps.triggers {
		if now.After(old.expires) {
			delete(apps.triggers, key)
		}
	}
	apps.triggers[id] = one
	return id
}

// takeTrigger uses a trigger up.
func (apps *apps) takeTrigger(id, installation string) (trigger, error) {
	apps.mu.Lock()
	defer apps.mu.Unlock()
	one, ok := apps.triggers[id]
	if !ok || one.installation != installation {
		return one, slackapi.Refuse("invalid_trigger_id")
	}
	delete(apps.triggers, id)
	if apps.web.now().After(one.expires) {
		return one, slackapi.Refuse("expired_trigger_id")
	}
	return one, nil
}

// viewArg reads and checks the view a call gives.
func viewArg(call *slackapi.Call, kind string) (map[string]any, error) {
	view := map[string]any{}
	if given, err := structured(call, "view", &view); err != nil || !given {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	return view, checkView(view, kind)
}

func checkView(view map[string]any, kind string) error {
	wrong := func(pointer, message string) error {
		return &slackapi.Error{Code: "invalid_arguments", Messages: []string{"[ERROR] " + message + " [json-pointer:/view" + pointer + "]"}}
	}
	if given, _ := view["type"].(string); given != kind {
		return wrong("/type", "must be "+kind)
	}
	raw, err := json.Marshal(view["blocks"])
	if err != nil {
		return err
	}
	blocks, err := blockkit.Read(raw)
	if err != nil || blocks == nil {
		return wrong("/blocks", "missing required field: blocks")
	}
	surface := blockkit.Home
	if kind == "modal" {
		surface = blockkit.Modal
		title, titled := view["title"].(map[string]any)
		if !titled && view["title"] == nil {
			return &slackapi.Error{Code: "invalid_arguments", Messages: []string{"[ERROR] failed to match all allowed schemas [json-pointer:/view]", "[ERROR] missing required field: title [json-pointer:/view]"}}
		}
		words, _ := title["text"].(string)
		if words == "" || utf8.RuneCountInString(words) > 24 {
			return wrong("/title", "must be 1 to 24 characters")
		}
		for _, name := range []string{"submit", "close"} {
			if button, ok := view[name].(map[string]any); ok {
				if words, _ := button["text"].(string); words == "" || utf8.RuneCountInString(words) > 24 {
					return wrong("/"+name, "must be 1 to 24 characters")
				}
			}
		}
	}
	if err := blockkit.Check(blocks, surface, richtext.Opens); err != nil {
		return badBlocks("invalid_arguments", err)
	}
	if metadata, _ := view["private_metadata"].(string); len(metadata) > 3000 {
		return wrong("/private_metadata", "must be less than 3001 characters")
	}
	view["blocks"] = blocks
	return nil
}

// viewObject is a view as an app and its person's screen read it.
func (w *web) viewObject(one store.View, installation store.Installation, workspace store.Workspace) map[string]any {
	view := map[string]any{}
	_ = json.Unmarshal([]byte(one.View), &view)
	object := maps.Clone(view)
	object["id"], object["team_id"], object["hash"], object["app_id"], object["bot_id"] = one.ID, workspace.ID, one.Hash, installation.App, installation.Bot
	object["root_view_id"], object["app_installed_team_id"], object["previous_view_id"] = one.Root, workspace.ID, nil
	if one.Previous != "" {
		object["previous_view_id"] = one.Previous
	}
	for _, name := range []string{"private_metadata", "callback_id", "external_id"} {
		if object[name] == nil {
			object[name] = ""
		}
	}
	for _, name := range []string{"clear_on_close", "notify_on_close"} {
		if object[name] == nil {
			object[name] = false
		}
	}
	if object["state"] == nil {
		object["state"] = map[string]any{"values": map[string]any{}}
	}
	return object
}

// appMe is a call's caller as an app's bot or an app acting for someone.
func appMe(call *slackapi.Call) (caller, error) {
	me, ok := call.As.(caller)
	if !ok || me.app == "" {
		return me, slackapi.Refuse("not_allowed_token_type")
	}
	return me, nil
}

// showView keeps a view and has its person's screens draw it.
func (w *web) showView(ctx context.Context, me caller, one store.View, account, how, screen string) (map[string]any, error) {
	one.Hash = newSecret("", 8)
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SaveView(one) }); err != nil {
		return nil, err
	}
	object := w.viewObject(one, me.installation, me.workspace)
	w.live.Send([]string{account}, realtime.Event{"type": "view_" + how, "view": object, "screen": screen})
	return object, nil
}

func encoded(view map[string]any) (text, external string, err error) {
	external, _ = view["external_id"].(string)
	raw, err := json.Marshal(view)
	if err == nil && len(raw) > 250<<10 {
		err = slackapi.Refuse("view_too_large")
	}
	return string(raw), external, err
}

func (w *web) viewsOpen(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.openView(ctx, call, false)
}

func (w *web) viewsPush(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.openView(ctx, call, true)
}

func (w *web) openView(ctx context.Context, call *slackapi.Call, push bool) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	view, err := viewArg(call, "modal")
	if err != nil {
		return nil, err
	}
	did, err := w.apps.takeTrigger(cmpOr(arg(call, "trigger_id"), arg(call, "interactivity_pointer")), me.installation.ID)
	if err != nil {
		return nil, err
	}
	object, err := w.placeView(ctx, me, view, did.user, did.account, did.over, did.screen, push)
	if id, _ := object["id"].(string); err == nil && id != "" && me.function != "" {
		// Opened by a step's function, what is done in it goes to that function.
		err = me.data.Write(ctx, func(writer *store.Writer) error { return writer.ViewOfStep(id, me.function) })
	}
	return slackapi.Result{"view": object}, err
}

// placeView opens a window for someone, over another when pushed.
func (w *web) placeView(ctx context.Context, me caller, view map[string]any, user int64, account, over, screen string, push bool) (map[string]any, error) {
	one := store.View{Installation: me.installation.ID, User: user, Kind: "modal", CreatedAt: w.now().Unix()}
	var err error
	if one.ID, err = ids.Named("V", 10); err != nil {
		return nil, err
	}
	one.Root = one.ID
	if push {
		under, err := me.data.ViewByID(ctx, over)
		if err != nil || under.Closed || under.Installation != me.installation.ID {
			return nil, errors.Join(found(err, "not_found"), slackapi.Refuse("not_found"))
		}
		count, err := me.data.OpenViews(ctx, under.Root)
		if err != nil {
			return nil, err
		}
		if count >= mostViews {
			return nil, slackapi.Refuse("push_limit_reached")
		}
		one.Root, one.Previous = under.Root, under.ID
	}
	if one.View, one.External, err = encoded(view); err != nil {
		return nil, err
	}
	return w.showView(ctx, me, one, account, "opened", screen)
}

// viewsUpdate draws a view anew; with a hash, only while nothing else has
// drawn it since.
func (w *web) viewsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	one, err := store.View{}, error(nil)
	if external := arg(call, "external_id"); external != "" {
		one, err = me.data.ViewByExternal(ctx, me.installation.ID, external)
	} else {
		one, err = me.data.ViewByID(ctx, arg(call, "view_id"))
	}
	if err != nil || one.Installation != me.installation.ID || one.Closed {
		return nil, errors.Join(found(err, "not_found"), slackapi.Refuse("not_found"))
	}
	if hash := arg(call, "hash"); hash != "" && hash != one.Hash {
		return nil, slackapi.Refuse("hash_conflict")
	}
	view, err := viewArg(call, one.Kind)
	if err != nil {
		return nil, err
	}
	object, err := w.redraw(ctx, me, one, view)
	return slackapi.Result{"view": object}, err
}

func (w *web) redraw(ctx context.Context, me caller, one store.View, view map[string]any) (map[string]any, error) {
	var err error
	if one.View, one.External, err = encoded(view); err != nil {
		return nil, err
	}
	accounts, err := me.data.AccountsOf(ctx, []int64{one.User})
	if err != nil {
		return nil, err
	}
	return w.showView(ctx, me, one, accounts[one.User], "updated", "")
}

// viewsPublish draws an app's home for someone.
func (w *web) viewsPublish(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
	if errors.Is(err, store.ErrNotFound) || err == nil && person.Role == "" {
		return nil, &slackapi.Error{Code: "invalid_arguments", Messages: []string{"[ERROR] invalid `user_id`"}}
	}
	if err != nil {
		return nil, err
	}
	view, err := viewArg(call, "home")
	if err != nil {
		return nil, err
	}
	one, err := me.data.HomeView(ctx, me.installation.ID, person.PK)
	if errors.Is(err, store.ErrNotFound) {
		one = store.View{Installation: me.installation.ID, User: person.PK, Kind: "home", CreatedAt: w.now().Unix()}
		if one.ID, err = ids.Named("V", 10); err != nil {
			return nil, err
		}
		one.Root = one.ID
	} else if err != nil {
		return nil, err
	}
	if hash := arg(call, "hash"); hash != "" && one.Hash != "" && hash != one.Hash {
		return nil, slackapi.Refuse("hash_conflict")
	}
	object, err := w.redraw(ctx, me, one, view)
	return slackapi.Result{"view": object}, err
}
