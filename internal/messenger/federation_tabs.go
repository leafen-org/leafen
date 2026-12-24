package messenger

import (
	"context"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A canvas or a list stays with the server of the organization that made it,
// wherever it is shared: one of a copy's people may put one of the copy's at
// the top of the host's channel. The copy gives it to its copy of the channel,
// so whoever is in the channel may open it there, and tells the host, which
// keeps it as the copy's file (its address "leafen-host:<server>/<file>", as a
// copy keeps its host's): the tab and its title. Whoever opens it — on the
// host, or on another server the channel is shared with, by way of the host —
// is answered by the server that keeps it; what changes in it that server tells
// the host, and the host the other servers.

// keptThere is a canvas or a list of the asking server's that a tab puts in
// a channel kept here.
type keptThere struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Filetype string `json:"filetype"`
}

// fileKeeper is the server that keeps a file brought here from another, ""
// for one of this server's own.
func fileKeeper(file store.File) string {
	rest, ok := strings.CutPrefix(file.URL, hostFilePrefix)
	if !ok {
		return ""
	}
	server, _, _ := strings.Cut(rest, "/")
	return server
}

// keeperOf is the server that keeps a canvas or a list by its ID, "" for
// this one or one unknown.
func keeperOf(ctx context.Context, data *store.Store, id string) string {
	file, err := data.FileByID(ctx, id)
	if err == nil {
		return fileKeeper(file)
	}
	if errors.Is(err, store.ErrNotFound) {
		server, _ := data.RemoteCanvas(ctx, id)
		return server
	}
	return ""
}

// tabKeptHere puts a canvas or a list of this server's at the top of a
// channel another server keeps: the host adds the tab, then the copy here
// is given the file, as a tab gives it to a channel kept here.
func (w *web) tabKeptHere(ctx context.Context, me caller, call *slackapi.Call, host store.RemoteServer, channel store.Channel, file store.File, access string) (slackapi.Result, error) {
	if !host.Connected() {
		return nil, slackapi.Refuse("channel_not_found")
	}
	kind := map[bool]string{true: "lists", false: "canvases"}[file.Filetype == store.ListFiletype]
	for _, what := range []string{"connect", kind} {
		if err := w.refuseAcross(ctx, me, me.workspace.ID, what); err != nil {
			return nil, err
		}
	}
	gives, err := w.givesAtTop(ctx, me, file, access)
	if err != nil {
		return nil, err
	}
	answer, err := w.askKeeper(ctx, me, host, "conversations.tabs.add", call, map[string]any{"id": file.ID, "title": file.Title, "filetype": file.Filetype})
	if err != nil {
		return nil, err
	}
	if gives {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.GrantFile(file.PK, tabGrant(call, channel.PK)) }); err != nil {
			return nil, err
		}
	}
	w.announceGiven(ctx, me, file)
	// What it holds now says nothing in the host's channel; what it gains
	// does (canvas_said_elsewhere.go).
	if file.Filetype == store.CanvasFiletype {
		w.canvases.noteCanvasNow(ctx, me.data, file)
	}
	return slackapi.Result(answer), nil
}

// keepCopyAt keeps a canvas a person copied, at the top of a channel when one
// is named: one another server keeps has its host put it there, the canvas
// staying here.
func (w *web) keepCopyAt(ctx context.Context, call *slackapi.Call, me caller, made canvasdoc.Canvas, channel *store.Channel) (store.File, error) {
	if channel == nil {
		return w.keepCanvas(ctx, me, made, nil, false, false)
	}
	host, elsewhere := w.hostElsewhere(ctx, me.data, *channel)
	if !elsewhere {
		return w.keepCanvas(ctx, me, made, channel, false, false)
	}
	// An app or a workflow of this server would change its copy alone.
	if _, within := call.As.(caller); within {
		return store.File{}, slackapi.Refuse("channel_kept_elsewhere")
	} else if host.ID == "" {
		return store.File{}, slackapi.Refuse("remote_unreachable")
	}
	file, err := w.keepCanvas(ctx, me, made, nil, false, false)
	if err != nil {
		return file, err
	}
	_, err = w.tabKeptHere(ctx, me, &slackapi.Call{Args: map[string]any{"channel": channel.ID, "file_id": file.ID}}, host, *channel, file, "owner")
	return file, err
}

// keepTabbed keeps the asking server's canvas or list a tab of a channel
// here names, for the tab to stand on.
func (w *web) keepTabbed(ctx context.Context, me caller, method string, args map[string]any, file keptThere) error {
	if method != "conversations.tabs.add" || file.ID != mcpArg(args, "file_id") {
		return slackapi.Refuse("invalid_arguments")
	}
	title := file.Title
	if letters := []rune(title); len(letters) > mostTitle {
		title = string(letters[:mostTitle])
	}
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.KeepElsewhere(store.OldFile{ID: file.ID, Org: me.workspace.Org, Title: title, Filetype: file.Filetype, User: me.user.PK,
			URL: hostFilePrefix + me.remote + "/" + file.ID}, me.remote, w.now())
	})
	if errors.Is(err, store.ErrAnothers) {
		return slackapi.Refuse("file_not_found")
	}
	return wordsRefused(err)
}

// relayed asks the server that keeps a canvas or a list a person of another
// server names, when it is neither this one nor theirs: one of a third
// server's, a tab of a channel kept here. That server knows them as this
// one's, as it knows the channel's people.
func (w *web) relayed(ctx context.Context, me caller, call *slackapi.Call, method string) (slackapi.Result, bool, error) {
	id := namedFile(method, call.Args)
	if id == "" || cmpOr(arg(call, "channel_id"), arg(call, "channel")) != "" {
		return nil, false, nil
	}
	server := keeperOf(ctx, me.data, id)
	if server == "" || server == me.remote {
		return nil, false, nil
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		return nil, true, slackapi.Refuse("canvas_not_found")
	}
	if method == filesCommentsAddMethod {
		if call, err = w.filesOnTheWay(ctx, me, known, call, map[string]any{"file": id}); err != nil {
			return nil, true, err
		}
	}
	answer, err := w.askKeeper(ctx, me, known, method, call, nil)
	if err != nil {
		return nil, true, err
	}
	return slackapi.Result(answer), true, nil
}

// tellServers tells the servers a canvas or a list kept here is a tab on of
// a change to it, with its title now.
func (w *web) tellServers(ctx context.Context, data *store.Store, id string, event realtime.Event) {
	if servers, err := data.TabServers(ctx, id); err == nil {
		w.toServers(ctx, data, servers, id, event, "")
	}
}

// toServers sends a change to a canvas or a list to some servers but one.
func (w *web) toServers(ctx context.Context, data *store.Store, servers []string, id string, event realtime.Event, except string) {
	if w.federation == nil || len(servers) == 0 {
		return
	}
	title := ""
	if file, err := data.FileByID(ctx, id); err == nil {
		title = file.Title
	}
	for _, server := range servers {
		if server != except {
			w.outbox.put(serverTarget+server, map[string]any{"op": "file.event", "file": id, "event": event, "title": title})
			w.federation.send(server)
		}
	}
}

// keptThereChanged is a change its keeper told of a canvas or a list here:
// one kept as its tab is told its title, or that it went, and the channels
// it is a tab of their tabs anew; the servers they are shared with hear of
// it from here.
func (w *web) keptThereChanged(ctx context.Context, data *store.Store, keeper, id, title string, event realtime.Event) {
	kind, _ := event["type"].(string)
	changed := false
	if err := data.Write(ctx, func(writer *store.Writer) (err error) {
		changed, err = writer.TellElsewhere(id, hostFilePrefix+keeper+"/"+id, title, kind == "file_deleted", w.now())
		return err
	}); err == nil && changed {
		if channels, err := data.TabbedIn(ctx, id); err == nil {
			for _, channel := range channels {
				w.tabsChanged(ctx, data, channel)
			}
		}
	}
	if servers, err := data.TabServers(ctx, id); err == nil {
		w.toServers(ctx, data, servers, id, event, keeper)
	}
}

// tabsChanged tells a conversation's people, by its ID, that its tabs
// changed.
func (w *web) tabsChanged(ctx context.Context, data *store.Store, id string) {
	pk, err := data.ConversationPK(ctx, id)
	if err != nil {
		return
	}
	tabs, err := data.Tabs(ctx, pk)
	if err != nil {
		return
	}
	if accounts, err := data.MemberAccounts(ctx, pk); err == nil {
		w.live.Send(accounts, tabsChangedEvent(id, tabs))
	}
}
