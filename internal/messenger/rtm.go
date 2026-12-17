package messenger

import (
	"context"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// rtmConnect is Slack's rtm.connect: the address of a live connection for
// the caller, with a one-use ticket in it, and who the caller is. The
// workspace (team) joins once the messenger keeps its workspaces.
func rtmConnect(api *slackapi.API, live *realtime.Hub) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(_ context.Context, call *slackapi.Call) (slackapi.Result, error) {
		origin, err := api.Origin(call)
		if err != nil {
			return nil, err
		}
		// The messenger's screens say when their person does something
		// (presence_aware); anyone else's connection counts as active.
		ticket, err := live.Ticket(call.Person, !flag(call, "presence_aware"))
		if err != nil {
			return nil, err
		}
		return slackapi.Result{
			"url":  socketOrigin(origin) + Prefix + "rtm?ticket=" + ticket,
			"self": map[string]any{"id": ids.OfAccount(call.Person.UserID), "name": call.Person.Name},
		}, nil
	}
}

// keptToRules lets a person's own sign-in have a live line only as the
// workspace's rules let them call any method (its second factor and a
// paused access, people.go letIn): the line carries what the methods would refuse. A server with no
// workspace yet, or someone in none, has no rules to keep to.
func (p *people) keptToRules(next func(context.Context, *slackapi.Call) (slackapi.Result, error)) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		if call.Token == nil && call.As == nil && call.Person.UserID != "" {
			me, err := p.caller(ctx, call)
			if err == nil {
				err = p.letIn(ctx, me)
			}
			if err != nil && !errors.Is(err, errNoWorkspace) && !errors.Is(err, errOutside) {
				return nil, err
			}
		}
		return next(ctx, call)
	}
}

// dropWithoutSecondFactor closes the live lines and canvas rooms of the
// workspace's people who have no second factor, as its rule asks one of
// everyone: what they had open would go on carrying what every method now
// refuses them. Their screens ask again and meet the rule.
func (w *web) dropWithoutSecondFactor(ctx context.Context, me caller) {
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return
	}
	for _, one := range members {
		if one.AccountID == "" || one.Kind != "person" {
			continue
		}
		if has, err := w.people.hasSecondFactor(ctx, one.AccountID); err != nil || has {
			continue
		}
		w.live.Drop(one.AccountID)
		w.canvases.recheckPerson(one.PK)
	}
}

// socketOrigin is the websocket address of the server's public address:
// wss for https, ws for http.
func socketOrigin(origin string) string {
	if rest, ok := strings.CutPrefix(origin, "https://"); ok {
		return "wss://" + rest
	}
	return "ws://" + strings.TrimPrefix(origin, "http://")
}
