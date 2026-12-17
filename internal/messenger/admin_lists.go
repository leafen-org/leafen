package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// The rest of what Slack's administrators read and do by its Web API: who
// looks after the workspace, the channels a user group's people are in,
// the workflows whoever made them, an invitation as admin.users.invite
// says one, and what the workspace is set to.

func (w *web) registerAdminLists(api *slackapi.API) {
	api.Handle("admin.teams.list", reading(w.adminTeams))
	api.Handle("admin.teams.admins.list", reading(w.adminTeamRoles("admin_ids", "admin", "owner", "primary_owner")))
	api.Handle("admin.teams.owners.list", reading(w.adminTeamRoles("owner_ids", "owner", "primary_owner")))
	api.Handle("admin.users.getExpiration", reading(w.adminExpiration))
	api.Handle("admin.users.invite", changing(w.adminUserInvite))
	api.Handle("admin.usergroups.listChannels", reading(w.adminGroupChannels))
	api.Handle("admin.usergroups.addChannels", changing(w.adminGroupChannelsSet(true)))
	api.Handle("admin.usergroups.removeChannels", changing(w.adminGroupChannelsSet(false)))
	api.Handle("admin.workflows.search", reading(w.adminWorkflows))
	api.Handle("admin.workflows.unpublish", changing(w.adminWorkflowsUnpublish))
	api.Handle("admin.workflows.collaborators.add", changing(w.adminWorkflowPeople(true)))
	api.Handle("admin.workflows.collaborators.remove", changing(w.adminWorkflowPeople(false)))
	api.Handle("team.preferences.list", reading(w.teamPreferences))
	api.Handle("team.billableInfo", reading(w.teamBillable))
	api.Handle("team.integrationLogs", reading(w.teamIntegrations))
}

func (w *web) adminTeams(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	origin, err := w.api.Origin(call)
	if err != nil {
		return nil, err
	}
	// Every workspace of the organization, as Slack's Grid lists them.
	all, err := me.data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	cards, err := me.data.WorkspaceCards(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	teams := []map[string]any{}
	for _, place := range all {
		if place.Org != me.workspace.Org {
			continue
		}
		team := map[string]any{"id": place.ID, "name": place.Name, "discoverability": discoverabilityWord(place.Discoverability),
			"team_url": origin + Prefix, "icon": teamIcon(place)}
		if card := cards[place.ID]; card != nil && card.Owner != "" {
			team["primary_owner"] = map[string]any{"user_id": card.Owner, "email": card.OwnerEmail}
		}
		teams = append(teams, team)
	}
	return slackapi.Result{"teams": teams, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

func (w *web) adminTeamRoles(name string, roles ...string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		members, err := me.data.Members(ctx, me.workspace)
		if err != nil {
			return nil, err
		}
		found := []string{}
		for _, one := range members {
			if !one.Deactivated && slices.Contains(roles, one.Role) {
				found = append(found, one.ID)
			}
		}
		return slackapi.Result{name: found, "response_metadata": map[string]any{"next_cursor": ""}}, nil
	}
}

func (w *web) adminExpiration(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user_id"))
	if err != nil {
		return nil, found(err, "user_not_found")
	}
	until, err := me.data.GuestExpires(ctx, me.workspace.ID, person.PK)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"user": map[string]any{"id": person.ID, "email": person.Profile.Email, "expiration_ts": until,
		"is_restricted": strings.HasSuffix(person.Role, "_guest"), "is_ultra_restricted": person.Role == "single_channel_guest"}}, nil
}

// adminUserInvite invites one person as Slack's administrators do: into the
// workspace the call names (team_id), as an administrator of it or of its
// organization.
func (w *web) adminUserInvite(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	kind := "member"
	if flag(call, "is_ultra_restricted") {
		kind = "single_channel_guest"
	} else if flag(call, "is_restricted") {
		kind = "multi_channel_guest"
	}
	call.Args["emails"], call.Args["type"], call.Args["message"] = arg(call, "email"), kind, arg(call, "custom_message")
	answer, err := w.sendInvites(ctx, me, "admin", call)
	if err != nil {
		return nil, err
	}
	if sent, ok := answer["invites"].([]map[string]any); ok && len(sent) == 1 && sent[0]["ok"] != true {
		why, _ := sent[0]["error"].(string)
		return nil, slackapi.Refuse(why)
	}
	return answer, nil
}

// adminGroup is the user group an administrator's call names.
func (w *web) adminGroup(ctx context.Context, call *slackapi.Call) (caller, store.Usergroup, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return me, store.Usergroup{}, err
	}
	group, err := me.data.Usergroup(ctx, me.workspace.Org, arg(call, "usergroup_id"))
	return me, group, found(err, "usergroup_not_found")
}

func (w *web) adminGroupChannels(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, group, err := w.adminGroup(ctx, call)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, id := range group.Channels {
		channel, err := w.anyChannel(ctx, me, id)
		if err != nil {
			return nil, err
		}
		object := map[string]any{"id": channel.ID, "name": channel.Name, "team_id": me.workspace.ID}
		if flag(call, "include_num_members") {
			object["num_members"] = channel.Members
		}
		objects = append(objects, object)
	}
	return slackapi.Result{"channels": objects}, nil
}

// adminGroupChannelsSet puts a group's people in more channels, or no
// longer brings its newcomers into some; whoever is in one stays.
func (w *web) adminGroupChannelsSet(add bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, group, err := w.adminGroup(ctx, call)
		if err != nil {
			return nil, err
		}
		named := listed(call, "channel_ids")
		if len(named) == 0 || len(named) > mostAtOnce {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		kept := slices.DeleteFunc(slices.Clone(group.Channels), func(one string) bool { return slices.Contains(named, one) })
		if add {
			kept = append(kept, named...)
		}
		channels := []store.Channel{}
		for _, id := range kept {
			channel, err := w.anyChannel(ctx, me, id)
			if err != nil {
				return nil, err
			}
			channels = append(channels, channel)
		}
		_, err = w.keepUsergroup(ctx, me, group, nil, channels, "subteam_updated")
		return slackapi.Result{}, err
	}
}

// adminWorkflows are the workspace's, whoever manages them.
func (w *web) adminWorkflows(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	after, _ := strconv.Atoi(arg(call, "cursor"))
	limit, err := number(call, "limit", 20)
	if err != nil || limit < 1 || limit > 100 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	list, err := me.data.AllWorkflows(ctx, me.workspace.ID, strings.TrimSpace(arg(call, "query")), max(0, after), limit+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(list) > limit {
		list, next = list[:limit], strconv.Itoa(max(0, after)+limit)
	}
	objects := []map[string]any{}
	for _, workflow := range list {
		managers, _, err := me.data.WorkflowPeople(ctx, workflow.ID)
		if err != nil {
			return nil, err
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, append([]int64{workflow.UpdatedBy}, managers...))
		if err != nil {
			return nil, err
		}
		look := []string{}
		for _, pk := range managers {
			if person, ok := people[pk]; ok {
				look = append(look, person.ID)
			}
		}
		wanted := listed(call, "collaborator_ids")
		if flag(call, "no_collaborators") && len(look) > 0 ||
			len(wanted) > 0 && !slices.ContainsFunc(look, func(one string) bool { return slices.Contains(wanted, one) }) {
			continue
		}
		objects = append(objects, map[string]any{"id": workflow.ID, "team_id": me.workspace.ID, "title": workflow.Title, "description": workflow.About,
			"is_published": workflow.Published != "", "date_updated": workflow.UpdatedAt, "last_updated_by": people[workflow.UpdatedBy].ID,
			"collaborators": look, "source": "workflow_builder"})
	}
	return slackapi.Result{"workflows": objects, "total_found": len(objects), "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// onWorkflows does something to each workflow an administrator's call
// names, recorded.
func (w *web) onWorkflows(ctx context.Context, call *slackapi.Call, action string, do func(me caller, writer *store.Writer, one store.Workflow) error) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	named := listed(call, "workflow_ids")
	if len(named) == 0 || len(named) > 50 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	workflows := []store.Workflow{}
	for _, id := range named {
		one, err := me.data.WorkflowByID(ctx, id)
		if err == nil && one.Workspace != me.workspace.ID {
			err = store.ErrNotFound
		}
		if err != nil {
			return nil, found(err, "workflow_not_found")
		}
		workflows = append(workflows, one)
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range workflows {
			if err := do(me, writer, one); err != nil {
				return err
			}
			if err := w.audit(writer, me, action, map[string]any{"type": "workflow", "workflow": map[string]any{"id": one.ID, "name": one.Title}}, nil); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	w.announceWorkflows(ctx, me)
	return slackapi.Result{}, nil
}

func (w *web) adminWorkflowsUnpublish(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	return w.onWorkflows(ctx, call, "workflow_unpublished", func(me caller, writer *store.Writer, one store.Workflow) error {
		return writer.PublishWorkflow(one, "", me.user.PK, nil, 0, w.now())
	})
}

// adminWorkflowPeople has people manage workflows, or no longer: one whose
// maker left is another's to look after.
func (w *web) adminWorkflowPeople(add bool) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.adminOf(ctx, call)
		if err != nil {
			return nil, err
		}
		people, err := w.groupPeople(ctx, me, listed(call, "collaborator_ids"))
		if err != nil {
			return nil, err
		}
		if len(people) == 0 || len(people) > 50 {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		action := map[bool]string{true: "workflow_collaborator_added", false: "workflow_collaborator_removed"}[add]
		return w.onWorkflows(ctx, call, action, func(me caller, writer *store.Writer, one store.Workflow) error {
			managers, chosen, err := me.data.WorkflowPeople(ctx, one.ID)
			if err != nil {
				return err
			}
			for _, person := range people {
				managers = slices.DeleteFunc(managers, func(pk int64) bool { return pk == person.PK })
				if add {
					managers = append(managers, person.PK)
					chosen = slices.DeleteFunc(chosen, func(pk int64) bool { return pk == person.PK })
				}
			}
			return writer.SetWorkflowPeople(one.ID, managers, chosen)
		})
	}
}

// teamPreferences are the workspace's rules as Slack's preferences say them.
func (w *web) teamPreferences(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	shown, err := settingsOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"msg_edit_window_mins": set.Edits, "allow_message_deletion": set.Deletes != "admins", "display_real_names": shown.RealNames,
		"disable_file_uploads": "allow_all", "who_can_post_general": "ra"}, nil
}

func (w *web) teamBillable(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	members, err := me.data.Members(ctx, me.workspace)
	if err != nil {
		return nil, err
	}
	billed := map[string]any{}
	for _, one := range members {
		if user := arg(call, "user"); user == "" || user == one.ID {
			billed[one.ID] = map[string]any{"billing_active": !one.Deactivated}
		}
	}
	return slackapi.Result{"billable_info": billed, "response_metadata": map[string]any{"next_cursor": ""}}, nil
}

// teamIntegrations are the apps put in and taken out, the latest first.
func (w *web) teamIntegrations(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	count, err := number(call, "count", 100)
	page, wrong := number(call, "page", 1)
	if err != nil || wrong != nil || count < 1 || count > 1000 || page < 1 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	// The page and how many in all, as kept: never more than some read.
	actions := []string{"app_installed", "app_uninstalled"}
	switch arg(call, "change_type") {
	case "added":
		actions = actions[:1]
	case "removed":
		actions = actions[1:]
	case "":
	default:
		actions = nil
	}
	list, total, err := integrationLogs(ctx, me.data, me.workspace.Org, actions, arg(call, "app_id"), (page-1)*count, count)
	if err != nil {
		return nil, err
	}
	logs := []map[string]any{}
	for _, one := range list {
		logs = append(logs, map[string]any{"app_id": one.AppID, "app_type": one.AppType, "user_id": one.UserID, "user_name": one.UserName,
			"date": strconv.FormatInt(one.Date, 10), "change_type": one.ChangeType})
	}
	return slackapi.Result{"logs": logs, "paging": map[string]any{"count": count, "total": total, "page": page, "pages": max(1, (total+count-1)/count)}}, nil
}

// integrationLog is an app put into an organization or taken out of it, as
// Slack's integration logs say it: the API's answer and an export's
// integration_logs.json alike.
type integrationLog struct {
	UserID     string `json:"user_id"`
	UserName   string `json:"user_name"`
	Date       int64  `json:"date"`
	ChangeType string `json:"change_type"`
	AppType    string `json:"app_type"`
	AppID      string `json:"app_id"`
}

// integrationLogs are a page of an organization's integration logs, the
// latest first (actions, the kept actions they are of; app, one app's
// alone), and how many there are in all.
func integrationLogs(ctx context.Context, data *store.Store, org string, actions []string, app string, offset, count int) ([]integrationLog, int, error) {
	changes := map[string]string{"app_installed": "added", "app_uninstalled": "removed"}
	list, total, err := data.IntegrationLogs(ctx, org, actions, app, offset, count)
	if err != nil {
		return nil, 0, err
	}
	logs := []integrationLog{}
	for _, one := range list {
		entity := struct {
			App struct{ ID, Name string } `json:"app"`
		}{}
		actor := struct {
			User struct{ ID, Name string } `json:"user"`
		}{}
		if err := json.Unmarshal([]byte(one.Entity), &entity); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal([]byte(one.Actor), &actor); err != nil {
			return nil, 0, err
		}
		logs = append(logs, integrationLog{UserID: actor.User.ID, UserName: actor.User.Name, Date: one.At, ChangeType: changes[one.Action], AppType: entity.App.Name, AppID: entity.App.ID})
	}
	return logs, total, nil
}
