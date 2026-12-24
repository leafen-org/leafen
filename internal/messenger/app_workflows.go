package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/fillbound"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// The workflows an app brings, run by the workflows' own engine
// (workflow_engine.go): each of its triggers is a workflow whose steps are
// the app's functions and the built-in ones (app_workflow_steps.go). What its
// steps do is done as the app's bot, which reaches no further than the app
// does.

// slackStep begins the type of a step that is one of the built-in functions.
const slackStep = "slack:"

// triggerKinds are what starts a workflow, by an app's kinds of triggers.
var triggerKinds = map[string]string{appdoc.TriggerLink: workflowdoc.Link, appdoc.TriggerSchedule: workflowdoc.Schedule, appdoc.TriggerHook: workflowdoc.Webhook, appdoc.TriggerOnEvent: "event"}

// appDefinition is one of an app's workflows as the engine runs it, started
// by one of its triggers.
func appDefinition(app string, manifest appdoc.Manifest, trigger appdoc.Trigger) (workflowdoc.Definition, error) {
	workflow := manifest.Workflows[trigger.Callback()]
	definition := workflowdoc.Definition{App: app, Trigger: workflowdoc.Trigger{Type: triggerKinds[trigger.Type]}, Inputs: map[string]json.RawMessage{}}
	for _, one := range workflow.Inputs {
		if given := trigger.Inputs[one.Name].Value; len(given) > 0 {
			definition.Inputs[one.Name] = given
		} else if len(one.Default) > 0 {
			definition.Inputs[one.Name] = one.Default
		}
	}
	for _, one := range workflow.Steps {
		step := workflowdoc.Step{ID: one.ID, Inputs: one.Inputs}
		callback, own := strings.CutPrefix(one.Function, appdoc.OwnFunction)
		switch name := strings.TrimPrefix(one.Function, appdoc.SlackFunction); {
		case own:
			step.Type = workflowdoc.AppStep(app, callback)
		case name == "open_form":
			form, err := formStep(one)
			if err != nil {
				return definition, err
			}
			step = form
		default:
			step.Type = slackStep + name
			if buttons := buttonsIn(one.Inputs["interactive_blocks"]); len(buttons) > 0 {
				kept, err := json.Marshal(buttons)
				if err != nil {
					return definition, err
				}
				step.Inputs = map[string]json.RawMessage{"buttons": kept}
				for name, raw := range one.Inputs {
					step.Inputs[name] = raw
				}
			}
		}
		definition.Steps = append(definition.Steps, step)
	}
	return definition, nil
}

// buttonsIn are the buttons some blocks hold, in their order, each known to
// the run by its place (b0, b1 …): those that only open an address too.
func buttonsIn(raw json.RawMessage) []workflowdoc.Button {
	var blocks []any
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	buttons := []workflowdoc.Button{}
	eachButton(blocks, func(element map[string]any, _ string) {
		words, _ := element["text"].(map[string]any)
		label, _ := words["text"].(string)
		address, _ := element["url"].(string)
		buttons = append(buttons, workflowdoc.Button{ID: fmt.Sprintf("b%d", len(buttons)), Label: label, URL: address})
	})
	return buttons
}

// eachButton goes over the buttons of some blocks' actions, with their
// block's ID.
func eachButton(blocks []any, look func(element map[string]any, block string)) {
	for _, one := range blocks {
		block, _ := one.(map[string]any)
		if block["type"] != "actions" {
			continue
		}
		id, _ := block["block_id"].(string)
		elements, _ := block["elements"].([]any)
		for _, inner := range elements {
			if element, ok := inner.(map[string]any); ok && element["type"] == "button" {
				look(element, id)
			}
		}
	}
}

// appBegins puts in a new run what its trigger tells the app's workflow:
// each input with what happened (data) in the places that name it — as
// much as fillbound.Most of all, past which its first step fails.
func appBegins(state *runState, data, given map[string]any, now time.Time) {
	root := map[string]any{"data": data, "event_timestamp": float64(now.Unix())}
	budget := &fillbound.Budget{}
	for name, raw := range state.Definition.Inputs {
		filled, fits := appdoc.FillWithin(raw, func(named string) any {
			return appdoc.Within(root, strings.Split(named, "."))
		}, budget)
		state.Vars["inputs."+name] = workflowdoc.Value{Type: workflowdoc.Raw, Is: filled}
		state.Overfilled = state.Overfilled || !fits
	}
	for name, value := range given {
		state.Vars["inputs."+name] = workflowdoc.Value{Type: workflowdoc.Raw, Is: value}
	}
}

// doneBy is the interactivity a step hands on: who did what it waited for. An
// app's function is given with it what opens a window for them (pointed).
func doneBy(person any) any {
	if person == nil {
		return nil
	}
	return map[string]any{"interactor": map[string]any{"id": person, "secret": ""}, "interactivity_pointer": ""}
}

// named is what a step of an app's workflow names: an input of the workflow,
// or what a step before gave.
func (state *runState) named(name string) any {
	parts := strings.Split(name, ".")
	if parts[0] == "inputs" && len(parts) > 1 {
		return appdoc.Within(state.Vars["inputs."+parts[1]].Is, parts[2:])
	}
	if parts[0] != "steps" || len(parts) < 3 {
		return nil
	}
	id, output, path := parts[1], parts[2], parts[3:]
	step := workflowdoc.Step{}
	state.Definition.Walk(func(one workflowdoc.Step, _ []workflowdoc.Step) {
		if one.ID == id {
			step = one
		}
	})
	if given, ok := state.Vars[id+"."+output]; ok && step.Type != "form" {
		return appdoc.Within(given.Is, path)
	}
	switch output {
	case "fields":
		return appdoc.Within(state.fields(step), path)
	case "submit_user":
		return state.Vars[id+".user"].Is
	case "timestamp_started":
		return state.Vars[id+".started"].Is
	case "timestamp_completed":
		return state.Vars[id+".ended"].Is
	case "interactivity":
		return appdoc.Within(doneBy(state.Vars[id+".user"].Is), path)
	}
	return nil
}

// appTurn makes ready to go on with a run of an app's workflow: the app must
// still be installed where it runs, and its steps are done as its bot.
func (engine *workflowEngine) appTurn(ctx context.Context, data *store.Store, workflow store.Workflow, run *store.Run, state *runState) (*turn, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == workflow.Workspace })
	if at < 0 {
		return nil, slackapi.Refuse("team_not_found")
	}
	one, err := engine.web.installedIn(ctx, workspaces[at], workflow.App)
	if err != nil {
		return nil, err
	}
	bot := store.User{PK: one.installation.BotUser, ID: one.bot.ID}
	me := caller{data: data.WithinInstallation(one.installation), itself: true, user: bot, workspace: workspaces[at], app: one.app.ID, bot: one.installation.Bot, installation: one.installation}
	return &turn{web: engine.web, me: me, bot: bot, workflow: workflow, run: run, state: state}, nil
}

// appInputs are what a function of an app's is told in one of its workflows'
// steps, what each names in its place.
func (turn *turn) appInputs(ctx context.Context, one heardBy, step workflowdoc.Step, function appdoc.Function) (map[string]any, error) {
	inputs, budget := map[string]any{}, &fillbound.Budget{}
	for _, parameter := range function.Inputs {
		raw, given := step.Inputs[parameter.Name]
		if !given {
			raw = parameter.Default
		}
		value, fits := appdoc.FillWithin(raw, turn.state.named, budget)
		if !fits {
			return nil, slackapi.Refuse("values_too_long")
		}
		switch parameter.Kind() {
		case "interactivity":
			value = turn.pointed(ctx, one, value)
		case appdoc.Credential:
			if given {
				kept, err := turn.credential(ctx, one, step, parameter)
				if err != nil {
					return nil, err
				}
				value = kept
			}
		}
		if value == nil {
			if parameter.Required {
				return nil, &workflowdoc.Bad{Step: step.ID, Code: "missing_input", Detail: parameter.Name}
			}
			continue
		}
		inputs[parameter.Name] = value
	}
	return inputs, nil
}

// pointed gives the app what opens a window for whoever did what a step
// hands on (interactivity_pointer), for as long as a press's does.
func (turn *turn) pointed(ctx context.Context, one heardBy, value any) any {
	id, _ := appdoc.Within(value, []string{"interactor", "id"}).(string)
	person, err := turn.me.data.PersonByID(ctx, turn.me.workspace, id)
	if id == "" || err != nil {
		return nil
	}
	pointer := turn.web.apps.newTrigger(trigger{user: person.PK, account: person.AccountID, installation: one.installation.ID})
	return map[string]any{"interactor": map[string]any{"id": id, "secret": ""}, "interactivity_pointer": pointer}
}

// linkData is what opening an app's link tells its workflow.
func linkData(person, channel, location string, now time.Time) map[string]any {
	data := map[string]any{"user_id": person, "interactivity": doneBy(person), "event_timestamp": float64(now.Unix())}
	if channel != "" {
		data["channel_id"] = channel
	}
	if location != "" {
		data["location"] = location
	}
	return data
}

// givenInputs are the inputs whoever opens a link gives it, of those the app
// left to them (customizable).
func givenInputs(call *slackapi.Call, workflow store.Workflow) (map[string]any, error) {
	trigger, given, kept := appdoc.Trigger{}, map[string]any{}, map[string]any{}
	if err := json.Unmarshal([]byte(workflow.AppTrigger), &trigger); err != nil {
		return nil, err
	}
	if _, err := structured(call, "inputs", &given); err != nil {
		return nil, slackapi.Refuse("invalid_trigger_inputs")
	}
	for name, input := range trigger.Inputs {
		value, ok := given[name]
		if !input.Customizable {
			continue
		}
		if text, words := value.(string); !ok || !words || text == "" || len(text) > 4000 {
			return nil, &slackapi.Error{Code: "invalid_trigger_inputs", Detail: name}
		}
		kept[name] = value
	}
	return kept, nil
}

// hookPasses reads a web request's body as what happened for an app's trigger:
// flat; and whether its filter holds for it.
func hookPasses(workflow store.Workflow, given map[string]any) (bool, error) {
	for _, value := range given {
		switch value.(type) {
		case map[string]any, []any:
			return false, errors.New("parameter_validation_failed")
		}
	}
	trigger := appdoc.Trigger{}
	if err := json.Unmarshal([]byte(workflow.AppTrigger), &trigger); err != nil {
		return false, err
	}
	if trigger.Webhook == nil {
		return true, nil
	}
	return trigger.Webhook.Filter.Passes(func(name string) any {
		return appdoc.Within(map[string]any{"data": given}, strings.Split(name, "."))
	}), nil
}

// appDue is when a schedule of an app's starts its workflow after now, and
// what it tells it: whose trigger it is.
func appDue(ctx context.Context, data *store.Store, workflow store.Workflow, now time.Time) (time.Time, map[string]any) {
	trigger := appdoc.Trigger{}
	if json.Unmarshal([]byte(workflow.AppTrigger), &trigger) != nil || trigger.Schedule == nil {
		return time.Time{}, nil
	}
	told := map[string]any{"event_timestamp": float64(now.Unix())}
	place := store.Workspace{ID: workflow.Workspace, Org: workflow.Org}
	if people, err := data.PeopleByPK(ctx, place, []int64{workflow.CreatedBy}); err == nil {
		told["user_id"] = people[workflow.CreatedBy].ID
	}
	return trigger.Schedule.Next(now), told
}
