package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A shared channel's tabs and canvases stay with the server that keeps the
// channel. A copy's people work on them there, as themselves: the copy asks
// its host to run one of a few methods for its person (api.call, signed),
// and keeps which server keeps each canvas it heard of; a canvas's live
// document is the host's room, which the copy joins for its person's screen
// and passes through (canvas_proxy.go).

// remoteMethods are the methods a copy may ask its host to run for one of
// its people.
var remoteMethods = map[string]bool{
	"conversations.tabs.list": true, "conversations.tabs.add": true, "conversations.tabs.remove": true, "conversations.tabs.rename": true,
	"conversations.tabs.reorder": true, "conversations.tabs.setPostUpdates": true, "conversations.canvases.create": true, "canvases.create": true,
	"canvases.info": true, "canvases.connect": true, "canvases.getContent": true, "canvases.sections.lookup": true, "canvases.edit": true,
	"canvases.versions.list": true, "canvases.versions.get": true, "canvases.versions.restore": true,
	// A list made as a channel's tab names the channel (slackLists.create's
	// channel_id, the messenger's own); the rest name the list.
	"slackLists.create": true, "slackLists.info": true, "slackLists.update": true, "slackLists.items.list": true, "slackLists.items.info": true,
	"slackLists.items.create": true, "slackLists.items.update": true, "slackLists.items.move": true, "slackLists.items.archive": true,
	"slackLists.items.delete": true, "slackLists.items.deleteMultiple": true, "slackLists.columns.edit": true, "slackLists.views.edit": true,
	"slackLists.versions.list": true, "slackLists.versions.get": true, "slackLists.versions.restore": true,
	// What a channel says of itself and what is pinned in it are its host's,
	// told to every copy.
	"conversations.setTopic": true, "conversations.setPurpose": true, "pins.add": true, "pins.remove": true,
}

// keptFile is the canvas or list a call names.
func keptFile(args map[string]any) string {
	return cmpOr(mcpArg(args, "canvas_id"), mcpArg(args, "list_id"))
}

// registerSharedCanvases has those methods asked of the host when what they
// name is kept on another server.
func (w *web) registerSharedCanvases(api *slackapi.API) {
	for name := range remoteMethods {
		api.Around(name, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
			return w.elsewhere(ctx, call, name)
		})
	}
}

// readsOnly says one of remoteMethods changes nothing.
func readsOnly(method string) bool {
	switch method[strings.LastIndex(method, ".")+1:] {
	case "list", "info", "get", "getContent", "lookup", "connect":
		return true
	}
	return false
}

// elsewhere asks a shared channel's host to run a method for the caller when
// the channel or canvas it names is kept there.
func (w *web) elsewhere(ctx context.Context, call *slackapi.Call, method string) (slackapi.Result, bool, error) {
	inside, within := call.As.(caller)
	if within && (inside.remote != "" || readsOnly(method)) {
		return nil, false, nil
	}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, false, nil
	}
	server := ""
	if id := cmpOr(arg(call, "channel_id"), arg(call, "channel")); id != "" {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id); err == nil {
			if host, ok := w.hostElsewhere(ctx, me.data, channel); ok && host.ID == "" {
				return nil, true, slackapi.Refuse("remote_unreachable")
			} else if ok && within {
				// An app or a workflow of this server would change its copy
				// alone.
				return nil, true, slackapi.Refuse("channel_kept_elsewhere")
			} else if ok {
				server = host.ID
			}
		}
	}
	if id := keptFile(call.Args); server == "" && id != "" {
		if file, err := me.data.FileByID(ctx, id); err == nil {
			if rest, ok := strings.CutPrefix(file.URL, hostFilePrefix); ok {
				server, _, _ = strings.Cut(rest, "/")
			}
		} else if errors.Is(err, store.ErrNotFound) {
			server, _ = me.data.RemoteCanvas(ctx, id)
		}
	}
	if server == "" || within {
		return nil, false, nil
	}
	known, err := me.data.RemoteServerByID(ctx, server)
	if err != nil || !known.Connected() {
		return nil, true, slackapi.Refuse("channel_not_found")
	}
	if err := w.refuseAcross(ctx, me, me.workspace.ID, cmpOr(connectKind(method), "connect")); err != nil {
		return nil, true, err
	}
	if line := topicLine(method, call); line != "" {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, cmpOr(arg(call, "channel_id"), arg(call, "channel"))); err == nil {
			w.sentWords.note(wordOf(channel.PK, me.user.PK, "said", line), w.now())
		}
	}
	answer, err := w.federate(ctx, me.data, known.Address, "api.call", map[string]any{"method": method, "args": call.Args,
		"user": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me)}})
	if err != nil {
		var refusal *slackapi.Error
		if asRefusal(err, &refusal) {
			return nil, true, refusal
		}
		return nil, true, slackapi.Refuse("remote_unreachable")
	}
	delete(answer, "ok")
	// The channel is answered as it is here, by its name here.
	if about, ok := answer["channel"].(map[string]any); ok && (method == conversationsSetTopicMethod || method == conversationsSetPurposeMethod) {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, cmpOr(arg(call, "channel_id"), arg(call, "channel"))); err == nil {
			object := conversationObject(me, channel, nil)
			object.Topic, object.Purpose = saidAbout(me, about["topic"], object.Topic), saidAbout(me, about["purpose"], object.Purpose)
			answer["channel"] = object
		}
	}
	w.noteCanvases(ctx, me.data, server, answer)
	if method == "canvases.connect" {
		answer, err = w.canvases.passThrough(me, known, answer)
		if err != nil {
			return nil, true, err
		}
	}
	return slackapi.Result(answer), true, nil
}

// topicLine is what a channel's line says as a call sets its topic or
// description, "" for any other call.
func topicLine(method string, call *slackapi.Call) string {
	switch method {
	case "conversations.setTopic":
		topic, _ := call.Args["topic"].(string)
		return topicSet + topic
	case "conversations.setPurpose":
		purpose, _ := call.Args["purpose"].(string)
		return purposeSet + purpose
	}
	return ""
}

// noteCanvases keeps which server keeps the canvases and lists an answer of
// it names.
func (w *web) noteCanvases(ctx context.Context, data *store.Store, server string, answer map[string]any) {
	files := []string{}
	if id := keptFile(answer); id != "" {
		files = append(files, id)
	}
	tabs, _ := answer["tabs"].([]any)
	for _, one := range tabs {
		tab, _ := one.(map[string]any)
		detail, _ := tab["data"].(map[string]any)
		if id := mcpArg(detail, "file_id"); id != "" {
			files = append(files, id)
		}
	}
	files = slices.DeleteFunc(files, func(id string) bool { return !store.RemoteIDOK(id) })
	if len(files) == 0 {
		return
	}
	_ = data.Write(ctx, func(writer *store.Writer) error {
		for _, file := range files {
			if err := writer.KeepRemoteCanvas(file, server); err != nil {
				return err
			}
		}
		return nil
	})
}

// takeCall runs one of remoteMethods for a person of the server asking, on
// a channel shared with it or a canvas of one.
func (w *web) takeCall(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Method string         `json:"method"`
		Args   map[string]any `json:"args"`
		User   struct{ ID, Name string }
	}
	if err := json.Unmarshal(body, &asked); err != nil || !remoteMethods[asked.Method] {
		return nil, slackapi.Refuse("unknown_method")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	user, err := data.RemoteUserOf(ctx, server, asked.User.ID)
	if err != nil {
		return nil, slackapi.Refuse("not_in_channel")
	}
	org := ""
	if id := cmpOr(mcpArg(asked.Args, "channel_id"), mcpArg(asked.Args, "channel")); id != "" {
		pk, err := data.ConversationPK(ctx, id)
		if err != nil {
			return nil, slackapi.Refuse("channel_not_found")
		}
		shared, err := data.SharedServers(ctx, pk)
		if err != nil || !slices.ContainsFunc(shared, func(one store.RemoteServer) bool { return one.ID == server }) {
			return nil, slackapi.Refuse("channel_not_found")
		}
		channel, err := data.ChannelByPK(ctx, user.PK, pk)
		if err != nil {
			return nil, err
		}
		org = channel.Org
	} else if file, err := data.FileByID(ctx, keptFile(asked.Args)); err == nil {
		org = file.Org
	} else {
		return nil, slackapi.Refuse("canvas_not_found")
	}
	workspace := store.Workspace{Org: org}
	if all, err := data.Workspaces(ctx); err == nil {
		for _, one := range all {
			if one.Org == org {
				workspace = one
				break
			}
		}
	}
	me := caller{data: data, user: user, workspace: workspace, remote: server}
	if err := w.refuseAcross(ctx, me, workspace.ID, cmpOr(connectKind(asked.Method), "connect")); err != nil {
		return nil, err
	}
	answer, err := w.api.Do(ctx, asked.Method, me, w.origin(), asked.Args)
	if err != nil {
		return nil, err
	}
	said := map[string]any(answer)
	// The asking server's people go by their IDs there.
	if theirs, err := data.TheirIDs(ctx, server); err == nil {
		said, _ = theirIDs(said, theirs).(map[string]any)
	}
	return said, nil
}

// takeFileEvent is a change to a canvas or list another server keeps, told
// to those watching it here.
func (w *web) takeFileEvent(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var told struct {
		File  string         `json:"file"`
		Event realtime.Event `json:"event"`
	}
	if err := json.Unmarshal(body, &told); err != nil || !store.RemoteIDOK(told.File) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if server, err := data.RemoteCanvas(ctx, told.File); err != nil || server != "S"+strings.ToUpper(fingerprint(key)) {
		return map[string]any{}, nil
	}
	event, ok := eventOf(told.File, told.Event)
	if watching := w.live.Watchers(told.File); ok && len(watching) > 0 {
		w.live.SendWatching(told.File, watching, event)
	}
	return map[string]any{}, nil
}
