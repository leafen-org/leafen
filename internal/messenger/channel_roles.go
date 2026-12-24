package messenger

// Channel managers, as Slack's admin.roles methods have them with the
// channel manager's role: made and unmade by those who may manage a
// channel's people, and listed with when each was made one.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// channelManagerRole is the Web API's role ID for a channel manager.
const channelManagerRole = "Rl0A"

func (w *web) registerChannelRoles(api *slackapi.API) {
	api.Handle("admin.roles.addAssignments", changing(w.rolesAssign(true)))
	api.Handle("admin.roles.removeAssignments", changing(w.rolesAssign(false)))
	api.Handle("admin.roles.listAssignments", reading(w.rolesList))
}

// rolesAssign makes channel managers (add) or unmakes them, as Slack's
// admin.roles methods with the channel manager's role: of channels the
// caller may manage, people who are in them.
func (w *web) rolesAssign(add bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, err
		}
		if arg(call, "role_id") != channelManagerRole {
			return nil, slackapi.Refuse("invalid_role")
		}
		var channels []store.Channel
		for _, id := range strings.Split(arg(call, "entity_ids"), ",") {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
			if errors.Is(err, store.ErrNotFound) || (err == nil && channel.Kind != "public" && channel.Kind != "private") {
				return nil, slackapi.Refuse("invalid_entity_id")
			} else if err != nil {
				return nil, err
			}
			if may, err := w.mayManage(ctx, me, channel); err != nil {
				return nil, err
			} else if !may {
				return nil, slackapi.Refuse("not_allowed")
			}
			channels = append(channels, channel)
		}
		var users []store.Person
		for _, id := range strings.Split(arg(call, "user_ids"), ",") {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			person, err := me.data.PersonByID(ctx, me.workspace, id)
			if errors.Is(err, store.ErrNotFound) {
				return nil, slackapi.Refuse("invalid_user_id")
			} else if err != nil {
				return nil, err
			}
			users = append(users, person)
		}
		if len(channels) == 0 || len(users) == 0 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		rejected := []map[string]string{}
		err = me.data.Write(ctx, func(writer *store.Writer) error {
			for _, channel := range channels {
				for _, person := range users {
					in, err := writer.IsMember(channel.PK, person.PK)
					if err != nil {
						return err
					}
					if !in {
						rejected = append(rejected, map[string]string{"id": person.ID, "error": "user_not_in_channel"})
						continue
					}
					if err := writer.SetManager(channel.PK, person.PK, add, w.now().Unix()); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(rejected) > 0 {
			return slackapi.Result{"rejected_users": rejected}, slackapi.Refuse("failed_for_some_users")
		}
		return slackapi.Result{}, nil
	}
}

// rolesList is Slack's admin.roles.listAssignments: who holds the channel
// manager's role in which channels of the organization (entity_ids, when
// given), the latest made first (sort_dir asc for the earliest), a page at a
// time. It is the one role the messenger gives this way; asked only of
// others (role_ids), it lists none.
func (w *web) rolesList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	answer := slackapi.Result{"role_assignments": []map[string]any{}, "response_metadata": map[string]any{"next_cursor": ""}}
	if roles := listed(call, "role_ids"); len(roles) > 0 && !slices.Contains(roles, channelManagerRole) {
		return answer, nil
	}
	after, start := store.ManagerAssignment{}, true
	if cursor := arg(call, "cursor"); cursor != "" {
		parts := strings.Split(cursor, "|")
		if len(parts) != 3 {
			return nil, slackapi.Refuse("invalid_cursor")
		}
		for at, into := range []*int64{&after.Since, &after.Place[0], &after.Place[1]} {
			if *into, err = strconv.ParseInt(parts[at], 10, 64); err != nil {
				return nil, slackapi.Refuse("invalid_cursor")
			}
		}
		start = false
	}
	limit := more(call, 200)
	found, err := me.data.ManagerAssignments(ctx, me.workspace.Org, listed(call, "entity_ids"), arg(call, "sort_dir") == "asc", after, start, limit+1)
	if err != nil {
		return nil, err
	}
	if len(found) > limit {
		last := found[limit-1]
		found = found[:limit]
		answer["response_metadata"] = map[string]any{"next_cursor": fmt.Sprintf("%d|%d|%d", last.Since, last.Place[0], last.Place[1])}
	}
	assignments := []map[string]any{}
	for _, one := range found {
		assignments = append(assignments, map[string]any{"role_id": channelManagerRole, "entity_id": one.Channel, "user_id": one.User, "date_create": one.Since})
	}
	answer["role_assignments"] = assignments
	return answer, nil
}
