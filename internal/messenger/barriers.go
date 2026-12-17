package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Information barriers, as Slack's admin.barriers.*: the people of a user
// group kept from speaking with those of some others between themselves —
// in direct messages, group direct messages and huddles there. What they
// said before stays readable; channels both are in are open to both.

func (w *web) registerBarriers(api *slackapi.API) {
	api.Handle("admin.barriers.list", reading(w.barriersList))
	api.Handle("admin.barriers.create", changing(w.barriersKeep))
	api.Handle("admin.barriers.update", changing(w.barriersKeep))
	api.Handle("admin.barriers.delete", changing(w.barriersDelete))
}

// barrierSubjects are what a barrier keeps; Slack's barriers take all three.
var barrierSubjects = []string{"im", "mpim", "call"}

func (w *web) barrierObject(ctx context.Context, me caller, one store.Barrier) (map[string]any, error) {
	groups, err := me.data.Usergroups(ctx, me.workspace.Org, true)
	if err != nil {
		return nil, err
	}
	named := func(id string) map[string]any {
		at := slices.IndexFunc(groups, func(group store.Usergroup) bool { return group.ID == id })
		if at < 0 {
			return map[string]any{"id": id}
		}
		return map[string]any{"id": id, "name": groups[at].Name, "handle": groups[at].Handle}
	}
	others := []map[string]any{}
	for _, id := range one.Others {
		others = append(others, named(id))
	}
	return map[string]any{"id": one.ID, "enterprise_id": one.Org, "primary_usergroup": named(one.Primary), "barriered_from_usergroups": others, "restricted_subjects": one.Subjects, "date_update": one.UpdatedAt}, nil
}

func (w *web) barriersList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	barriers, err := me.data.Barriers(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, one := range barriers {
		object, err := w.barrierObject(ctx, me, one)
		if err != nil {
			return nil, err
		}
		objects = append(objects, object)
	}
	return slackapi.Result{"barriers": objects, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

// barriersKeep makes a barrier, or changes the one named by barrier_id.
func (w *web) barriersKeep(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	one := store.Barrier{ID: arg(call, "barrier_id"), Org: me.workspace.Org, Primary: arg(call, "primary_usergroup_id"), Others: listed(call, "barriered_from_usergroup_ids"), Subjects: listed(call, "restricted_subjects"), CreatedBy: me.user.PK, UpdatedAt: w.now().Unix()}
	if len(one.Subjects) == 0 {
		one.Subjects = barrierSubjects
	}
	if slices.ContainsFunc(one.Subjects, func(subject string) bool { return !slices.Contains(barrierSubjects, subject) }) || len(one.Others) == 0 || slices.Contains(one.Others, one.Primary) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	groups, err := me.data.Usergroups(ctx, me.workspace.Org, true)
	if err != nil {
		return nil, err
	}
	for _, id := range append([]string{one.Primary}, one.Others...) {
		if !slices.ContainsFunc(groups, func(group store.Usergroup) bool { return group.ID == id }) {
			return nil, slackapi.Refuse("usergroup_not_found")
		}
	}
	kept, err := me.data.Barriers(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	for _, other := range kept {
		if other.ID != one.ID && other.Primary == one.Primary {
			return nil, slackapi.Refuse("primary_usergroup_already_in_use")
		}
	}
	action := "barrier_updated"
	if one.ID == "" {
		action = "barrier_created"
		if one.ID, err = ids.Named("Bi", 11); err != nil {
			return nil, err
		}
	} else if !slices.ContainsFunc(kept, func(other store.Barrier) bool { return other.ID == one.ID }) {
		return nil, slackapi.Refuse("barrier_not_found")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.KeepBarrier(one, w.now()); err != nil {
			return err
		}
		return w.audit(writer, me, action, map[string]any{"type": "barrier", "barrier": map[string]any{"id": one.ID}}, map[string]any{"groups": len(one.Others)})
	}); err != nil {
		return nil, err
	}
	object, err := w.barrierObject(ctx, me, one)
	return slackapi.Result{"barrier": object}, err
}

func (w *web) barriersDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "barrier_id")
	return slackapi.Result{}, found(me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.DropBarrier(me.workspace.Org, id); err != nil {
			return err
		}
		return w.audit(writer, me, "barrier_deleted", map[string]any{"type": "barrier", "barrier": map[string]any{"id": id}}, nil)
	}), "barrier_not_found")
}

// unparted refuses people a barrier keeps from speaking between themselves.
func (w *web) unparted(ctx context.Context, me caller, subject string, people []int64) error {
	parted, err := me.data.Parted(ctx, me.workspace.Org, subject, people)
	if err == nil && parted {
		err = slackapi.Refuse("restricted_by_information_barrier")
	}
	return err
}

// unpartedIn is the same for a direct message or group direct message
// there already; a channel is open to whoever is in it.
func (w *web) unpartedIn(ctx context.Context, me caller, channel store.Channel, subject string) error {
	if channel.Kind != "im" && channel.Kind != "mpim" {
		return nil
	}
	if subject == "" {
		subject = channel.Kind
	}
	return w.unparted(ctx, me, subject, append([]int64{me.user.PK}, channel.Others...))
}
