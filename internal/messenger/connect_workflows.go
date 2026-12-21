package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// Workflows across organizations, as Slack Connect's workflow usage has it.
// A workflow runs on the server that keeps it, and that server says whether
// someone of another organization may start it or go on with it: its
// workspace lets people of other organizations run its workflows (those
// with steps of apps made elsewhere only where it lets those too), the
// workflow lets connected organizations find and run it, and it does
// nothing they may never do. The person's own server says whether they may
// run other organizations' workflows at all, and tells it with whatever it
// asks for them (outsiderRuns); what it never told is taken as no.

// neverForOutsiders are the steps a workflow someone of another
// organization starts or goes on with may not take, as Slack's: making or
// archiving a channel, making a user group or changing who is in one.
var neverForOutsiders = map[string]bool{"channel_create": true, "channel_archive": true, "group_create": true, "group_add": true, "group_remove": true}

// outsiderMay refuses someone of another organization a workflow, as what
// their server said they may run of other organizations' (runs).
func (w *web) outsiderMay(ctx context.Context, data *store.Store, workflow store.Workflow, definition workflowdoc.Definition, runs string) error {
	refused := slackapi.Refuse("restricted_action")
	set, err := settingsOf(ctx, data, workflow.Workspace)
	if err != nil {
		return err
	}
	outside, err := data.WorkflowOutside(ctx, workflow.ID)
	if err != nil {
		return found(err, "workflow_not_found")
	}
	// One its managers alone may use is used by nobody else; one that starts
	// at words someone writes never by someone of another organization.
	if !set.ConnectOn || !set.OutsideRuns || !outside || workflow.Usable == "managers" || runs != store.RunsPlain && runs != store.RunsConnectors ||
		definition.Trigger.Type == workflowdoc.Keyword {
		return refused
	}
	connectors := false
	// A step of an app made in the workflow's own organization is a custom
	// step of its members', which they may never run; one of an app made
	// elsewhere is a connector's, and one asking their own sign-in there
	// they may never run either.
	look := func(app string, signIn bool) {
		made, err := data.AppByID(ctx, app)
		connectors = true
		if err != nil || made.Org == "" || made.Org == workflow.Org || signIn {
			outside = false
		}
	}
	definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		if neverForOutsiders[step.Type] {
			outside = false
		}
		if app, _, ok := step.App(); ok {
			look(app, asksStarter(step))
		}
	})
	if workflow.App != "" {
		one, err := w.installedIn(ctx, store.Workspace{ID: workflow.Workspace, Org: workflow.Org}, workflow.App)
		if err != nil {
			return refused
		}
		look(workflow.App, len(workflowAuths(one.manifest, one.manifest.Workflows[workflow.AppWorkflow], ofStarter)) > 0)
	}
	if !outside || connectors && (!set.OutsideConnectors || runs != store.RunsConnectors) {
		return refused
	}
	return nil
}

// asksStarter says whether an app's step is given the sign-in of whoever
// started its workflow.
func asksStarter(step workflowdoc.Step) bool {
	for _, raw := range step.Inputs {
		if sourceOf(raw) == ofStarter {
			return true
		}
	}
	return false
}

// theirsRun is what a workspace's members may run of other organizations'
// workflows, as its server tells the others.
func theirsRun(set settings) string {
	switch {
	case !set.ConnectOn || !set.TheirsRun:
		return store.RunsNone
	case set.TheirsConnectors:
		return store.RunsConnectors
	}
	return store.RunsPlain
}

// outsiderRuns is what a workspace's members may run of other
// organizations' workflows, told with what is asked for one of them.
func outsiderRuns(ctx context.Context, data *store.Store, workspace string) string {
	set, err := settingsOf(ctx, data, workspace)
	if err != nil {
		return store.RunsNone
	}
	return theirsRun(set)
}

// heardRuns keeps what someone's server says they may run of other
// organizations' workflows, as it asks something for them.
func heardRuns(ctx context.Context, data *store.Store, user int64, runs string) {
	if runs != "" {
		_ = data.Write(ctx, func(writer *store.Writer) error { return writer.SetOutsiderRuns(user, runs) })
	}
}

// mayStart says whether something that happened starts a workflow that
// watches for it: what someone of another server did starts it only as the
// workflow and their server let them.
func (w *web) mayStart(ctx context.Context, data *store.Store, workflow store.Workflow, definition workflowdoc.Definition, what happening) bool {
	if what.person == "" {
		return true
	}
	pk, kind, err := data.UserPK(ctx, what.person)
	if err != nil {
		return false
	}
	if kind != "remote" {
		return true
	}
	one, err := data.OutsiderOf(ctx, pk)
	return err == nil && w.outsiderMay(ctx, data, workflow, definition, one.Runs) == nil
}

// outsiderWorkflow is a workflow as someone of another server may use it:
// one they may start, or not found. They are someone its organization works
// with, in one of its conversations.
func (w *web) outsiderWorkflow(ctx context.Context, me caller, workflow store.Workflow) (string, error) {
	definition := workflowdoc.Definition{}
	one, err := me.data.OutsiderOf(ctx, me.user.PK)
	met, _ := me.data.MetIn(ctx, me.user.PK, workflow.Org)
	if err != nil || !met || workflow.Published == "" || json.Unmarshal([]byte(workflow.Published), &definition) != nil ||
		w.outsiderMay(ctx, me.data, workflow, definition, one.Runs) != nil {
		return "", slackapi.Refuse("workflow_not_found")
	}
	return "user", nil
}

// runsOfPerson is what someone in a channel kept here may run of other
// organizations' workflows: as their server said, for someone of another,
// or as the channel's workspace says.
func (w *web) runsOfPerson(ctx context.Context, channel, person string) string {
	data := w.service.Data()
	if data == nil {
		return store.RunsNone
	}
	pk, kind, err := data.UserPK(ctx, person)
	if err != nil || kind == "bot" {
		return store.RunsNone
	}
	if kind == "remote" {
		one, _ := data.OutsiderOf(ctx, pk)
		return cmpOr(one.Runs, store.RunsNone)
	}
	conversation, err := data.ConversationPK(ctx, channel)
	if err != nil {
		return store.RunsNone
	}
	here, err := data.ChannelByPK(ctx, 0, conversation)
	if err != nil {
		return store.RunsNone
	}
	return outsiderRuns(ctx, data, firstWorkspace(here))
}

// outsiderReacted starts what the reaction of someone of another server,
// told by a channel's host, starts in the copy here — as they may.
func (w *web) outsiderReacted(ctx context.Context, me caller, host hostSays, id string, who store.User, message store.Stored, emoji string) {
	heardRuns(ctx, me.data, who.PK, host.runs[id])
	author := ""
	if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{message.User}); err == nil {
		author = people[message.User].ID
	}
	by := me
	by.user = who
	w.happened(ctx, by, store.Watch{Kind: workflowdoc.Reaction, Target: host.channel.PK}, w.reactionHappened(by, author, host.channel, message, emoji))
}

// outsiderCame starts what someone of another server coming into a channel,
// told by its host, starts in the copy here — as they may.
func (w *web) outsiderCame(ctx context.Context, me caller, host hostSays, id string, user int64) {
	heardRuns(ctx, me.data, user, host.runs[id])
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{user})
	if err == nil && people[user].ID != "" {
		w.personJoined(ctx, me, people[user].ID, host.channel)
	}
}

// workflowOf is the workflow of another server a message of the host's
// says it came from — its buttons go on with that workflow's run there —,
// "" for one of no workflow, or one whose ID is a workflow's here.
func (said hostSays) workflowOf(ctx context.Context, object map[string]any, author int64) string {
	bot := mcpArg(object, "bot_id")
	if _, err := said.data.OutsiderOf(ctx, author); err != nil || !theirWorkflow(ctx, said.data, bot) {
		return ""
	}
	return bot
}

// theirWorkflow says whether an ID another server says a message's
// workflow has may be kept as it: one of a workflow's form, and none here.
func theirWorkflow(ctx context.Context, data *store.Store, id string) bool {
	if rest, ok := strings.CutPrefix(id, "Wf"); !ok || !store.RemoteIDOK("W"+rest) {
		return false
	}
	_, err := data.WorkflowByID(ctx, id)
	return errors.Is(err, store.ErrNotFound)
}
