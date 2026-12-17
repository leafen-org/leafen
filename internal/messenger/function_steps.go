package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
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
	workspaces, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	steps := []map[string]any{}
	found := false
	for _, place := range workspaces {
		if place.Org != me.workspace.Org {
			continue
		}
		workflows, err := me.data.AllWorkflows(ctx, place.ID, "", 0, 10000)
		if err != nil {
			return nil, err
		}
		for _, workflow := range workflows {
			if only != "" && workflow.ID != only {
				continue
			}
			found = found || only != ""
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
					inputs := map[string]any{}
					for name, raw := range step.Inputs {
						var value any
						_ = json.Unmarshal(raw, &value)
						inputs[name] = map[string]any{"value": value}
					}
					steps = append(steps, map[string]any{"title": one.function.Title, "workflow_id": workflow.ID, "step_id": step.ID, "is_deleted": at == 1,
						"workflow_version_created": strconv.FormatInt(workflow.UpdatedAt, 10), "inputs": inputs})
				})
			}
		}
	}
	if only != "" && !found {
		return nil, slackapi.Refuse("unknown_workflow_id")
	}
	return slackapi.Result{"steps_versions": steps}, nil
}

// errorsAs is a refusal by another code.
func errorsAs(err error, code, as string) error {
	if refusal, ok := err.(*slackapi.Error); ok && refusal.Code == code {
		return slackapi.Refuse(as)
	}
	return err
}
