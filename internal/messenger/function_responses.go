package messenger

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	until := w.now().Add(exportLife).Unix()
	sig, err := w.sign(ctx, answersSigned(workflow.ID, me.user.ID), until)
	if err != nil {
		return nil, err
	}
	asked := httptest.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%sworkflow-answers/%s/answers.csv?as=%s&exp=%d&sig=%s&step=%s", Prefix, workflow.ID, me.user.ID, until, sig, url.QueryEscape(step)), nil)
	asked.SetPathValue("id", workflow.ID)
	asked.SetPathValue("name", "answers.csv")
	written := httptest.NewRecorder()
	w.serveAnswers(written, asked)
	if written.Code != http.StatusOK {
		return nil, fmt.Errorf("messenger: a form’s answers: %d %s", written.Code, strings.TrimSpace(written.Body.String()))
	}
	korean := false
	if w.service.language != nil {
		said, err := w.service.language(ctx, me.account.UserID)
		korean = err == nil && strings.HasPrefix(said, "ko")
	}
	text := map[bool]string{true: "‘" + workflow.Title + "’ 양식의 응답입니다.", false: "The responses to the form of ‘" + workflow.Title + "’."}[korean]
	if err := w.handOver(ctx, me, "responses.csv", written.Body.Bytes(), text); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// formStepsWorkflow is the workflow a form step is of: the one named, or
// whichever of the workspace's has it.
func (w *web) formStepsWorkflow(ctx context.Context, me caller, named, step string) (store.Workflow, error) {
	var workflows []store.Workflow
	if named != "" {
		workflow, _, err := w.workflowByID(ctx, me, named)
		if err != nil {
			return workflow, slackapi.Refuse("unknown_workflow_id")
		}
		workflows = []store.Workflow{workflow}
	} else {
		var err error
		if workflows, err = me.data.AllWorkflows(ctx, me.workspace.ID, "", 0, 10000); err != nil {
			return store.Workflow{}, err
		}
	}
	for _, workflow := range workflows {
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
		if slices.Contains(forms, step) {
			return workflow, nil
		}
	}
	return store.Workflow{}, slackapi.Refuse("unknown_step_id")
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
