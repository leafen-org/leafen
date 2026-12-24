package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// Steps apps do in people's workflows (custom steps): an app's manifest says
// them (functions), a workflow holds one as a step of its own, and a run that
// comes to it tells the app (function_executed) and waits until the app says it
// is done (functions.completeSuccess) or that it couldn't
// (functions.completeError).

func (w *web) registerAppSteps(api *slackapi.API) {
	api.Handle("functions.completeSuccess", changing(w.functionsDone(true)))
	api.Handle("functions.completeError", changing(w.functionsDone(false)))
}

// valueKinds are what a parameter's types are among a workflow's values.
var valueKinds = map[string]string{"boolean": workflowdoc.Boolean, "integer": workflowdoc.Number, "number": workflowdoc.Number, "user_id": workflowdoc.User, "channel_id": workflowdoc.Channel,
	"usergroup_id": workflowdoc.Group, "timestamp": workflowdoc.Time, "canvas_id": workflowdoc.Canvas, "list_id": workflowdoc.List}

func valueKind(parameter appdoc.Parameter) string {
	if kind, ok := valueKinds[parameter.Kind()]; ok {
		return kind
	}
	return workflowdoc.Text
}

// appStepObjects are the steps of the apps of a workspace, for whoever makes
// a workflow.
func (w *web) appStepObjects(ctx context.Context, me caller) ([]appStepWire, error) {
	installed, err := w.apps.installed(ctx)
	if err != nil {
		return nil, err
	}
	objects := []appStepWire{}
	described := func(parameters appdoc.Parameters) []appStepParameterWire {
		list := []appStepParameterWire{}
		for _, one := range parameters {
			list = append(list, appStepParameterWire{Name: one.Name, Title: one.Called(), Description: one.Description, Hint: one.Hint, Type: one.Type, ValueType: valueKind(one),
				IsRequired: one.Required})
		}
		return list
	}
	for _, one := range installed {
		if one.installation.Org != me.workspace.Org || !one.installation.Covers(me.workspace.ID) {
			continue
		}
		names := []string{}
		for callback := range one.manifest.Functions {
			names = append(names, callback)
		}
		slices.Sort(names)
		for _, callback := range names {
			// Listed to those its makers and the administrators let use it.
			if !w.usableStep(ctx, me, one.app, callback) {
				continue
			}
			function := one.manifest.Functions[callback]
			objects = append(objects, appStepWire{Type: workflowdoc.AppStep(one.app.ID, callback), AppID: one.app.ID, AppName: one.manifest.Display.Name,
				Image: photoURL(one.bot.Profile), Title: function.Title, Description: function.Description, InputParameters: described(function.Inputs),
				OutputParameters: described(function.Outputs)})
		}
	}
	return objects, nil
}

// checkAppSteps says what keeps a workflow's steps of apps from being done:
// an app that is gone, or something it must be told that isn't said.
func (w *web) checkAppSteps(ctx context.Context, me caller, definition workflowdoc.Definition) error {
	var wrong error
	definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		app, callback, ok := step.App()
		if !ok || wrong != nil {
			return
		}
		one, err := w.used(ctx, me, app)
		function, there := one.manifest.Functions[callback]
		if err != nil || !there {
			wrong = &workflowdoc.Bad{Step: step.ID, Code: "app_not_installed", Detail: app}
			return
		}
		for _, parameter := range function.Inputs {
			if parameter.Required && strings.TrimSpace(step.Word(parameter.Name)) == "" {
				wrong = &workflowdoc.Bad{Step: step.ID, Code: "missing_input", Detail: parameter.Name}
				return
			}
		}
	})
	return wrong
}

// typed is what a step says of a parameter, as the app reads its type; nil
// for nothing said.
func (turn *turn) typed(step workflowdoc.Step, parameter appdoc.Parameter) any {
	value := turn.value(step, parameter.Name)
	words := strings.TrimSpace(value.Words())
	if words == "" {
		return nil
	}
	switch valueKind(parameter) {
	case workflowdoc.Boolean:
		return words == "true"
	case workflowdoc.Number, workflowdoc.Time:
		if number, ok := value.Is.(float64); ok {
			return number
		}
		if number, err := strconv.ParseFloat(words, 64); err == nil {
			return number
		}
		return nil
	case workflowdoc.User, workflowdoc.Channel, workflowdoc.Group, workflowdoc.Canvas, workflowdoc.List:
		if ids := value.IDs(); len(ids) > 0 {
			return ids[0]
		}
		return nil
	}
	if parameter.Kind() == "array" || parameter.Kind() == "object" || parameter.Kind() == "rich_text" {
		var given any
		if json.Unmarshal([]byte(words), &given) == nil {
			return given
		}
		if parameter.Kind() == "array" {
			return value.IDs()
		}
	}
	return words
}

// stepToken is how long the token an app is given for one step works.
const stepToken = 24 * time.Hour

// app has an app do a step: it is told once the run is kept waiting for it.
func (turn *turn) app(ctx context.Context, step workflowdoc.Step, app, callback string) (*wait, error) {
	one, err := turn.web.used(ctx, turn.me, app)
	if err != nil {
		return nil, err
	}
	function, ok := one.manifest.Functions[callback]
	if !ok {
		return nil, slackapi.Refuse("app_not_installed")
	}
	hosted := one.manifest.Hosted()
	if one.manifest.Settings.Events.URL == "" && !one.app.Socket && !hosted {
		return nil, slackapi.Refuse("app_not_listening")
	}
	inputs := map[string]any{}
	if turn.state.Definition.App != "" {
		if inputs, err = turn.appInputs(ctx, one, step, function); err != nil {
			return nil, err
		}
		function.Inputs = nil
	}
	for _, parameter := range function.Inputs {
		if value := turn.typed(step, parameter); value != nil {
			inputs[parameter.Name] = value
		} else if parameter.Required {
			return nil, &workflowdoc.Bad{Step: step.ID, Code: "missing_input", Detail: parameter.Name}
		}
	}
	// The words it is handed name no channel its bot doesn't read, whoever's
	// workflow it is a step of.
	named, err := namedTo(ctx, turn.me.data.WithinInstallation(one.installation), one.installation.BotUser, inputs)
	if err != nil {
		return nil, err
	}
	inputs = named
	told, err := json.Marshal(inputs)
	if err != nil {
		return nil, err
	}
	doing := store.FunctionRun{Run: turn.run.ID, Step: step.ID, App: app, Callback: callback, Inputs: string(told)}
	if doing.ID, err = ids.Named("Fx", 11); err != nil {
		return nil, err
	}
	if err := turn.me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddFunctionRun(doing, turn.web.now()); err != nil || !hosted {
			return err
		}
		// Its code runs from now until it ends: a server that stops in the midst of it fails the step as it starts again.
		return writer.HostedRunning(doing.ID)
	}); err != nil {
		return nil, err
	}
	// The app has as long as its step's token works to answer; past it, or
	// once it can't be told, the step fails (failedTelling).
	return &wait{due: turn.web.now().Add(stepToken).Unix(), bounded: true, then: func(ctx context.Context) {
		token, err := turn.web.functionToken(ctx, turn.me.data, one, doing.ID)
		if err != nil {
			return
		}
		event := realtime.Event{"type": "function_executed", "function": functionObject(one, callback), "inputs": inputs, "function_execution_id": doing.ID,
			"workflow_execution_id": "Wx" + turn.run.ID, "event_ts": store.TS(turn.web.now().UnixMicro()), "bot_access_token": token}
		if hosted {
			// The function runs on the server, in place of the app being told.
			turn.web.runHostedStep(one, doing, event, token)
			return
		}
		turn.web.apps.tell(ctx, one, event, one.bot.ID, true)
	}}, nil
}

func functionObject(one heardBy, callback string) map[string]any {
	function := one.manifest.Functions[callback]
	described := func(parameters appdoc.Parameters) []appdoc.Parameter {
		return append([]appdoc.Parameter{}, parameters...)
	}
	return map[string]any{"id": functionID(one.app.ID, callback), "callback_id": callback, "title": function.Title, "description": function.Description, "type": "app", "app_id": one.app.ID,
		"input_parameters": described(function.Inputs), "output_parameters": described(function.Outputs), "date_created": one.installation.InstalledAt, "date_updated": one.installation.InstalledAt, "date_deleted": 0}
}

// functionToken makes a token an app may use for one step: its bot's, for a
// while, until the step is done.
func (w *web) functionToken(ctx context.Context, data *store.Store, one heardBy, doing string) (string, error) {
	token := newSecret("xwfp-", 32)
	return token, data.Write(ctx, func(writer *store.Writer) error {
		return writer.AddToken(token, store.Token{Kind: "bot", App: one.app.ID, Installation: one.installation.ID, User: one.installation.BotUser, Scopes: one.installation.BotScopes,
			Expires: w.now().Add(stepToken).Unix(), Function: doing}, w.now())
	})
}

// functionData is what an app is told of the step a message or a window of
// its came from, nil for none.
func (w *web) functionData(ctx context.Context, data *store.Store, one heardBy, doing string) map[string]any {
	step, err := data.FunctionRunByID(ctx, doing)
	if err != nil || step.App != one.app.ID || step.EndedAt != 0 {
		return nil
	}
	token, err := w.functionToken(ctx, data, one, doing)
	if err != nil {
		return nil
	}
	return map[string]any{"function_data": map[string]any{"execution_id": step.ID, "function": map[string]any{"callback_id": step.Callback}, "inputs": json.RawMessage(step.Inputs)}, "bot_access_token": token}
}

// functionsDone takes an app's word that a step is done, with what it gives,
// or that it couldn't be, with why.
func (w *web) functionsDone(well bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := appMe(call)
		if err != nil {
			return nil, err
		}
		doing, err := me.data.FunctionRunByID(ctx, arg(call, "function_execution_id"))
		if err != nil || doing.App != me.app {
			return nil, errors.Join(found(err, "function_execution_not_found"), slackapi.Refuse("function_execution_not_found"))
		}
		if doing.EndedAt != 0 {
			return nil, slackapi.Refuse("function_execution_already_completed")
		}
		one, err := w.used(ctx, me, me.app)
		if err != nil {
			return nil, err
		}
		outputs := map[string]any{}
		if given, err := structured(call, "outputs", &outputs); err != nil || well && !given && len(one.manifest.Functions[doing.Callback].Outputs) > 0 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		why := strings.TrimSpace(arg(call, "error"))
		if !well && why == "" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		for _, parameter := range one.manifest.Functions[doing.Callback].Outputs {
			if outputs[parameter.Name] == nil && parameter.Required && well {
				return nil, &slackapi.Error{Code: "parameter_validation_failed", Detail: parameter.Name}
			}
		}
		err = w.workflows.appDone(ctx, me, doing, func(state *runState) error {
			if !well {
				return &appFailed{why: shortened(why, 500)}
			}
			for _, parameter := range one.manifest.Functions[doing.Callback].Outputs {
				value := outputs[parameter.Name]
				if value == nil {
					continue
				}
				kind := valueKind(parameter)
				if state.Definition.App != "" {
					// Its own workflow's steps take it as it is.
					kind = workflowdoc.Raw
				}
				if kind == workflowdoc.Text {
					if _, ok := value.(string); !ok {
						encoded, _ := json.Marshal(value)
						value = string(encoded)
					}
				}
				state.Vars[doing.Step+"."+parameter.Name] = workflowdoc.Value{Type: kind, Is: value}
			}
			return nil
		})
		return slackapi.Result{}, err
	}
}

// appFailed is an app's word that it couldn't do a step.
type appFailed struct{ why string }

func (failure *appFailed) Error() string { return failure.why }

func shortened(text string, most int) string {
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most]) + "…"
	}
	return text
}

// appDone goes on with a run whose step an app is done with, or ends it.
func (engine *workflowEngine) appDone(ctx context.Context, me caller, doing store.FunctionRun, take func(*runState) error) error {
	var failure *appFailed
	var run store.Run
	state := runState{}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if run, _, err = writer.TakeRun(doing.Run, doing.Step); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(run.State), &state); err != nil {
			return err
		}
		if at, there := state.next(); !there || at.ID != doing.Step {
			return store.ErrNotFound
		}
		if err := writer.EndFunctionRun(doing.ID, engine.web.now()); err != nil {
			return err
		}
		state.Bounded = ""
		if err := take(&state); errors.As(err, &failure) {
			// Its app's activity says why (apps.activities.list), and how its step ended.
			return errors.Join(stepEnded(writer, run, &state, failure.why, engine.web.now()), writer.FunctionRunFailed(doing.ID, failure.why))
		} else if err != nil {
			return err
		}
		state.Vars[doing.Step+".ended"] = workflowdoc.Value{Type: workflowdoc.Time, Is: float64(engine.web.now().Unix())}
		state.passed()
		if err := stepEnded(writer, run, &state, "", engine.web.now()); err != nil {
			return err
		}
		return engine.keep(writer, &run, state)
	})
	if errors.Is(err, store.ErrNotFound) {
		// The run was stopped, or is still on its way to waiting: the app
		// that answers at once asks again.
		return slackapi.Refuse("function_execution_not_found")
	}
	if err != nil {
		return err
	}
	if failure != nil {
		workflow, err := me.data.WorkflowByID(ctx, run.Workflow)
		if err != nil {
			return err
		}
		engine.end(ctx, me.data, workflow, &run, state, "failed", &failed{doing.Step, failure})
		return nil
	}
	engine.goOn(doing.Run)
	return nil
}

// failedTelling fails the step an app was never told of, its telling given
// up, with why.
func (engine *workflowEngine) failedTelling(ctx context.Context, data *store.Store, execution, why string) {
	doing, err := data.FunctionRunByID(ctx, execution)
	if err != nil || doing.EndedAt != 0 {
		return
	}
	_ = engine.appDone(ctx, caller{data: data, itself: true}, doing, func(*runState) error {
		return &appFailed{why: "The app couldn't be told of its step (" + why + ")."}
	})
}
