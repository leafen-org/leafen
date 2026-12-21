package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// tell tells the one a run is with how it stands: the form that waits for
// them, that it goes on, that it ended.
func (engine *workflowEngine) tell(ctx context.Context, data *store.Store, workflow store.Workflow, run store.Run, state runState) {
	// Someone of another server is told through it.
	engine.web.tellOutsiders(ctx, data, runObject(workflow, run, state), run.StartedBy, run.WaitingUser)
	accounts, err := data.AccountsOf(ctx, []int64{run.StartedBy, run.WaitingUser})
	if err != nil {
		return
	}
	to := []string{}
	for _, account := range accounts {
		to = append(to, account)
	}
	engine.web.live.Send(to, realtime.Event{"type": "workflow_run", "run": runObject(workflow, run, state)})
}

// runObject is a run as its person's screen shows it: how far it is, and the
// form that waits for them.
func runObject(workflow store.Workflow, run store.Run, state runState) map[string]any {
	object := map[string]any{"id": run.ID, "workflow_id": run.Workflow, "title": workflow.Title, "status": run.Status,
		"error": run.Error, "error_step": run.ErrorStep, "started": run.StartedAt, "updated": run.UpdatedAt, "done": len(state.Log), "said": state.Said}
	count := 0
	state.Definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		count++
		if step.ID != run.WaitingFor || run.WaitingFor == "" {
			return
		}
		object["waiting_for"] = map[string]any{"id": step.ID, "type": step.Type}
		if step.Type == "form" {
			form := map[string]any{"step": step.ID, "title": state.Vars.Fill(step.Word("title")), "questions": step.Questions()}
			if state.Definition.App != "" {
				state.formSays(step, form)
			}
			object["form"] = form
		}
	})
	object["steps"] = count
	return object
}
