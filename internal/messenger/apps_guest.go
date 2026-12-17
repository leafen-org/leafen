package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// guestAppInfo is apps.info as a guest calls it: what an app they use is —
// its home, messages and about, as Slack's guests open them —, never how it
// is made (its credentials, tokens, manifest or who looks after it); whether
// the caller is a guest.
func (w *web) guestAppInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
	me, _, guest, err := w.guestCalling(ctx, call)
	if err != nil || !guest {
		return nil, false, err
	}
	one, err := w.used(ctx, me, arg(call, "app_id"))
	if err != nil {
		return nil, true, err
	}
	return slackapi.Result{"app": appObject(one.app, one.manifest)}, true, nil
}
