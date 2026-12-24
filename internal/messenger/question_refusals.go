package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// refusedAnyway are, by method, what it looks at before it does anything: a
// call it would refuse whatever its person says — someone in the channel
// already, a name another has, a file that isn't theirs to delete — is
// answered so before anyone is asked about it (AppQuestion). Each is the
// method's own look, so the two never say something else.
var refusedAnyway = map[string]func(w *web, ctx context.Context, call *slackapi.Call) error{
	"conversations.invite": func(w *web, ctx context.Context, call *slackapi.Call) error {
		_, _, _, _, err := w.invitees(ctx, call)
		return err
	},
	"conversations.kick": func(w *web, ctx context.Context, call *slackapi.Call) error {
		_, _, _, err := w.kicked(ctx, call)
		return err
	},
	"conversations.archive": func(w *web, ctx context.Context, call *slackapi.Call) error {
		_, _, err := w.archivable(ctx, call, true)
		return err
	},
	"conversations.unarchive": func(w *web, ctx context.Context, call *slackapi.Call) error {
		_, _, err := w.archivable(ctx, call, false)
		return err
	},
	"conversations.rename": func(w *web, ctx context.Context, call *slackapi.Call) error {
		_, _, _, err := w.renamed(ctx, call)
		return err
	},
	"files.delete": func(w *web, ctx context.Context, call *slackapi.Call) error {
		_, _, err := w.ownFile(ctx, call)
		return err
	},
	"canvases.delete": func(w *web, ctx context.Context, call *slackapi.Call) error {
		me, _, access, err := w.canvas(ctx, call, "read")
		if err == nil {
			err = w.mayDelete(ctx, me, access)
		}
		return err
	},
	"slackLists.delete": func(w *web, ctx context.Context, call *slackapi.Call) error {
		open, err := w.list(ctx, call, "list_id", "read")
		if err == nil {
			err = w.mayDelete(ctx, open.me, open.access)
		}
		return err
	},
	"emoji.add": func(w *web, ctx context.Context, call *slackapi.Call) error {
		_, _, err := w.newEmoji(ctx, call)
		return err
	},
	"emoji.remove": func(w *web, ctx context.Context, call *slackapi.Call) error {
		_, _, err := w.ownEmoji(ctx, call)
		return err
	},
	"usergroups.create":       makesGroups,
	"usergroups.update":       makesGroups,
	"usergroups.disable":      makesGroups,
	"usergroups.enable":       makesGroups,
	"usergroups.users.update": makesGroups,
	"workflows.publish": func(w *web, ctx context.Context, call *slackapi.Call) error {
		me, _, _, err := w.workflow(ctx, call, "manager")
		if err == nil {
			err = w.mayPublish(ctx, me)
		}
		return err
	},
	"workflows.unpublish": managesWorkflow,
	"workflows.delete":    managesWorkflow,
}

func makesGroups(w *web, ctx context.Context, call *slackapi.Call) error {
	_, err := w.maker(ctx, call)
	return err
}

func managesWorkflow(w *web, ctx context.Context, call *slackapi.Call) error {
	_, _, _, err := w.workflow(ctx, call, "manager")
	return err
}
