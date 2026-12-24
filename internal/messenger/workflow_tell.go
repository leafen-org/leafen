package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/store"
)

// tell tells the one a run is with how it stands: the form that waits for
// them, that it goes on, that it ended.
func (engine *workflowEngine) tell(ctx context.Context, data *store.Store, workflow store.Workflow, run store.Run, state runState) {
	object := runObject(workflow, run, state)
	// Someone of another server is told through it.
	engine.web.tellOutsiders(ctx, data, object, run.StartedBy, run.WaitingUser)
	accounts, err := data.AccountsOf(ctx, []int64{run.StartedBy, run.WaitingUser})
	if err != nil {
		return
	}
	to := []string{}
	for _, account := range accounts {
		to = append(to, account)
	}
	object.Image = runPicture(ctx, data, workflow)
	engine.web.live.Send(to, runTold(object))
}
