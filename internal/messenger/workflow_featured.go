package messenger

import (
	"context"
	"slices"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// featured are the workflows a call's channel has at its top, as Slack's
// workflows.featured methods answer them.
func (w *web) featured(ctx context.Context, me caller, id string) (store.Channel, []store.Workflow, error) {
	channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
	if err == nil && !channel.IsMember && channel.Kind != "public" {
		err = store.ErrNotFound
	}
	if err != nil {
		return channel, nil, found(err, "channel_not_found")
	}
	workflows, err := me.data.Featured(ctx, channel.PK)
	return channel, workflows, err
}

func (w *web) featuredList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	channels, err := names(call, "channel_ids")
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, id := range channels {
		channel, workflows, err := w.featured(ctx, me, id)
		if err != nil {
			return nil, err
		}
		triggers := []map[string]any{}
		for _, workflow := range workflows {
			role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
			if err != nil {
				return nil, err
			}
			if role == "" {
				continue
			}
			triggers = append(triggers, map[string]any{"id": workflow.Link, "title": workflow.Title, "workflow_id": workflow.ID, "description": workflow.About})
		}
		objects = append(objects, map[string]any{"channel_id": channel.ID, "triggers": triggers})
	}
	return slackapi.Result{"featured_workflows": objects}, nil
}

// mostFeatured is how many workflows a channel has at its top, as Slack's.
const mostFeatured = 15

func (w *web) featuredChange(how string) func(context.Context, *slackapi.Call) (slackapi.Result, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, err
		}
		channel, err := w.tabChannel(ctx, me, arg(call, "channel_id"))
		if err != nil {
			return nil, err
		}
		links, err := names(call, "trigger_ids")
		if err != nil {
			return nil, err
		}
		now, err := me.data.Featured(ctx, channel.PK)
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
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetFeatured(channel.PK, keep) }); err != nil {
			return nil, err
		}
		if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
			w.live.Send(accounts, realtime.Event{"type": "featured_workflows_changed", "channel": channel.ID})
		}
		return slackapi.Result{}, nil
	}
}
