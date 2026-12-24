package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// What a run of a workflow an app brings says of each of its steps in the app's
// activity, as the Web API's apps.activities.list: when it began
// (workflow_step_started: the step's function, which of how many steps it is,
// and its execution's ID) and how it ended (workflow_step_execution_result:
// Success or Error, and why). A step that waits — a form, an app's function —
// ends when what it waits for comes; a form says it waits as it opens. Each is
// kept to the microsecond, around the lines of the step's function. A step of
// one of the built-in functions says that function begun and ended within it
// (slack_function_lines.go).

// stepping is the step of an app's workflow a run is doing.
type stepping struct {
	Exec     string          `json:"exec"`
	Function string          `json:"function"`
	Name     string          `json:"name"`
	Inputs   json.RawMessage `json:"inputs,omitempty"`
	// Own says the step is one of the app's functions.
	Own bool `json:"own,omitempty"`
	// Step is the step's ID in the run, and Gives what of what it gives its
	// end says.
	Step  string   `json:"step,omitempty"`
	Gives []string `json:"gives,omitempty"`
}

// stepWhy is why a step couldn't be done, as its end says it.
func stepWhy(err error) string {
	said, refusal, bad := &appFailed{}, &slackapi.Error{}, &workflowdoc.Bad{}
	switch {
	case errors.As(err, &said):
		return said.why
	case errors.As(err, &refusal):
		return refusal.Code
	case errors.As(err, &bad):
		return bad.Code
	}
	return "internal_error"
}

// stepBegan keeps that a step of an app's workflow began: its function,
// where it is among the workflow's steps, and its execution — the app's
// function's run, else one of its own; and, of a form, that it waits.
func (engine *workflowEngine) stepBegan(ctx context.Context, data *store.Store, turn *turn, run store.Run, state *runState, step workflowdoc.Step, began time.Time,
	waits bool) {
	app := state.Definition.App
	if app == "" {
		return
	}
	now, inputs := stepping{Step: step.ID}, map[string]any{}
	if owner, callback, own := step.App(); own {
		now.Own, now.Function, now.Name = true, functionID(owner, callback), callback
		if one, err := turn.web.used(ctx, turn.me, owner); err == nil {
			now.Name = cmpOr(one.manifest.Functions[callback].Title, callback)
		}
		if doing, err := data.FunctionRunOf(ctx, run.ID, step.ID); err == nil {
			now.Exec = doing.ID
		}
	} else {
		name := strings.TrimPrefix(step.Type, slackStep)
		if step.Type == "form" {
			name = "open_form"
		}
		line := slackFunctionLineOf(name, appdoc.SlackFunction+name)
		now.Function, now.Name, now.Gives = line.id, line.title, line.gives
		for _, input := range line.inputs {
			if value := turn.in(step, input); value != nil {
				inputs[input] = value
			}
		}
	}
	if told, err := json.Marshal(inputs); err == nil && len(inputs) > 0 {
		now.Inputs = told
	}
	if now.Exec == "" {
		now.Exec, _ = ids.Named("Fx", 11)
	}
	state.Stepping = &now
	at, steps := 1, len(state.Definition.Block(""))
	if len(state.At) > 0 {
		at = state.At[0].Next + 1
	}
	trace, moment := "Tr"+run.ID, began.UnixMicro()
	lines := []store.StepLine{{Kind: "workflow_step_started", Level: "info", Trace: trace, Component: state.Component, At: began.UnixMicro(),
		Payload: map[string]any{"function_id": now.Function, "total_steps": steps, "current_step": at, "function_name": now.Name, "function_execution_id": now.Exec}}}
	if !now.Own {
		lines = append(lines, store.StepLine{Kind: "slack_function_started", Level: "info", Trace: trace, Component: now.Function, At: moment + 1,
			Payload: slackFunctionPayload(&now, false, "")})
		if waits && step.Type == "form" {
			lines = append(lines, store.StepLine{Kind: "workflow_step_execution_result", Level: "info", Trace: trace, Component: state.Component, At: moment + 2,
				Payload: map[string]any{"function_id": now.Function, "exec_outcome": pendingOutcome, "function_name": now.Name, "function_execution_id": now.Exec}})
		}
	}
	_ = data.Write(ctx, func(writer *store.Writer) error {
		for _, line := range lines {
			if err := writer.AddAppStepLine(app, line); err != nil {
				return err
			}
		}
		return nil
	})
}

// stepEnded keeps how the step a run was doing ended — why it couldn't be
// done, "" where it was — and that it is done.
func stepEnded(writer *store.Writer, run store.Run, state *runState, why string, at time.Time) error {
	now, app := state.Stepping, state.Definition.App
	if now == nil || app == "" {
		return nil
	}
	state.Stepping = nil
	outcome, level, trace := "Success", "info", "Tr"+run.ID
	if why != "" {
		outcome, level = "Error", "error"
	}
	payload := map[string]any{"function_id": now.Function, "exec_outcome": outcome, "function_name": now.Name, "function_execution_id": now.Exec}
	inputs := map[string]any{}
	if json.Unmarshal(now.Inputs, &inputs) == nil && len(inputs) > 0 {
		payload["inputs"] = inputs
	}
	if why != "" {
		payload["error"] = why
	} else if gave := stepGave(state.Vars, now.Step, now.Gives); len(gave) > 0 {
		payload["outputs"] = gave
	}
	ended := at.UnixMicro()
	if !now.Own {
		if err := writer.AddAppStepLine(app, store.StepLine{Kind: "slack_function_result", Level: level, Trace: trace, Component: now.Function, At: ended,
			Payload: slackFunctionPayload(now, true, why)}); err != nil {
			return err
		}
		ended++
	}
	return writer.AddAppStepLine(app, store.StepLine{Kind: "workflow_step_execution_result", Level: level, Trace: trace, Component: state.Component, At: ended,
		Payload: payload})
}

// stepOver keeps how the step a run was doing ended, on its own.
func (engine *workflowEngine) stepOver(ctx context.Context, data *store.Store, run store.Run, state *runState, why string) {
	if state.Stepping == nil {
		return
	}
	at := engine.web.now()
	_ = data.Write(context.WithoutCancel(ctx), func(writer *store.Writer) error { return stepEnded(writer, run, state, why, at) })
}
