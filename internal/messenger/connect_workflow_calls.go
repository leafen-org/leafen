package messenger

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Someone here uses a workflow of another server — one whose link was
// shared with them, or whose message's button they press — through this
// server: it asks that server to run the method for them, signed, as they
// are known there (workflow.call), once their workspace lets them run other
// organizations' workflows. The run is that server's; it tells this one how
// the run stands for its person (workflow.run), whose screens draw its form
// as one of this server's, and their answer goes back the same way.

// outsiderMethods are those a server may ask for one of its people about a
// workflow of this one's.
var outsiderMethods = map[string]bool{workflowsInfoMethod: true, workflowsTriggersTripMethod: true, workflowsStepsSubmitMethod: true, workflowsStepsPressMethod: true,
	workflowsFeaturedListMethod: true, workflowsBookmarksListMethod: true, "workflows.steps.upload": true, workflowsRunsCancelMethod: true}

func (w *web) registerOutsideWorkflows(api *slackapi.API) {
	api.Around(workflowsInfoMethod, w.startElsewhere(workflowsInfoMethod))
	api.Around(workflowsTriggersTripMethod, w.startElsewhere(workflowsTriggersTripMethod))
	api.Around(workflowsStepsSubmitMethod, w.submitElsewhere)
	api.Around(workflowsStepsPressMethod, w.pressElsewhere)
	api.Around(workflowsRunsCancelMethod, w.cancelElsewhere)
	api.Around(workflowsRunsWaitingMethod, w.waitingElsewhere)
	for list, one := range listMethods {
		api.Around(one.methods["list"], w.listedElsewhere(list))
	}
}

// keeperAt is the connected server at a link's origin, for someone here who
// may run other organizations' workflows; nil for this server's own.
func (w *web) keeperAt(ctx context.Context, me caller, origin string) (*store.RemoteServer, error) {
	origin = strings.TrimRight(origin, "/")
	if origin == "" || origin == w.origin() {
		return nil, nil
	}
	known, err := me.data.RemoteServerAt(ctx, origin+strings.TrimSuffix(Prefix, "/"))
	// One the caller meets in a channel another server keeps is introduced
	// by that one (connect_homes.go).
	if errors.Is(err, store.ErrNotFound) && w.meetAt(ctx, me, origin) {
		known, err = me.data.RemoteServerAt(ctx, origin+strings.TrimSuffix(Prefix, "/"))
	}
	if err != nil || !known.Connected() {
		return nil, slackapi.Refuse("workflow_not_found")
	}
	if outsiderRuns(ctx, me.data, me.workspace.ID) == store.RunsNone {
		return nil, slackapi.Refuse("restricted_action")
	}
	return &known, nil
}

// askWorkflowKeeper runs a method on the server keeping a workflow, as the
// caller. Its answer may come with a run for them: it is noted as theirs.
func (w *web) askWorkflowKeeper(ctx context.Context, me caller, known store.RemoteServer, method string, args map[string]any) (slackapi.Result, error) {
	// Its form may be told before the answer comes.
	w.sentWords.note(wordOf(0, me.user.PK, "workflow", known.ID), w.now())
	asked := map[string]any{"method": method, "args": args, "user": map[string]any{"id": me.user.ID, "name": w.callerName(ctx, me),
		"workflows": outsiderRuns(ctx, me.data, me.workspace.ID)}}
	answer, err := w.federate(ctx, me.data, known.Address, "workflow.call", asked)
	var refusal *slackapi.Error
	// One that server met only through a third is introduced by it, once.
	if asRefusal(err, &refusal) && refusal.Code == "user_not_found" && w.meetAt(ctx, me, strings.TrimSuffix(known.Address, strings.TrimSuffix(Prefix, "/"))) {
		answer, err = w.federate(ctx, me.data, known.Address, "workflow.call", asked)
	}
	if err != nil && !asRefusal(err, &refusal) {
		return nil, slackapi.Refuse("remote_unreachable")
	} else if err != nil {
		return nil, refusal
	}
	delete(answer, "ok")
	if run := mcpArg(answer, "run_id"); run != "" {
		if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.NoteRemoteRun(run, known.ID, me.user.PK, w.now()) }); err != nil {
			return nil, err
		}
	}
	return slackapi.Result(answer), nil
}

// startElsewhere asks for a workflow by its link at another server's
// address: what its card shows, or that it starts.
func (w *web) startElsewhere(method string) func(context.Context, *slackapi.Call) (slackapi.Result, bool, error) {
	return func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
		if _, within := call.As.(caller); within || arg(call, "origin") == "" {
			return nil, false, nil
		}
		me, err := w.people.member(ctx, call)
		if err != nil {
			return nil, true, err
		}
		known, err := w.keeperAt(ctx, me, arg(call, "origin"))
		if known == nil || err != nil {
			return nil, err != nil, err
		}
		args := maps.Clone(call.Args)
		delete(args, "origin")
		// Where it was started is the channel shared with that server, if
		// it is one.
		if channel := arg(call, "channel"); channel != "" {
			if here, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel); err != nil || !w.sharedWithServer(ctx, me.data, here, known.ID) {
				delete(args, "channel")
			}
		}
		delete(args, "canvas")
		answer, err := w.askWorkflowKeeper(ctx, me, *known, method, args)
		if workflow, ok := answer["workflow"].(map[string]any); ok {
			// Its card starts it at that server.
			workflow["origin"] = strings.TrimRight(arg(call, "origin"), "/")
		}
		return answer, true, err
	}
}

// sharedWithServer says whether a conversation here is one a server keeps or
// shares with this one.
func (w *web) sharedWithServer(ctx context.Context, data *store.Store, channel store.Channel, server string) bool {
	if host, elsewhere := w.hostElsewhere(ctx, data, channel); elsewhere {
		return host.ID == server
	}
	shared, err := data.SharedServers(ctx, channel.PK)
	if err != nil {
		return false
	}
	for _, one := range shared {
		if one.ID == server {
			return true
		}
	}
	return false
}

// submitElsewhere sends a form's answers to the server whose run waits for
// them.
func (w *web) submitElsewhere(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
	if _, within := call.As.(caller); within {
		return nil, false, nil
	}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, true, err
	}
	id := arg(call, "run_id")
	if _, err := me.data.RunByID(ctx, id); !errors.Is(err, store.ErrNotFound) {
		return nil, false, nil
	}
	run, err := me.data.RemoteRunByID(ctx, id)
	if err != nil || run.User != me.user.PK {
		return nil, false, nil
	}
	known, err := me.data.RemoteServerByID(ctx, run.Server)
	if err != nil || !known.Connected() {
		return nil, true, slackapi.Refuse("remote_unreachable")
	}
	if outsiderRuns(ctx, me.data, me.workspace.ID) == store.RunsNone {
		return nil, true, slackapi.Refuse("restricted_action")
	}
	args := maps.Clone(call.Args)
	if err := w.answersThere(ctx, me, known, run, args); err != nil {
		return nil, true, err
	}
	answer, err := w.askWorkflowKeeper(ctx, me, known, workflowsStepsSubmitMethod, args)
	w.settleRemoteRun(ctx, me, run, err)
	return answer, true, err
}

// settleRemoteRun puts away a run its server says waits for nothing of
// theirs any longer.
func (w *web) settleRemoteRun(ctx context.Context, me caller, run store.RemoteRun, err error) {
	var refusal *slackapi.Error
	if !asRefusal(err, &refusal) || refusal.Code != "already_answered" && refusal.Code != "workflow_not_found" && refusal.Code != "restricted_action" {
		return
	}
	_ = me.data.Write(ctx, func(writer *store.Writer) error { return writer.TellRemoteRun(run.ID, run.Run, false, w.now()) })
}

// pressElsewhere sends the press of a button of another server's workflow's
// message to that server, whose run waits for it.
func (w *web) pressElsewhere(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
	if _, within := call.As.(caller); within {
		return nil, false, nil
	}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, true, err
	}
	parts := strings.Split(arg(call, "value"), "|")
	if len(parts) != 3 {
		return nil, false, nil
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, false, nil
	}
	if _, err := me.data.OutsiderOf(ctx, message.User); err != nil {
		return nil, false, nil
	}
	// Its workflow is at the writer's own server: one met through a channel
	// another keeps is introduced by that one (connect_homes.go).
	known, _, err := w.reachHome(ctx, me, message.User)
	if err != nil {
		return nil, true, slackapi.Refuse("remote_unreachable")
	}
	if outsiderRuns(ctx, me.data, me.workspace.ID) == store.RunsNone {
		return nil, true, slackapi.Refuse("restricted_action")
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.NoteRemoteRun(parts[0], known.ID, me.user.PK, w.now()) }); err != nil {
		return nil, true, slackapi.Refuse("restricted_action")
	}
	_, err = w.askWorkflowKeeper(ctx, me, known, workflowsStepsPressMethod, map[string]any{"channel": channel.ID, "ts": arg(call, "ts"), "value": arg(call, "value")})
	return slackapi.Answer(workflowPressedAnswer{Channel: channel.ID}), true, err
}

// waitingElsewhere adds to the forms that wait for the caller those of
// other servers' runs, all in one order — the latest change first — a page
// at a time, so every one comes on some page.
func (w *web) waitingElsewhere(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
	if _, within := call.As.(caller); within {
		return nil, false, nil
	}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, true, err
	}
	most := more(call, 50)
	before, after := keyset(call)
	here, err := w.runsWaiting(ctx, me, before, after, most+1)
	if err != nil {
		return nil, true, err
	}
	remote, err := me.data.RemoteRunsWaitingFor(ctx, me.user.PK, before, after, most+1)
	if err != nil {
		return nil, true, err
	}
	for _, run := range remote {
		one := waitingRun{at: run.UpdatedAt, id: run.ID, object: &runWire{}}
		if json.Unmarshal([]byte(run.Run), one.object) != nil {
			one.object = nil
		}
		here = append(here, one)
	}
	slices.SortFunc(here, func(a, b waitingRun) int {
		if a.at != b.at {
			return cmp.Compare(b.at, a.at)
		}
		return strings.Compare(b.id, a.id)
	})
	return waitingPage(here, most), true, nil
}

// takeWorkflowCall runs one of outsiderMethods for a person of the server
// asking, on a workflow of this one's they may use.
func (w *web) takeWorkflowCall(ctx context.Context, data *store.Store, _ string, key ed25519.PublicKey, body []byte) (map[string]any, error) {
	var asked struct {
		Method string         `json:"method"`
		Args   map[string]any `json:"args"`
		User   struct{ ID, Name, Workflows string }
	}
	if err := json.Unmarshal(body, &asked); err != nil || !outsiderMethods[asked.Method] {
		return nil, slackapi.Refuse("unknown_method")
	}
	server := "S" + strings.ToUpper(fingerprint(key))
	if known, err := data.RemoteServerByID(ctx, server); err != nil || !known.Connected() {
		return nil, slackapi.Refuse("not_connected")
	}
	// Someone never met here is nobody here.
	user, err := data.RemoteUserOf(ctx, server, asked.User.ID)
	if err != nil {
		return nil, slackapi.Refuse("user_not_found")
	}
	heardRuns(ctx, data, user.PK, asked.User.Workflows)
	me := caller{data: data, user: user, remote: server}
	if asked.Method == workflowsFeaturedListMethod || asked.Method == workflowsBookmarksListMethod {
		// A channel shared with that server, its workflows as they may run them.
		if me.workspace, err = w.sharedChannelPlace(ctx, data, server, user, mcpArg(asked.Args, "channel_ids")); err != nil {
			return nil, err
		}
	} else {
		workflow, err := w.askedWorkflow(ctx, data, asked.Method, asked.Args)
		if err != nil {
			return nil, err
		}
		workspace, ok := workspaceByID(ctx, data, workflow.Workspace)
		if !ok {
			return nil, slackapi.Refuse("workflow_not_found")
		}
		me.workspace = workspace
		if _, err := w.outsiderWorkflow(ctx, me, workflow); err != nil {
			return nil, err
		}
		if asked.Method == "workflows.steps.upload" {
			return w.formUpload(ctx, me, asked.Args)
		}
	}
	answer, err := w.api.Do(ctx, asked.Method, me, w.origin(), asked.Args)
	if err != nil {
		return nil, err
	}
	said := map[string]any(answer)
	if object, ok := said["workflow"].(workflowWire); ok {
		if people, err := data.NamesOf(ctx, []string{object.CreatedBy}); err == nil {
			name := people[object.CreatedBy]
			object.CreatedByName = &name
			said["workflow"] = object
		}
	}
	if theirs, err := data.TheirIDs(ctx, server); err == nil {
		said, _ = theirIDs(said, theirs).(map[string]any)
	}
	return said, nil
}

// sharedChannelPlace is the workspace of a channel kept here and shared with
// a server, one of whose people is in it.
func (w *web) sharedChannelPlace(ctx context.Context, data *store.Store, server string, user store.User, id string) (store.Workspace, error) {
	pk, err := data.ConversationPK(ctx, id)
	if err != nil {
		return store.Workspace{}, slackapi.Refuse("channel_not_found")
	}
	channel, err := data.ChannelByPK(ctx, user.PK, pk)
	if err != nil || !channel.IsMember || !w.sharedWithServer(ctx, data, channel, server) {
		return store.Workspace{}, slackapi.Refuse("channel_not_found")
	}
	workspace, ok := workspaceByID(ctx, data, firstWorkspace(channel))
	if !ok {
		return store.Workspace{}, slackapi.Refuse("channel_not_found")
	}
	return workspace, nil
}

// workspaceByID is a workspace by its ID.
func workspaceByID(ctx context.Context, data *store.Store, id string) (store.Workspace, bool) {
	all, err := data.Workspaces(ctx)
	if err != nil {
		return store.Workspace{}, false
	}
	for _, one := range all {
		if one.ID == id {
			return one, true
		}
	}
	return store.Workspace{}, false
}

// askedWorkflow is the workflow a call of outsiderMethods is about: by its
// link or ID, by its run, or by the run its button's press goes on with.
func (w *web) askedWorkflow(ctx context.Context, data *store.Store, method string, args map[string]any) (store.Workflow, error) {
	id := mcpArg(args, "workflow_id")
	switch method {
	case workflowsStepsSubmitMethod, workflowsStepsPressMethod, "workflows.steps.upload", workflowsRunsCancelMethod:
		run := mcpArg(args, "run_id")
		if method == workflowsStepsPressMethod {
			run, _, _ = strings.Cut(mcpArg(args, "value"), "|")
		}
		found, err := data.RunByID(ctx, run)
		if err != nil {
			return store.Workflow{}, slackapi.Refuse("already_answered")
		}
		id = found.Workflow
	default:
		if link := mcpArg(args, "link"); link != "" {
			named, err := data.WorkflowByLink(ctx, link)
			if err != nil {
				return store.Workflow{}, slackapi.Refuse("workflow_not_found")
			}
			id = named.ID
		}
	}
	workflow, err := data.WorkflowByID(ctx, id)
	if err != nil || workflow.Deleted {
		return store.Workflow{}, slackapi.Refuse("workflow_not_found")
	}
	return workflow, nil
}
