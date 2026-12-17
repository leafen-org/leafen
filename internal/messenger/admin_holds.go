package messenger

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Legal holds, as Slack's: what some people wrote and what was said where
// they are, or in some conversations, of a span of time, stays as it was
// whatever its writer or the workspace's rules do, until the hold is
// released. Nobody is told of one but the administrators.

func (w *web) registerHolds(api *slackapi.API) {
	api.Handle("admin.legalHolds.list", reading(w.holdsList))
	api.Handle("admin.legalHolds.create", changing(w.holdsKeep))
	api.Handle("admin.legalHolds.update", changing(w.holdsKeep))
	api.Handle("admin.legalHolds.release", changing(w.holdsRelease))
}

func (w *web) holdsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	holds, err := me.data.LegalHolds(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, one := range holds {
		people, err := me.data.PeopleByPK(ctx, me.workspace, append([]int64{one.CreatedBy}, one.People...))
		if err != nil {
			return nil, err
		}
		users, channels := []string{}, []map[string]any{}
		for _, pk := range one.People {
			users = append(users, people[pk].ID)
		}
		for _, pk := range one.Conversations {
			channel, err := me.data.ChannelByPK(ctx, me.user.PK, pk)
			if err != nil {
				return nil, err
			}
			channels = append(channels, map[string]any{"id": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private"})
		}
		objects = append(objects, map[string]any{"id": one.ID, "name": one.Name, "description": one.About, "start_date": one.From, "end_date": one.Until, "users": users, "channels": channels,
			"created_by": people[one.CreatedBy].ID, "date_created": one.CreatedAt, "date_released": one.ReleasedAt})
	}
	return slackapi.Result{"holds": objects}, nil
}

// holdsKeep makes a hold, or changes one named by hold_id.
func (w *web) holdsKeep(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	one := store.Hold{ID: arg(call, "hold_id"), Org: me.workspace.Org, Name: strings.TrimSpace(arg(call, "name")), About: strings.TrimSpace(arg(call, "description")), CreatedBy: me.user.PK, CreatedAt: w.now().Unix()}
	if one.Name == "" || utf8.RuneCountInString(one.Name) > 100 || utf8.RuneCountInString(one.About) > 1000 {
		return nil, slackapi.Refuse("invalid_name")
	}
	// A hold changed without its dates keeps those it had: a date is never
	// changed but by being given.
	if one.ID != "" {
		holds, err := me.data.LegalHolds(ctx, me.workspace.Org)
		if err != nil {
			return nil, err
		}
		if at := slices.IndexFunc(holds, func(kept store.Hold) bool { return kept.ID == one.ID }); at >= 0 {
			one.From, one.Until = holds[at].From, holds[at].Until
		}
	}
	from, err := number(call, "start_date", int(one.From))
	if err != nil {
		return nil, err
	}
	until, err := number(call, "end_date", int(one.Until))
	if err != nil || from < 0 || until < 0 || until != 0 && until <= from {
		return nil, slackapi.Refuse("invalid_time")
	}
	one.From, one.Until = int64(from), int64(until)
	for _, id := range listed(call, "users") {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return nil, found(err, "user_not_found")
		}
		one.People = append(one.People, person.PK)
	}
	for _, id := range listed(call, "channels") {
		channel, err := w.anyChannel(ctx, me, id)
		if err != nil {
			return nil, err
		}
		one.Conversations = append(one.Conversations, channel.PK)
	}
	if len(one.People)+len(one.Conversations) == 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	action := "legal_hold_policy_updated"
	if one.ID == "" {
		action = "legal_hold_policy_created"
		if one.ID, err = ids.Named("Lh", 10); err != nil {
			return nil, err
		}
	} else if holds, err := me.data.LegalHolds(ctx, me.workspace.Org); err != nil {
		return nil, err
	} else if !slices.ContainsFunc(holds, func(kept store.Hold) bool { return kept.ID == one.ID && kept.ReleasedAt == 0 }) {
		return nil, slackapi.Refuse("hold_not_found")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KeepHold(one); err != nil {
			return err
		}
		w.holdsSettled.Store(false)
		return w.audit(writer, me, action, map[string]any{"type": "legal_hold", "legal_hold": map[string]any{"id": one.ID, "name": one.Name}}, map[string]any{"people": len(one.People), "channels": len(one.Conversations)})
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{"hold_id": one.ID}, nil
}

func (w *web) holdsRelease(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "hold_id")
	return slackapi.Result{}, found(me.data.Write(ctx, func(writer *store.Writer) error {
		name, err := writer.ReleaseHold(me.workspace.Org, id, me.user.PK, w.now())
		if err != nil {
			return err
		}
		w.holdsSettled.Store(false)
		return w.audit(writer, me, "legal_hold_policy_released", map[string]any{"type": "legal_hold", "legal_hold": map[string]any{"id": id, "name": name}}, nil)
	}), "hold_not_found")
}
