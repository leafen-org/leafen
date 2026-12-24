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

// A conversation's workflows are in two lists (store's channel_workflows.go):
// those it features, its message box's buttons, read and changed by the Web
// API's workflows.featured methods; and those bookmarked in its Workflows tab,
// by workflows.bookmarks methods of ours shaped the same.

// listMethod is one list's methods, by how they change it ("list" reads
// it); the key its answer holds it under; and the event its change is told
// by.
type listMethod struct {
	methods map[string]string
	key     string
	changed string
}

// listMethods are each list's.
var listMethods = map[store.ChannelList]listMethod{
	store.FeaturedList: {methods: map[string]string{"list": workflowsFeaturedListMethod, "add": workflowsFeaturedAddMethod,
		"remove": workflowsFeaturedRemoveMethod, "set": workflowsFeaturedSetMethod}, key: "featured_workflows", changed: featuredWorkflowsChangedEvent},
	store.BookmarkedList: {methods: map[string]string{"list": workflowsBookmarksListMethod, "add": workflowsBookmarksAddMethod,
		"remove": workflowsBookmarksRemoveMethod, "set": workflowsBookmarksSetMethod}, key: "bookmarked_workflows", changed: bookmarkedWorkflowsChangedEvent},
}

// listChanged is the event a list's change is told by.
func listChanged(list store.ChannelList, channel string) realtime.Event {
	return realtime.Event(slackapi.Fields(channelWorkflowsChangedEventWire{Type: listMethods[list].changed, Channel: channel}))
}

// listAnswer is a list's answer: the lists of the conversations asked for,
// and which list it is where another server is told.
func listAnswer(list store.ChannelList, objects []channelWorkflowsWire, named string) slackapi.Result {
	if list == store.FeaturedList {
		return slackapi.Answer(featuredWorkflowsAnswer{FeaturedWorkflows: objects, List: named})
	}
	return slackapi.Answer(bookmarkedWorkflowsAnswer{BookmarkedWorkflows: objects, List: named})
}

func (w *web) registerChannelWorkflows(api *slackapi.API) {
	for list, one := range listMethods {
		for how, method := range one.methods {
			if how == "list" {
				api.Handle(method, reading(w.channelWorkflowsList(list)))
			} else {
				api.Handle(method, changing(w.channelWorkflowsChange(list, how)))
			}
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
			kept, _ := answer[listMethods[store.BookmarkedList].key].([]channelWorkflowsWire)
			return listAnswer(list, kept, ""), err
		}
		channels, err := names(call, "channel_ids")
		if err != nil {
			return nil, err
		}
		objects := []channelWorkflowsWire{}
		for _, id := range channels {
			channel, workflows, err := w.channelWorkflows(ctx, me, id, list)
			if err != nil {
				return nil, err
			}
			triggers := []channelTriggerWire{}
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
				trigger := channelTriggerWire{ID: workflow.Link, Title: workflow.Title, WorkflowID: workflow.ID, Description: workflow.About}
				// What starts it, as the channel's list says it ("반응이 사용될 때 시작"): one from a link is started from there.
				published := workflowdoc.Definition{}
				if json.Unmarshal([]byte(workflow.Published), &published) == nil {
					trigger.Trigger = published.Trigger.Type
				}
				triggers = append(triggers, trigger)
			}
			// Those of the other servers it is shared with (workflow_featured_shared.go).
			triggers = append(triggers, w.listedThere(ctx, me, channel, list)...)
			objects = append(objects, channelWorkflowsWire{ChannelID: channel.ID, Triggers: triggers})
		}
		// Another server is told which list it is.
		named := ""
		if me.remote != "" {
			named = string(list)
		}
		return listAnswer(list, objects, named), nil
	}
}

// mostFeatured is how many workflows a conversation's list holds.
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
		if err := w.refuseAct(ctx, me, channel, "can_manage_workflows"); err != nil {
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
		// A workflow put in the Workflows tab keeps the tab: it stays when its
		// workflows are gone, until it is hidden.
		ids, err := builtInIDs()
		if err != nil {
			return nil, err
		}
		// One featured brings the tab where it is not yet, after the others.
		tab := list == store.BookmarkedList && how != "remove" && len(links) > 0
		came := false
		err = me.data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.SetChannelWorkflows(channel.PK, list, keep); err != nil {
				return err
			}
			if tab {
				return writer.ShowTab(channel.PK, "workflows", ids, true, w.now())
			}
			if len(keep) == 0 {
				return nil
			}
			var err error
			came, err = writer.TabCame(channel.PK, "workflows", w.now())
			return err
		})
		if err != nil {
			return nil, err
		}
		if tab || came {
			w.announceTabs(ctx, me, channel)
		}
		if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
			w.live.Send(accounts, listChanged(list, channel.ID))
		}
		w.tellListsHost(ctx, me, channel)
		return slackapi.Result{}, nil
	}
}
