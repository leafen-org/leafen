package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A channel shared between organizations has one of each list of workflows: its
// host keeps them. The workflows a copy's people put in them are their own
// server's — kept in the copy's lists for them, and told the host
// (featured.set, a list's name with it), which lists those people of other
// organizations may run to everyone else in the channel, each started at its
// own server.

// tellListsHost tells a channel's host which of this server's workflows are
// in the lists of the copy here, of those other organizations may run.
// Both are told, the bookmarked last: a host that keeps one list for both
// keeps the one its people knew, the Workflows tab's.
func (w *web) tellListsHost(ctx context.Context, me caller, channel store.Channel) {
	host, elsewhere := w.hostElsewhere(ctx, me.data, channel)
	if !elsewhere || host.ID == "" || w.federation == nil {
		return
	}
	for _, list := range []store.ChannelList{store.FeaturedList, store.BookmarkedList} {
		workflows, err := me.data.ChannelWorkflows(ctx, channel.PK, list)
		if err != nil {
			return
		}
		triggers := []map[string]any{}
		for _, workflow := range workflows {
			if outside, err := me.data.WorkflowOutside(ctx, workflow.ID); err == nil && outside && workflow.Link != "" {
				triggers = append(triggers, map[string]any{"link": workflow.Link, "workflow": workflow.ID, "title": workflow.Title, "about": workflow.About})
			}
		}
		w.outbox.put(serverTarget+host.ID, map[string]any{"op": "featured.set", "list": string(list), "channel": channel.ID, "triggers": triggers})
	}
	w.federation.send(host.ID)
}

// takeListElsewhere keeps which of a server's workflows are in a list of a
// channel kept here that it shares: those its people put there. One told
// without a list's name is of a server that keeps one list, its Workflows
// tab's.
func (w *web) takeListElsewhere(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		Channel  string `json:"channel"`
		List     string `json:"list"`
		Triggers []struct {
			Link, Workflow, Title, About string
		} `json:"triggers"`
	}
	if err := json.Unmarshal(body, &told); err != nil || len(told.Triggers) > mostFeatured {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	list := store.ChannelList(told.List)
	if told.List == "" {
		list = store.BookmarkedList
	}
	if !list.Known() {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	pk, err := data.ConversationPK(ctx, told.Channel)
	if err != nil {
		return nil, found(err, "channel_not_found")
	}
	channel, err := data.ChannelByPK(ctx, 0, pk)
	if err != nil || channel.Archived || !w.sharedWithServer(ctx, data, channel, server) {
		return nil, slackapi.Refuse("channel_not_found")
	}
	if host, err := data.HostOf(ctx, pk); err != nil || host != "" {
		return nil, slackapi.Refuse("not_host")
	}
	workflows := []store.ElsewhereWorkflow{}
	for _, one := range told.Triggers {
		workflows = append(workflows, store.ElsewhereWorkflow{Link: one.Link, Workflow: one.Workflow, Title: one.Title, About: one.About})
	}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetElsewhereWorkflows(pk, list, server, workflows, w.now())
	}); err != nil {
		return nil, wordsRefused(err)
	}
	if accounts, err := data.MemberAccounts(ctx, pk); err == nil {
		w.live.Send(accounts, listChanged(list, channel.ID))
	}
	return map[string]any{}, nil
}

// listedThere are the workflows of the servers a channel kept here is
// shared with in one of its lists, as one who asks may see them: each at
// its own server's address, none of the asker's own server (its copy lists
// those), and none for someone here whose workspace keeps its members to
// its own.
func (w *web) listedThere(ctx context.Context, me caller, channel store.Channel, list store.ChannelList) []channelTriggerWire {
	listed := []channelTriggerWire{}
	if host, err := me.data.HostOf(ctx, channel.PK); err != nil || host != "" {
		return listed
	}
	if me.remote == "" && outsiderRuns(ctx, me.data, me.workspace.ID) == store.RunsNone {
		return listed
	}
	theirs, err := me.data.ElsewhereWorkflows(ctx, channel.PK, list)
	if err != nil {
		return listed
	}
	shared, err := me.data.SharedServers(ctx, channel.PK)
	if err != nil {
		return listed
	}
	for _, one := range theirs {
		at := slices.IndexFunc(shared, func(server store.RemoteServer) bool { return server.ID == one.Server })
		if one.Server == me.remote || at < 0 || !shared[at].Connected() {
			continue
		}
		listed = append(listed, channelTriggerWire{ID: one.Link, Title: one.Title, WorkflowID: one.Workflow, Description: one.About,
			Origin: strings.TrimSuffix(shared[at].Address, strings.TrimSuffix(Prefix, "/"))})
	}
	return listed
}

// A server that keeps one list of a channel's workflows — its Workflows
// tab's, from before featured workflows stood apart — asks for that list,
// and answers it, as workflows.featured.list, with no list's name
// (channelWorkflowsList names it to other servers). To it, and from it, that
// list is the bookmarked one: it features none, and its workflows never
// become another server's message box buttons.

// hostListed are the workflows a channel's host has in one of its lists,
// as the caller may run them. A host that keeps one list knows no
// workflows.bookmarks.list and answers the featured one without the list's
// name: its one list is the bookmarked one.
func (w *web) hostListed(ctx context.Context, me caller, host store.RemoteServer, list store.ChannelList, channel string) ([]channelTriggerWire, error) {
	ask := func(list store.ChannelList) ([]channelTriggerWire, bool, error) {
		answer, err := w.askWorkflowKeeper(ctx, me, host, listMethods[list].methods["list"], map[string]any{"channel_ids": channel, "list": string(list)})
		if err != nil {
			return nil, false, err
		}
		// Read as the contract's lists: what else the host says of them is
		// not passed on.
		lists := []channelWorkflowsWire{}
		if raw, err := json.Marshal(answer[listMethods[list].key]); err == nil {
			_ = json.Unmarshal(raw, &lists)
		}
		triggers := []channelTriggerWire{}
		for _, one := range lists {
			triggers = append(triggers, one.Triggers...)
		}
		return triggers, mcpArg(answer, "list") == string(list), nil
	}
	triggers, named, err := ask(list)
	var refusal *slackapi.Error
	switch {
	case list == store.BookmarkedList && asRefusal(err, &refusal) && refusal.Code == "unknown_method":
		if triggers, named, err = ask(store.FeaturedList); named {
			return nil, err
		}
	case list == store.FeaturedList && err == nil && !named:
		return nil, nil
	}
	return triggers, err
}

// listedElsewhere adds to the workflows in one of a copied channel's lists
// those its host has there that the caller may run, each at its origin.
func (w *web) listedElsewhere(list store.ChannelList) func(context.Context, *slackapi.Call) (slackapi.Result, bool, error) {
	key := listMethods[list].key
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
		if _, within := call.As.(caller); within {
			return nil, false, nil
		}
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, true, err
		}
		asked, err := names(call, "channel_ids")
		if err != nil || len(asked) != 1 {
			return nil, false, nil
		}
		channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, asked[0])
		if err != nil {
			return nil, false, nil
		}
		host, elsewhere := w.hostElsewhere(ctx, me.data, channel)
		if !elsewhere || host.ID == "" || !host.Connected() || outsiderRuns(ctx, me.data, me.workspace.ID) == store.RunsNone {
			return nil, false, nil
		}
		answer, err := w.channelWorkflowsList(list)(ctx, call)
		if err != nil {
			return nil, true, err
		}
		theirs, err := w.hostListed(ctx, me, host, list, channel.ID)
		listed, _ := answer[key].([]channelWorkflowsWire)
		if err != nil || len(listed) != 1 {
			// What the host can't say now leaves the channel's own.
			return answer, true, nil
		}
		origin := strings.TrimSuffix(host.Address, strings.TrimSuffix(Prefix, "/"))
		for at := range theirs {
			// Another copy's is at its own server.
			if theirs[at].Origin == "" {
				theirs[at].Origin = origin
			}
		}
		listed[0].Triggers = append(append([]channelTriggerWire{}, theirs...), listed[0].Triggers...)
		return answer, true, nil
	}
}
