package messenger

import (
	"context"
	"encoding/json"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// A conversation's workflows are in two lists, as Slack's (store's
// channel_workflows.go): those it features, its message box's buttons,
// read and changed by Slack's workflows.featured methods; and those
// bookmarked in its Workflows tab, by workflows.bookmarks methods of ours
// shaped the same.

// listMethods are each list's methods' family and the key its list answers
// under.
var listMethods = map[store.ChannelList][2]string{
	store.FeaturedList:   {"workflows.featured", "featured_workflows"},
	store.BookmarkedList: {"workflows.bookmarks", "bookmarked_workflows"},
}

// listChanged is the event a list's change is told by.
func listChanged(list store.ChannelList, channel string) realtime.Event {
	return realtime.Event{"type": string(list) + "_workflows_changed", "channel": channel}
}

func (w *web) registerChannelWorkflows(api *slackapi.API) {
	for list, methods := range listMethods {
		api.Handle(methods[0]+".list", reading(w.channelWorkflowsList(list)))
		for _, how := range []string{"add", "remove", "set"} {
			api.Handle(methods[0]+"."+how, changing(w.channelWorkflowsChange(list, how)))
		}
	}
}

// channelWorkflows are the workflows in one of the lists of a call's
// conversation.
func (w *web) channelWorkflows(ctx context.Context, me caller, id string, list store.ChannelList) (store.Channel, []store.Workflow, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err == nil && !channel.IsMember && channel.Kind != "public" {
		err = store.ErrNotFound
	}
	if err != nil {
		return channel, nil, found(err, "channel_not_found")
	}
	workflows, err := me.data.ChannelWorkflows(ctx, channel.PK, list)
	return channel, workflows, err
}

func (w *web) channelWorkflowsList(list store.ChannelList) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, err
		}
		// Another server's asking for the featured list without the list's
		// name keeps one list, its Workflows tab's (workflow_featured_shared.go).
		if list == store.FeaturedList && me.remote != "" && arg(call, "list") == "" {
			answer, err := w.channelWorkflowsList(store.BookmarkedList)(ctx, call)
			return slackapi.Result{listMethods[list][1]: answer[listMethods[store.BookmarkedList][1]]}, err
		}
		channels, err := names(call, "channel_ids")
		if err != nil {
			return nil, err
		}
		objects := []map[string]any{}
		for _, id := range channels {
			channel, workflows, err := w.channelWorkflows(ctx, me, id, list)
			if err != nil {
				return nil, err
			}
			triggers := []map[string]any{}
			for _, workflow := range workflows {
				role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
				if err != nil {
					return nil, err
				}
				// Someone of another organization sees those they may run.
				if me.remote != "" {
					role, _ = w.outsiderWorkflow(ctx, me, workflow)
				}
				if role == "" {
					continue
				}
				trigger := map[string]any{"id": workflow.Link, "title": workflow.Title, "workflow_id": workflow.ID, "description": workflow.About}
				// What starts it, as the channel's list says it ("반응이 사용될 때 시작"): one from a link is started from there.
				published := workflowdoc.Definition{}
				if json.Unmarshal([]byte(workflow.Published), &published) == nil && published.Trigger.Type != "" {
					trigger["trigger"] = published.Trigger.Type
				}
				triggers = append(triggers, trigger)
			}
			// Those of the other servers it is shared with (workflow_featured_shared.go).
			triggers = append(triggers, w.listedThere(ctx, me, channel, list)...)
			objects = append(objects, map[string]any{"channel_id": channel.ID, "triggers": triggers})
		}
		answer := slackapi.Result{listMethods[list][1]: objects}
		// Another server is told which list it is.
		if me.remote != "" {
			answer["list"] = string(list)
		}
		return answer, nil
	}
}

// mostFeatured is how many workflows a conversation's list holds, as Slack's.
const mostFeatured = 15

func (w *web) channelWorkflowsChange(list store.ChannelList, how string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, err
		}
		channel, err := w.tabChannel(ctx, me, arg(call, "channel_id"), tabInside)
		if err != nil {
			return nil, err
		}
		links, err := names(call, "trigger_ids")
		if err != nil {
			return nil, err
		}
		now, err := me.data.ChannelWorkflows(ctx, channel.PK, list)
		if err != nil {
			return nil, err
		}
		keep := []string{}
		if how != "set" {
			for _, workflow := range now {
				if how == "add" || !slices.Contains(links, workflow.Link) {
					keep = append(keep, workflow.ID)
				}
			}
		}
		if how != "remove" {
			for _, link := range links {
				workflow, err := me.data.WorkflowByLink(ctx, link)
				if err != nil {
					return nil, found(err, "trigger_not_found")
				}
				if _, _, err := w.workflowByID(ctx, me, workflow.ID); err != nil {
					return nil, slackapi.Refuse("trigger_not_found")
				}
				if !slices.Contains(keep, workflow.ID) {
					keep = append(keep, workflow.ID)
				}
			}
		}
		if len(keep) > mostFeatured {
			return nil, slackapi.Refuse("too_many_triggers")
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetChannelWorkflows(channel.PK, list, keep) }); err != nil {
			return nil, err
		}
		if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
			w.live.Send(accounts, listChanged(list, channel.ID))
		}
		w.tellListsHost(ctx, me, channel)
		return slackapi.Result{}, nil
	}
}
