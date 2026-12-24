package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// functionSteps is Slack's functions.workflows.steps.list: the steps of the
// organization's workflows that do a function, each as the workflow has it
// now, and one its published version still has that was taken out of it
// since as deleted. Its app's token asks, or someone who looks after it.
func (w *web) functionSteps(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	one, err := w.functionNamed(ctx, me, call, "function_id", "", "")
	if err != nil {
		return nil, errorsAs(err, "function_not_found", "unknown_function_id")
	}
	if call.Token != nil && !call.Token.Config {
		if me.app != one.app.ID {
			return nil, slackapi.Refuse("access_denied")
		}
	} else if _, _, err := w.looksAfter(ctx, with(call, map[string]any{"function_id": one.id()})); err != nil {
		return nil, err
	}
	only := cmpOr(arg(call, "workflow_id"), arg(call, "workflow"))
	type found struct {
		step    functionStepWire
		updated int64
	}
	steps := []found{}
	look := func(workflow store.Workflow) (bool, error) {
		now, published := workflowdoc.Definition{}, workflowdoc.Definition{}
		_ = json.Unmarshal([]byte(workflow.Draft), &now)
		_ = json.Unmarshal([]byte(workflow.Published), &published)
		seen := []string{}
		for at, definition := range []workflowdoc.Definition{now, published} {
			definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
				app, callback, ok := step.App()
				if !ok || app != one.app.ID || callback != one.callback || slices.Contains(seen, step.ID) {
					return
				}
				seen = append(seen, step.ID)
				inputs := map[string]functionStepInputWire{}
				for name, raw := range step.Inputs {
					var value any
					_ = json.Unmarshal(raw, &value)
					inputs[name] = functionStepInputWire{Value: value}
				}
				steps = append(steps, found{functionStepWire{Title: one.function.Title, WorkflowID: workflow.ID, StepID: step.ID, IsDeleted: at == 1,
					WorkflowVersionCreated: strconv.FormatInt(workflow.UpdatedAt, 10), Inputs: inputs}, workflow.UpdatedAt})
			})
		}
		return true, nil
	}
	if only != "" {
		// One asked of by itself, where it is the organization's.
		workflow, err := me.data.WorkflowByID(ctx, only)
		if err != nil || workflow.Org != me.workspace.Org {
			return nil, slackapi.Refuse("unknown_workflow_id")
		}
		_, _ = look(workflow)
	} else {
		workspaces, err := me.data.Workspaces(ctx)
		if err != nil {
			return nil, err
		}
		// Every one of the organization's, a page at a time.
		for _, place := range workspaces {
			if place.Org == me.workspace.Org {
				if err := me.data.EachWorkflow(ctx, place.ID, look); err != nil {
					return nil, err
				}
			}
		}
	}
	// The last changed first, as the workspace lists them.
	slices.SortStableFunc(steps, func(a, b found) int { return cmp.Compare(b.updated, a.updated) })
	said := make([]functionStepWire, len(steps))
	for at, one := range steps {
		said[at] = one.step
	}
	return slackapi.Answer(functionStepsAnswer{StepsVersions: said}), nil
}

// errorsAs is a refusal by another code.
func errorsAs(err error, code, as string) error {
	if refusal, ok := err.(*slackapi.Error); ok && refusal.Code == code {
		return slackapi.Refuse(as)
	}
	return err
}
