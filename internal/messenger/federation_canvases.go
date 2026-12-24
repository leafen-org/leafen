package messenger

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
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
	"conversations.tabs.reorder": true, "conversations.tabs.setPostUpdates": true, "conversations.canvases.create": true, canvasesCreateMethod: true,
	canvasesInfoMethod: true, canvasesConnectMethod: true, canvasesGetContentMethod: true, canvasesSectionsLookupMethod: true, canvasesEditMethod: true,
	canvasesVersionsListMethod: true, canvasesVersionsGetMethod: true, canvasesVersionsRestoreMethod: true,
	// A list made as a channel's tab names the channel (slackLists.create's
	// channel_id, the messenger's own); the rest name the list.
	slackListsCreateMethod: true, slackListsFillMethod: true, slackListsInfoMethod: true, slackListsUpdateMethod: true, slackListsItemsListMethod: true, slackListsItemsInfoMethod: true,
	slackListsItemsCreateMethod: true, slackListsItemsUpdateMethod: true, slackListsItemsMoveMethod: true, slackListsItemsArchiveMethod: true,
	slackListsItemsDeleteMethod: true, slackListsItemsDeleteMultipleMethod: true, slackListsItemsRestoreMethod: true, slackListsColumnsEditMethod: true, slackListsViewsEditMethod: true,
	slackListsVersionsListMethod: true, slackListsVersionsGetMethod: true, slackListsVersionsRestoreMethod: true,
	slackListsDownloadStartMethod: true, slackListsDownloadGetMethod: true, slackListsItemsHistoryMethod: true,
	// A canvas's comments, with the files in them, and the reactions on its
	// lines are kept beside it.
	"files.comments.list": true, "files.comments.add": true, "files.comments.edit": true, "files.comments.delete": true, "files.comments.resolve": true,
	"files.reactions.list": true, "files.reactions.add": true, "files.reactions.remove": true,
	// What a channel says of itself and what is pinned in it are its host's,
	// told to every copy.
	"conversations.setTopic": true, "conversations.setPurpose": true, "pins.add": true, "pins.remove": true,
	// A group direct message with them is made a private channel there.
	conversationsMpimToPrivateMethod: true,
	// So are the links at its top, and the folders they are in.
	"bookmarks.add": true, "bookmarks.edit": true, "bookmarks.list": true, "bookmarks.move": true, "bookmarks.remove": true,
	"bookmarks.folders.add": true, "bookmarks.folders.list": true, "bookmarks.folders.remove": true, "bookmarks.folders.rename": true,
	// Who may post in it, answer in its threads and change its tabs are its
	// host's rules, which keep the host's people and the copy's alike.
	"conversations.rules": true,
}

// keptFile is the canvas or list a call or an answer names.
func keptFile(args map[string]any) string {
	return cmpOr(mcpArg(args, "canvas_id"), mcpArg(args, "list_id"))
}

// namedFile is the canvas or list one of remoteMethods names: by its file,
// for its comments and reactions.
func namedFile(method string, args map[string]any) string {
	if strings.HasPrefix(method, "files.") {
		return mcpArg(args, "file")
	}
	return keptFile(args)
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
	case "list", "info", "get", "getContent", "lookup", "connect", "rules":
		return true
	}
	return false
}

// elsewhere asks a shared channel's host to run a method for the caller when
// the channel or canvas it names is kept there.
func (w *web) elsewhere(ctx context.Context, call *slackapi.Call, method string) (slackapi.Result, bool, error) {
	inside, within := call.As.(caller)
	if within && inside.remote != "" {
		return w.relayed(ctx, inside, call, method)
	}
	if within && readsOnly(method) {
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
				// A canvas or a list of this server's put at the top of the
				// host's channel stays here.
				if file, access, err := w.givenByID(ctx, me, arg(call, "file_id")); err == nil && method == "conversations.tabs.add" && fileKeeper(file) == "" {
					answer, err := w.tabKeptHere(ctx, me, call, host, channel, file, access)
					return answer, true, err
				}
				server = host.ID
				// Its own people's workspace says whether they may.
				if method == conversationsMpimToPrivateMethod {
					if err := w.mayMakeGroupPrivate(ctx, me); err != nil {
						return nil, true, err
					}
				}
			}
		}
	}
	linked := ""
	if id := namedFile(method, call.Args); server == "" && id != "" {
		if server = keeperOf(ctx, me.data, id); server == "" && !within {
			if server = w.linkedKeeper(ctx, me, method, call, id); server != "" {
				linked = id
			}
		}
		call = withoutOrigin(call)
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
	if method == filesCommentsAddMethod {
		call, err = w.filesOnTheWay(ctx, me, known, call, map[string]any{"file": arg(call, "file")})
	} else {
		call, err = w.bringNamed(ctx, me, known, method, call)
	}
	if err != nil {
		return nil, true, err
	}
	answer, err := w.askKeeper(ctx, me, known, method, call, nil)
	if err != nil {
		return nil, true, err
	}
	// Met by its link, it is opened and written in as those of its tabs are.
	if linked != "" {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepRemoteCanvas(linked, server) }); err != nil {
			return nil, true, err
		}
	}
	// The channel is answered as it is here, by its name here.
	if about, ok := answer["channel"].(map[string]any); ok && (method == conversationsSetTopicMethod || method == conversationsSetPurposeMethod) {
		if channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, cmpOr(arg(call, "channel_id"), arg(call, "channel"))); err == nil {
			object := conversationObject(me, channel, nil)
			object.Topic, object.Purpose = saidAbout(me, about["topic"], object.Topic), saidAbout(me, about["purpose"], object.Purpose)
			answer["channel"] = object
		}
	}
	return slackapi.Result(answer), true, nil
}

// askKeeper runs a method on the server that keeps what it names, as the
// caller (one more thing told with it, the file a tab puts there), and
// answers as this server would: its canvases and lists noted as that
// server's, a list's download and a canvas's live document by way of here.
func (w *web) askKeeper(ctx context.Context, me caller, known store.RemoteServer, method string, call *slackapi.Call, file map[string]any) (map[string]any, error) {
	asked := map[string]any{"method": method, "args": call.Args, "user": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me),
		"workflows": outsiderRuns(ctx, me.data, me.workspace.ID)}}
	if file != nil {
		asked["file"] = file
	}
	answer, err := w.federate(ctx, me.data, known.Address, "api.call", asked)
	if err != nil {
		var refusal *slackapi.Error
		if asRefusal(err, &refusal) {
			return nil, refusal
		}
		return nil, slackapi.Refuse("remote_unreachable")
	}
	delete(answer, "ok")
	w.noteCanvases(ctx, me.data, known.ID, answer)
	if strings.HasPrefix(method, "files.comments.") {
		w.keptComments(ctx, me, known.ID, arg(call, "file"), answer)
	}
	if method == slackListsDownloadGetMethod {
		if answer["download_url"], err = w.hostListAddress(ctx, me, call, mcpArg(answer, "download_url")); err != nil {
			return nil, err
		}
	}
	if method == canvasesConnectMethod {
		return w.canvases.passThrough(me, known, answer)
	}
	return answer, nil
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
	// One of this server's own stays its own.
	files = slices.DeleteFunc(files, func(id string) bool {
		file, err := data.FileByID(ctx, id)
		return !store.RemoteIDOK(id) || err == nil && fileKeeper(file) == ""
	})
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
		User   struct{ ID, Name, Workflows string }
		// File is a canvas or a list of the asking server's a tab puts here.
		File *keptThere `json:"file"`
	}
	if err := json.Unmarshal(body, &asked); err != nil || !remoteMethods[asked.Method] && !filesAskedOf(asked.Method) {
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
	heardRuns(ctx, data, user.PK, asked.User.Workflows)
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
	} else if file, err := data.FileByID(ctx, namedFile(asked.Method, asked.Args)); err == nil {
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
	if err := w.refuseFilesAsked(ctx, me, asked.Method, asked.Args); err != nil {
		return nil, err
	}
	if asked.File != nil {
		if err := w.keepTabbed(ctx, me, asked.Method, asked.Args, *asked.File); err != nil {
			return nil, err
		}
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
		Title string         `json:"title"`
		Yours []string       `json:"yours"`
	}
	if err := json.Unmarshal(body, &told); err != nil || !store.RemoteIDOK(told.File) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	keeper := "S" + strings.ToUpper(fingerprint(key))
	if server, err := data.RemoteCanvas(ctx, told.File); err != nil || server != keeper {
		return map[string]any{}, nil
	}
	// Who updated it is said in the channels kept here, and told no further.
	if told.Event["type"] == canvasUpdatedEvent {
		w.canvases.updatedThere(ctx, data, keeper, told.File, told.Event, told.Yours)
		return map[string]any{}, nil
	}
	event, ok := eventOf(told.File, told.Event)
	if !ok {
		return map[string]any{}, nil
	}
	event = readAnew(event)
	if watching := w.live.Watchers(told.File); len(watching) > 0 {
		w.live.SendWatching(told.File, watching, event)
	}
	if letters := []rune(told.Title); len(letters) > mostTitle {
		told.Title = string(letters[:mostTitle])
	}
	w.keptThereChanged(ctx, data, keeper, told.File, told.Title, event)
	return map[string]any{}, nil
}
