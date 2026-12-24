package messenger

import (
	"context"
	"encoding/json"
	"slices"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who may start an app's workflow by one of its triggers, as Slack's
// workflows.triggers.permissions.*: everyone of the workspace, those who
// look after the app, or the people, channels, workspaces and organizations
// it names (named_entities). One nobody spoke of is everyone's.

// mostNamed is the most a trigger names of each.
const mostNamed = 100

// reachKinds are a permission_type's names for what is kept (Usable).
var reachKinds = map[string]string{"everyone": "everyone", "app_collaborators": "managers", "named_entities": "chosen"}

// reachNamed are whom a call names, each looked up, and how many of them
// there were.
func reachNamed(ctx context.Context, me caller, call *slackapi.Call) (store.Reach, int, error) {
	reach := store.Reach{Users: listed(call, "user_ids"), Channels: listed(call, "channel_ids"), Teams: listed(call, "team_ids"), Orgs: listed(call, "org_ids")}
	for _, some := range [][]string{reach.Users, reach.Channels, reach.Teams, reach.Orgs} {
		if len(some) > mostNamed {
			return reach, 0, slackapi.Refuse("too_many_named_entities")
		}
	}
	for _, id := range reach.Users {
		if person, err := me.data.PersonByID(ctx, me.workspace, id); err != nil || !person.Here() {
			return reach, 0, slackapi.Refuse("user_not_found")
		}
	}
	for _, id := range reach.Channels {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err != nil || !readable(caller{}, channel) {
			return reach, 0, slackapi.Refuse("channel_not_found")
		}
	}
	workspaces, err := me.data.Workspaces(ctx)
	if err != nil {
		return reach, 0, err
	}
	for _, id := range reach.Teams {
		if !slices.ContainsFunc(workspaces, func(one store.Workspace) bool { return one.ID == id && one.Org == me.workspace.Org }) {
			return reach, 0, slackapi.Refuse("team_not_found")
		}
	}
	for _, id := range reach.Orgs {
		if id != me.workspace.Org {
			return reach, 0, slackapi.Refuse("org_not_found")
		}
	}
	return reach, len(reach.Users) + len(reach.Channels) + len(reach.Teams) + len(reach.Orgs), nil
}

func (w *web) triggerReachList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, _, workflow, err := w.trigger(ctx, call)
	if err != nil {
		return nil, err
	}
	return w.triggerReach(ctx, me, workflow)
}

// triggerReach answers whom a trigger is for.
func (w *web) triggerReach(ctx context.Context, me caller, workflow store.Workflow) (slackapi.Result, error) {
	switch workflow.Usable {
	case "everyone":
		return slackapi.Answer(triggerPermissionsAnswer{PermissionType: "everyone"}), nil
	case "managers":
		look, err := me.data.Collaborators(ctx, workflow.App)
		if err != nil {
			return nil, err
		}
		return slackapi.Answer(triggerPermissionsAnswer{PermissionType: "app_collaborators", UserIDs: w.workflowPeopleIDs(ctx, me, look)}), nil
	}
	reach := store.Reach{}
	if err := json.Unmarshal([]byte(workflow.Reach), &reach); err != nil {
		return nil, err
	}
	return slackapi.Answer(triggerPermissionsAnswer{PermissionType: "named_entities", UserIDs: cmpList(reach.Users), ChannelIDs: cmpList(reach.Channels),
		TeamIDs: cmpList(reach.Teams), OrgIDs: cmpList(reach.Orgs)}), nil
}

func (w *web) triggerReachChange(how string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, _, workflow, err := w.trigger(ctx, call)
		if err != nil {
			return nil, err
		}
		named, count, err := reachNamed(ctx, me, call)
		if err != nil {
			return nil, err
		}
		reach := store.Reach{}
		if err := json.Unmarshal([]byte(workflow.Reach), &reach); err != nil {
			return nil, err
		}
		if how == "set" {
			usable, ok := reachKinds[arg(call, "permission_type")]
			if !ok {
				return nil, slackapi.Refuse("invalid_permission_type")
			}
			if usable == "chosen" && count == 0 {
				return nil, slackapi.Refuse("named_entities_cannot_be_empty")
			}
			workflow.Usable, reach = usable, store.Reach{}
			if usable == "chosen" {
				reach = named
			}
		} else {
			if workflow.Usable != "chosen" {
				return nil, slackapi.Refuse("invalid_permission_type")
			}
			if count == 0 {
				return nil, slackapi.Refuse("named_entities_cannot_be_empty")
			}
			for _, some := range []struct {
				kept  *[]string
				given []string
			}{{&reach.Users, named.Users}, {&reach.Channels, named.Channels}, {&reach.Teams, named.Teams}, {&reach.Orgs, named.Orgs}} {
				*some.kept = slices.DeleteFunc(*some.kept, func(id string) bool { return slices.Contains(some.given, id) })
				if how == "add" {
					*some.kept = append(*some.kept, some.given...)
				}
				if len(*some.kept) > mostNamed {
					return nil, slackapi.Refuse("too_many_named_entities")
				}
			}
			if len(reach.Users)+len(reach.Channels)+len(reach.Teams)+len(reach.Orgs) == 0 {
				return nil, slackapi.Refuse("named_entities_cannot_be_empty")
			}
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetReach(workflow.ID, workflow.Usable, reach) }); err != nil {
			return nil, err
		}
		w.announceWorkflows(ctx, me)
		changed, err := me.data.WorkflowByID(ctx, workflow.ID)
		if err != nil {
			return nil, err
		}
		return w.triggerReach(ctx, me, changed)
	}
}
