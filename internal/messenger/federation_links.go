package messenger

import (
	"context"
	"errors"
	"maps"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A canvas's or a list's link another server's people write in a conversation
// shared with it names what that server keeps, which this one may not have met
// yet: it is asked there by the link's own address, as the one reading it, and
// known from then on.

// linkedKeeper is the server a canvas or a list not known here is asked of,
// by the address its link was written with (origin): one that is connected
// and that the caller shares a conversation with. A link to anywhere else is
// a link to any site, "" here, and nothing is asked there.
func (w *web) linkedKeeper(ctx context.Context, me caller, method string, call *slackapi.Call, id string) string {
	origin := strings.TrimRight(arg(call, "origin"), "/")
	if origin == "" || method != canvasesGetContentMethod && method != slackListsInfoMethod || !store.RemoteIDOK(id) {
		return ""
	}
	if _, err := me.data.FileByID(ctx, id); !errors.Is(err, store.ErrNotFound) {
		return ""
	}
	known, err := me.data.RemoteServerAt(ctx, origin+strings.TrimSuffix(Prefix, "/"))
	if err != nil || !known.Connected() {
		return ""
	}
	if shares, err := me.data.SharesWith(ctx, known.ID, me.user.PK); err != nil || !shares {
		return ""
	}
	return known.ID
}

// withoutOrigin is a call as the keeper takes it, its link's address left out.
func withoutOrigin(call *slackapi.Call) *slackapi.Call {
	if call.Args["origin"] == nil {
		return call
	}
	asked := *call
	asked.Args = maps.Clone(call.Args)
	delete(asked.Args, "origin")
	return &asked
}
