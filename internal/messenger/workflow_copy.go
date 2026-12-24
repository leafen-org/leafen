package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// workflowsDuplicate makes the caller a workflow of their own like another
// they may copy, not yet published.
func (w *web) workflowsDuplicate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, role, err := w.workflow(ctx, call, "user")
	if err != nil {
		return nil, err
	}
	if role != "manager" && workflow.Copyable != "everyone" {
		return nil, slackapi.Refuse("restricted_action")
	}
	title := arg(call, "title")
	if title == "" {
		title = workflow.Title
	}
	draft := workflow.Draft
	if role != "manager" {
		draft = workflow.Published
	}
	if !workflowdoc.Titled(title, workflow.About) {
		return nil, slackapi.Refuse("invalid_name")
	}
	made, err := w.newWorkflow(ctx, me, store.Workflow{Title: title, About: workflow.About, Draft: draft})
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(workflowMadeAnswer{WorkflowID: made.ID}), nil
}
