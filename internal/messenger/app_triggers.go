package messenger

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What starts the workflows an app brings, as Slack's workflows.triggers.*:
// the app makes a trigger as it runs, by its bot's token (triggers:write) —
// a link people open, a schedule, something that happens where its bot is, a
// web request — and changes it and lets it go by its ID (Ft…). Whoever looks
// after the app does so too, by a configuration token. Each trigger is kept
// as a workflow of its own that runs as the app (app_workflows.go).

func (w *web) registerAppTriggers(api *slackapi.API) {
	api.Handle(workflowsTriggersCreateMethod, changing(w.triggersCreate))
	api.Handle(workflowsTriggersUpdateMethod, changing(w.triggersUpdate))
	api.Handle(workflowsTriggersDeleteMethod, changing(w.triggersDelete))
	api.Handle(workflowsTriggersListMethod, reading(w.triggersList))
	api.Handle(workflowsTriggersPermissionsListMethod, reading(w.triggerReachList))
	api.Handle(workflowsTriggersPermissionsSetMethod, changing(w.triggerReachChange("set")))
	api.Handle(workflowsTriggersPermissionsAddMethod, changing(w.triggerReachChange("add")))
	api.Handle(workflowsTriggersPermissionsRemoveMethod, changing(w.triggerReachChange("remove")))
}

// installedIn is an app as it is installed for a workspace.
func (w *web) installedIn(ctx context.Context, workspace store.Workspace, app string) (heardBy, error) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return heardBy{}, err
	}
	for _, one := range installed {
		if one.app.ID == app && one.installation.Org == workspace.Org && one.installation.Covers(workspace.ID) {
			return one, nil
		}
	}
	return heardBy{}, slackapi.Refuse("app_not_installed")
}

// triggering is the app a call makes or changes triggers of: its token's
// own, or the one it names, by someone who looks after it.
func (w *web) triggering(ctx context.Context, call *slackapi.Call) (caller, heardBy, error) {
	if call.Token != nil && !call.Token.Config {
		me, err := appMe(call)
		if err != nil {
			return me, heardBy{}, err
		}
		one, err := w.installedIn(ctx, me.workspace, me.app)
		return me, one, err
	}
	if arg(call, "app_id") == "" {
		call.Args["app_id"] = arg(call, "workflow_app_id")
	}
	if data := w.service.Data(); arg(call, "app_id") == "" && data != nil {
		if workflow, err := data.WorkflowByLink(ctx, arg(call, "trigger_id")); err == nil {
			call.Args["app_id"] = workflow.App
		}
	}
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return me, heardBy{}, err
	}
	one, err := w.installedIn(ctx, me.workspace, app.ID)
	return me, one, err
}

// trigger is the trigger a call names, of the app it may change those of.
func (w *web) trigger(ctx context.Context, call *slackapi.Call) (caller, heardBy, store.Workflow, error) {
	me, one, err := w.triggering(ctx, call)
	if err != nil {
		return me, one, store.Workflow{}, err
	}
	workflow, err := me.data.WorkflowByLink(ctx, arg(call, "trigger_id"))
	if err != nil {
		return me, one, workflow, found(err, "trigger_not_found")
	}
	if workflow.App != one.app.ID || workflow.Workspace != me.workspace.ID {
		return me, one, workflow, slackapi.Refuse("trigger_not_found")
	}
	return me, one, workflow, nil
}

// triggerGiven is the trigger a call describes, whole, looked over with the
// app's manifest at hand.
func (w *web) triggerGiven(ctx context.Context, me caller, one heardBy, call *slackapi.Call) (appdoc.Trigger, error) {
	trigger := appdoc.Trigger{Type: arg(call, "type"), Name: arg(call, "name"), Description: arg(call, "description"), Workflow: arg(call, "workflow")}
	for name, into := range map[string]any{"inputs": &trigger.Inputs, "shortcut": &trigger.Shortcut, "schedule": &trigger.Schedule, "event": &trigger.Event, "webhook": &trigger.Webhook} {
		if _, err := structured(call, name, into); err != nil {
			return trigger, slackapi.Refuse("invalid_trigger_config")
		}
	}
	if problems := one.manifest.CheckTrigger(trigger, w.now()); len(problems) > 0 {
		return trigger, badTrigger(problems)
	}
	if trigger.Event != nil {
		if err := w.mayHear(ctx, me, one, *trigger.Event); err != nil {
			return trigger, err
		}
	}
	return trigger, nil
}

// badTrigger refuses a trigger under the name the Web API has for what is wrong
// with it first, saying each thing and where it is.
func badTrigger(problems []appdoc.Problem) error {
	refusal := &slackapi.Error{Code: "invalid_trigger_config"}
	for _, problem := range problems {
		refusal.Messages = append(refusal.Messages, "[ERROR] "+problem.Message+" [json-pointer:"+problem.Pointer+"]")
	}
	switch first := problems[0].Pointer; {
	case first == "/workflow":
		refusal.Code = "workflow_not_found"
	case first == "/type":
		refusal.Code = "invalid_trigger_type"
	case first == "/event/event_type":
		refusal.Code = "invalid_trigger_event_type"
	case strings.HasPrefix(first, "/inputs"):
		refusal.Code = "invalid_trigger_inputs"
	}
	return refusal
}

// triggered puts a trigger in a workflow's record: its name and words, what
// runs, and when its schedule first starts it.
func (w *web) triggered(one heardBy, trigger appdoc.Trigger, workflow *store.Workflow) (int64, error) {
	definition, err := appDefinition(one.app.ID, one.manifest, trigger)
	if err != nil {
		return 0, err
	}
	runs, err := json.Marshal(definition)
	if err != nil {
		return 0, err
	}
	said, err := json.Marshal(trigger)
	if err != nil {
		return 0, err
	}
	workflow.Title, workflow.About, workflow.Published = strings.TrimSpace(trigger.Name), trigger.Description, string(runs)
	workflow.App, workflow.AppWorkflow, workflow.AppTrigger, workflow.UpdatedAt = one.app.ID, trigger.Callback(), string(said), w.now().Unix()
	if trigger.Type != appdoc.TriggerSchedule {
		return 0, nil
	}
	if next := trigger.Schedule.Next(w.now()); !next.IsZero() {
		return next.Unix(), nil
	}
	return 0, nil
}

func (w *web) triggersCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.triggering(ctx, call)
	if err != nil {
		return nil, err
	}
	if one.installation.BotUser == 0 {
		return nil, slackapi.Refuse("not_allowed_token_type")
	}
	trigger, err := w.triggerGiven(ctx, me, one, call)
	if err != nil {
		return nil, err
	}
	workflow := store.Workflow{Org: me.workspace.Org, Workspace: me.workspace.ID, Bot: one.installation.BotUser, CreatedBy: me.user.PK, CreatedAt: w.now().Unix()}
	for prefix, into := range map[string]*string{"Wf": &workflow.ID, "Ft": &workflow.Link} {
		if *into, err = ids.Named(prefix, map[string]int{"Wf": 10, "Ft": 10}[prefix]); err != nil {
			return nil, err
		}
	}
	if workflow.Secret, err = hookSecret(me.data); err != nil {
		return nil, err
	}
	next, err := w.triggered(one, trigger, &workflow)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.NewAppWorkflow(workflow, next) }); err != nil {
		return nil, err
	}
	w.triggersChanged(ctx, me)
	return slackapi.Answer(workflowTriggerAnswer{Trigger: w.triggerObject(one, workflow)}), nil
}

// triggersUpdate changes a trigger whole: what isn't given again is gone. What
// kind it is stays, as its link or address is given out.
func (w *web) triggersUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, workflow, err := w.trigger(ctx, call)
	if err != nil {
		return nil, err
	}
	trigger, err := w.triggerGiven(ctx, me, one, call)
	if err != nil {
		return nil, err
	}
	was := appdoc.Trigger{}
	if json.Unmarshal([]byte(workflow.AppTrigger), &was) == nil && was.Type != trigger.Type {
		return nil, slackapi.Refuse("invalid_trigger_type")
	}
	next, err := w.triggered(one, trigger, &workflow)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SaveAppWorkflow(workflow, next) }); err != nil {
		return nil, err
	}
	w.triggersChanged(ctx, me)
	return slackapi.Answer(workflowTriggerAnswer{Trigger: w.triggerObject(one, workflow)}), nil
}

func (w *web) triggersDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, workflow, err := w.trigger(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.DeleteWorkflow(workflow.ID, w.now()) }); err != nil {
		return nil, err
	}
	w.triggersChanged(ctx, me)
	return slackapi.Result{}, nil
}

// triggersList are an app's triggers in the workspace, the last made first.
func (w *web) triggersList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, err := w.triggering(ctx, call)
	if err != nil {
		return nil, err
	}
	all, err := me.data.AppWorkflows(ctx, one.app.ID, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	kept := []store.Workflow{}
	for _, workflow := range all {
		if flag(call, "is_owner") && workflow.CreatedBy != me.user.PK || flag(call, "is_published") && workflow.Published == "" {
			continue
		}
		kept = append(kept, workflow)
	}
	most := 100
	if given, err := strconv.Atoi(arg(call, "limit")); err == nil && given > 0 {
		most = min(given, 1000)
	}
	from, _ := strconv.Atoi(arg(call, "cursor"))
	from = min(max(from, 0), len(kept))
	triggers, next := []triggerWire{}, ""
	for _, workflow := range kept[from:min(from+most, len(kept))] {
		triggers = append(triggers, w.triggerObject(one, workflow))
	}
	if from+most < len(kept) {
		next = strconv.Itoa(from + most)
	}
	return slackapi.Answer(workflowTriggersAnswer{Triggers: triggers, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// triggersChanged has the events' triggers read anew, and the workspace's
// screens the workflows they may start.
func (w *web) triggersChanged(ctx context.Context, me caller) {
	w.apps.forget()
	w.announceWorkflows(ctx, me)
}

// triggersAnew has an app's workflows run as its manifest says them now, and
// lets go of the triggers of those it no longer brings.
func (w *web) triggersAnew(ctx context.Context, data *store.Store, app store.App, manifest appdoc.Manifest) error {
	all, err := data.AppWorkflows(ctx, app.ID, "")
	if err != nil || len(all) == 0 {
		return err
	}
	return data.Write(ctx, func(writer *store.Writer) error {
		for _, workflow := range all {
			trigger := appdoc.Trigger{}
			if json.Unmarshal([]byte(workflow.AppTrigger), &trigger) != nil || manifest.Workflows[workflow.AppWorkflow].Title == "" {
				if err := writer.DeleteWorkflow(workflow.ID, w.now()); err != nil {
					return err
				}
				continue
			}
			was := workflow.NextAt
			if _, err := w.triggered(heardBy{app: app, manifest: manifest}, trigger, &workflow); err != nil {
				return err
			}
			if err := writer.SaveAppWorkflow(workflow, was); err != nil {
				return err
			}
		}
		return nil
	})
}

// triggerObject is a trigger as the Web API answers it.
func (w *web) triggerObject(one heardBy, workflow store.Workflow) triggerWire {
	trigger := appdoc.Trigger{}
	_ = json.Unmarshal([]byte(workflow.AppTrigger), &trigger)
	brought := one.manifest.Workflows[workflow.AppWorkflow]
	inputs, gives := map[string]triggerInputWire{}, map[string]triggerValueWire{}
	for name, input := range trigger.Inputs {
		if input.Customizable {
			inputs[name] = triggerInputWire{Customizable: true}
		} else {
			value := input.Value
			inputs[name] = triggerInputWire{Value: &value}
		}
	}
	for name, kind := range triggerGives(trigger) {
		gives["{{"+name+"}}"] = triggerValueWire{Type: kind, Name: name[strings.LastIndex(name, ".")+1:]}
	}
	icon := photoURL(one.bot.Profile)
	object := triggerWire{ID: workflow.Link, Type: trigger.Type, Name: workflow.Title, Description: workflow.About, Inputs: inputs, Outputs: gives, AvailableData: gives,
		DateCreated: workflow.CreatedAt, DateUpdated: workflow.UpdatedAt,
		Workflow: triggerWorkflowWire{ID: functionID(one.app.ID, workflow.AppWorkflow), WorkflowID: workflow.ID, CallbackID: workflow.AppWorkflow, Title: brought.Title,
			Description: brought.Description, Type: "workflow", InputParameters: append([]appdoc.Parameter{}, brought.Inputs...), OutputParameters: []any{}, AppID: one.app.ID,
			App:         triggerAppWire{ID: one.app.ID, Name: one.manifest.Display.Name, Icons: triggerAppIconsWire{Image32: icon, Image48: icon, Image64: icon, Image72: icon}},
			DateCreated: one.app.CreatedAt, DateUpdated: one.app.UpdatedAt}}
	switch trigger.Type {
	case appdoc.TriggerLink:
		object.ShortcutURL, object.Shortcut = w.origin()+Prefix+"shortcuts/"+workflow.Link, trigger.Shortcut
	case appdoc.TriggerHook:
		address := ""
		if path := w.hookPath(workflow); path != "" {
			address = w.origin() + path
		}
		object.WebhookURL = &address
		if trigger.Webhook != nil {
			object.Filter = trigger.Webhook.Filter
		}
	case appdoc.TriggerSchedule:
		object.Schedule = trigger.Schedule
	case appdoc.TriggerOnEvent:
		object.EventType, object.Event, object.Filter = trigger.Event.Type, trigger.Event, trigger.Event.Filter
	}
	return object
}
