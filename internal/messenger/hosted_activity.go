package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/store"
)

// What an app's activity says of its deploys, as Slack's function_deployment:
// each deploy of its code — Create the first, Update the rest — and Delete
// as the app and its code are let go of, by whom in which workspace.

// noteDeployment keeps a deploy in the app's activity: the bundle's size in
// whole kilobytes of a thousand bytes, as the Web API counts it, none for
// Delete.
func (w *web) noteDeployment(writer *store.Writer, me caller, app, action string, size int) error {
	return writer.AddDeployment(app, store.Deployment{Action: action, Team: me.workspace.ID, User: me.user.ID, SizeKB: int64(size / 1000),
		At: w.now().UnixMicro()})
}

// deleteApp lets go of an app, saying in its activity that its code went
// with it, if it had any.
func (w *web) deleteApp(_ context.Context, writer *store.Writer, me caller, app string) error {
	deployed, err := writer.Deployed(app)
	if err != nil {
		return err
	}
	if deployed {
		if err := w.noteDeployment(writer, me, app, "Delete", 0); err != nil {
			return err
		}
	}
	return writer.DeleteApp(app, w.now())
}

// deploymentActivity is what one deploy says in the app's activity.
func deploymentActivity(app string, one store.Deployment, admin bool) map[string]any {
	payload := map[string]any{"action": one.Action, "team_id": one.Team, "user_id": one.User}
	if one.Action != "Delete" {
		payload["bundle_size_kb"] = one.SizeKB
	}
	// Of the app's code as a whole: no one function's, in no run.
	activity := map[string]any{"level": "info", "event_type": "function_deployment", "source": "slack", "component_type": "functions", "component_id": "Fn00",
		"payload": payload, "created": one.At, "trace_id": "Tr00"}
	if admin {
		activity["app_id"] = app
	}
	return activity
}
