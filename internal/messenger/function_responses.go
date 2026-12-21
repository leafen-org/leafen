package messenger

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// functionResponses is Slack's functions.workflows.steps.responses.export: a
// form step's answers, written as the workflow's answers download writes
// them, handed to whoever looks after the workflow in their own direct
// messages by the messenger itself, as Slack's Slackbot hands them — where
// the workspace lets answers be downloaded (workflows_export_csv_not_enabled
// otherwise).
func (w *web) functionResponses(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	step, named := arg(call, "step_id"), cmpOr(arg(call, "workflow_id"), arg(call, "workflow"))
	workflow, err := w.formStepsWorkflow(ctx, me, named, step)
	if err != nil {
		return nil, err
	}
	if _, role, err := w.workflowByID(ctx, me, workflow.ID); err != nil || role != "manager" {
		return nil, slackapi.Refuse("unknown_workflow_id")
	}
	if set, err := settingsOf(ctx, me.data, me.workspace.ID); err != nil {
		return nil, err
	} else if !set.Answers {
		return nil, slackapi.Refuse("workflows_export_csv_not_enabled")
	}
	answers, err := w.answersOf(ctx, me, workflow)
	if err != nil {
		return nil, err
	}
	korean := false
	if w.service.language != nil {
		said, err := w.service.language(ctx, me.account.UserID)
		korean = err == nil && strings.HasPrefix(said, "ko")
	}
	text := map[bool]string{true: "‘" + workflow.Title + "’ 양식의 응답입니다.", false: "The responses to the form of ‘" + workflow.Title + "’."}[korean]
	write := func(out io.Writer) error { return answers.write(ctx, out, step) }
	if err := w.handOver(ctx, me, "responses.csv", write, func() string { return text }); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// formStepsWorkflow is the workflow a form step is of: the one named, or
// whichever of the workspace's has it, looked through a page at a time.
func (w *web) formStepsWorkflow(ctx context.Context, me caller, named, step string) (store.Workflow, error) {
	has := func(workflow store.Workflow) bool {
		forms := []string{}
		for _, version := range []string{workflow.Draft, workflow.Published} {
			definition := workflowdoc.Definition{}
			_ = json.Unmarshal([]byte(version), &definition)
			definition.Walk(func(one workflowdoc.Step, _ []workflowdoc.Step) {
				if one.Type == "form" {
					forms = append(forms, one.ID)
				}
			})
		}
		return slices.Contains(forms, step)
	}
	if named != "" {
		workflow, _, err := w.workflowByID(ctx, me, named)
		if err != nil {
			return workflow, slackapi.Refuse("unknown_workflow_id")
		}
		if has(workflow) {
			return workflow, nil
		}
		return store.Workflow{}, slackapi.Refuse("unknown_step_id")
	}
	// Of several that have it, the last changed, as the workspace lists them.
	var found store.Workflow
	err := me.data.EachWorkflow(ctx, me.workspace.ID, func(workflow store.Workflow) (bool, error) {
		if (found.ID == "" || workflow.UpdatedAt > found.UpdatedAt) && has(workflow) {
			found = workflow
		}
		return true, nil
	})
	if err != nil {
		return store.Workflow{}, err
	}
	if found.ID == "" {
		return store.Workflow{}, slackapi.Refuse("unknown_step_id")
	}
	return found, nil
}

// onlyStep is the form steps whose answers are written: one asked for
// alone, else every one.
func onlyStep(steps []string, asked string) []string {
	if asked == "" {
		return steps
	}
	if slices.Contains(steps, asked) {
		return []string{asked}
	}
	return []string{}
}
