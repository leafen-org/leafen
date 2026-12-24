package messenger

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Dialogs, the Web API's older windows that apps still open (dialog.open): a
// title, up to ten text, textarea and select elements, and a submit label;
// submitted, the app is told dialog_submission and may answer which elements
// are wrong; cancelled, dialog_cancellation when it asked to be. The screen's
// side is the messenger's own apps.dialogs.submit and .cancel.

type openDialog struct {
	installation, account string
	user                  int64
	callback, state       string
	notify                bool
	expires               time.Time
}

var openDialogs = struct {
	mu  sync.Mutex
	all map[string]openDialog
}{all: map[string]openDialog{}}

// dialogKinds are the elements a dialog takes.
var dialogKinds = map[string]bool{"text": true, "textarea": true, "select": true}

func (w *web) registerDialogs(api *slackapi.API) {
	api.Handle(dialogOpenMethod, changing(w.dialogOpen))
	api.Handle(appsDialogsSubmitMethod, changing(w.dialogSubmit))
	api.Handle(appsDialogsCancelMethod, changing(w.dialogCancel))
	api.Handle(appsEventAuthorizationsListMethod, reading(w.eventAuthorizations))
}

// checkDialog says what is wrong with a dialog as Slack's validation_errors
// say it, nil for nothing.
func checkDialog(dialog map[string]any) []string {
	wrong := []string{}
	title, _ := dialog["title"].(string)
	if title == "" || len([]rune(title)) > 24 {
		wrong = append(wrong, "title must be 1 to 24 characters")
	}
	if callback, _ := dialog["callback_id"].(string); callback == "" {
		wrong = append(wrong, "callback_id is required")
	}
	elements, _ := dialog["elements"].([]any)
	if len(elements) == 0 || len(elements) > 10 {
		wrong = append(wrong, "elements must have 1 to 10 items")
	}
	names := map[string]bool{}
	for _, one := range elements {
		element, _ := one.(map[string]any)
		kind, _ := element["type"].(string)
		name, _ := element["name"].(string)
		label, _ := element["label"].(string)
		if !dialogKinds[kind] || name == "" || label == "" || names[name] {
			wrong = append(wrong, "each element needs a type (text, textarea or select), a label and a name of its own")
			break
		}
		names[name] = true
	}
	if len(wrong) == 0 && !dialogShaped(dialog) {
		wrong = append(wrong, "a part is of another kind than its place takes")
	}
	return wrong
}

func (w *web) dialogOpen(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := appMe(call)
	if err != nil {
		return nil, err
	}
	dialog := map[string]any{}
	if given, err := structured(call, "dialog", &dialog); err != nil || !given {
		return nil, slackapi.Refuse("missing_dialog")
	}
	if wrong := checkDialog(dialog); len(wrong) > 0 {
		return nil, &slackapi.Error{Code: "validation_errors", Messages: wrong}
	}
	pressed, err := w.apps.takeTrigger(arg(call, "trigger_id"), me.installation.ID)
	if err != nil {
		if refused, ok := err.(*slackapi.Error); ok && refused.Code == "invalid_trigger_id" {
			return nil, slackapi.Refuse("invalid_trigger")
		}
		return nil, err
	}
	id := newSecret("Dl", 12)
	callback, _ := dialog["callback_id"].(string)
	state, _ := dialog["state"].(string)
	notify, _ := dialog["notify_on_cancel"].(bool)
	openDialogs.mu.Lock()
	now := w.now()
	for key, old := range openDialogs.all {
		if now.After(old.expires) {
			delete(openDialogs.all, key)
		}
	}
	openDialogs.all[id] = openDialog{installation: me.installation.ID, account: pressed.account, user: pressed.user, callback: callback, state: state, notify: notify, expires: now.Add(time.Hour)}
	openDialogs.mu.Unlock()
	w.live.Send([]string{pressed.account}, realtime.Event(slackapi.Fields(dialogOpenEventWire{Type: dialogOpenEvent, DialogID: id, AppID: me.app, Dialog: dialog})))
	return slackapi.Result{}, nil
}

// dialogOf is an open dialog of the caller's, by its ID.
func (w *web) dialogOf(ctx context.Context, call *slackapi.Call) (caller, openDialog, heardBy, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, openDialog{}, heardBy{}, err
	}
	openDialogs.mu.Lock()
	one, ok := openDialogs.all[arg(call, "dialog_id")]
	openDialogs.mu.Unlock()
	if !ok || one.user != me.user.PK {
		return me, one, heardBy{}, slackapi.Refuse("dialog_not_found")
	}
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return me, one, heardBy{}, err
	}
	for _, app := range installed {
		if app.installation.ID == one.installation {
			return me, one, app, nil
		}
	}
	return me, one, heardBy{}, slackapi.Refuse("app_not_installed")
}

func dropDialog(id string) {
	openDialogs.mu.Lock()
	delete(openDialogs.all, id)
	openDialogs.mu.Unlock()
}

// dialogSubmit tells the app what was put in its dialog; its errors, if it
// says some, come back to the window, which stays open.
func (w *web) dialogSubmit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, app, err := w.dialogOf(ctx, call)
	if err != nil {
		return nil, err
	}
	submission := map[string]any{}
	if _, err := structured(call, "submission", &submission); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	payload := w.interaction(me, app, "dialog_submission", "", call)
	delete(payload, "trigger_id")
	payload["callback_id"], payload["state"], payload["submission"] = one.callback, one.state, submission
	payload["action_ts"] = store.TS(w.now().UnixMicro())
	payload["response_url"] = w.origin() + w.apps.newResponse(responding{installation: app.installation.ID, user: me.user.PK, account: me.account.UserID})
	answer, err := w.interact(ctx, app, payload, app.manifest.Settings.Interactivity.URL)
	if err != nil {
		return nil, err
	}
	said := struct {
		Errors []map[string]any `json:"errors"`
	}{}
	if len(answer) > 0 && json.Unmarshal(answer, &said) == nil && len(said.Errors) > 0 {
		return slackapi.Answer(dialogSubmitAnswer{Errors: said.Errors}), nil
	}
	dropDialog(arg(call, "dialog_id"))
	return slackapi.Result{}, nil
}

// dialogCancel closes a dialog, telling the app when it asked to be told.
func (w *web) dialogCancel(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, app, err := w.dialogOf(ctx, call)
	if err != nil {
		return nil, err
	}
	dropDialog(arg(call, "dialog_id"))
	if !one.notify {
		return slackapi.Result{}, nil
	}
	payload := w.interaction(me, app, "dialog_cancellation", "", call)
	delete(payload, "trigger_id")
	payload["callback_id"], payload["state"], payload["action_ts"] = one.callback, one.state, store.TS(w.now().UnixMicro())
	payload["response_url"] = w.origin() + w.apps.newResponse(responding{installation: app.installation.ID, user: me.user.PK, account: me.account.UserID})
	_, err = w.interact(ctx, app, payload, app.manifest.Settings.Interactivity.URL)
	return slackapi.Result{}, err
}
