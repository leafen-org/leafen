package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// Workflows, as Slack's builder makes them: made and published by whoever
// manages them, started by what their trigger says, run by the engine.
// Slack publishes only the methods of a channel's featured workflows
// (workflows.featured.*); the others' names and shapes are ours.
func (w *web) registerWorkflows(api *slackapi.API) {
	api.Handle("workflows.list", reading(w.workflowsList))
	api.Handle("workflows.info", reading(w.workflowsInfo))
	api.Handle("workflows.create", changing(w.workflowsCreate))
	api.Handle("workflows.update", changing(w.workflowsUpdate))
	api.Handle("workflows.setPhoto", slackapi.Method{Authed: true, Effect: slackapi.Changing, MaxBody: photoMost + 1<<20, Run: w.workflowsPhoto})
	api.Handle("workflows.publish", changing(w.workflowsPublish))
	api.Handle("workflows.unpublish", changing(w.workflowsUnpublish))
	api.Handle("workflows.duplicate", changing(w.workflowsDuplicate))
	api.Handle("workflows.delete", changing(w.workflowsDelete))
	api.Handle("workflows.runs.list", reading(w.workflowsRuns))
	api.Handle("workflows.runs.waiting", reading(w.workflowsWaiting))
	api.Handle("workflows.runs.cancel", changing(w.workflowsCancel))
	api.Handle("workflows.responses", reading(w.workflowsResponses))
	api.Handle("workflows.triggers.trip", changing(w.workflowsTrip))
	api.Handle("workflows.steps.submit", changing(w.workflowsSubmit))
	api.Handle("workflows.steps.press", changing(w.workflowsPress))
	api.Handle("workflows.featured.list", reading(w.featuredList))
	api.Handle("workflows.featured.add", changing(w.featuredChange("add")))
	api.Handle("workflows.featured.remove", changing(w.featuredChange("remove")))
	api.Handle("workflows.featured.set", changing(w.featuredChange("set")))
}

// workflow is the workflow a call names, refused to someone who may do less
// with it than asked ("manager", "user").
func (w *web) workflow(ctx context.Context, call *slackapi.Call, least string) (caller, store.Workflow, string, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, store.Workflow{}, "", err
	}
	workflow, role, err := w.workflowByID(ctx, me, arg(call, "workflow_id"))
	if err == nil && least == "manager" && role != "manager" {
		err = slackapi.Refuse("restricted_action")
	}
	return me, workflow, role, err
}

func (w *web) workflowByID(ctx context.Context, me caller, id string) (store.Workflow, string, error) {
	workflow, err := me.data.WorkflowByID(ctx, id)
	if err == nil && workflow.Workspace != me.workspace.ID {
		err = store.ErrNotFound
	}
	if err != nil {
		return workflow, "", found(err, "workflow_not_found")
	}
	role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
	if err == nil && (role == "" || role == "user" && workflow.Published == "") {
		err = slackapi.Refuse("workflow_not_found")
	}
	return workflow, role, err
}

// workflowObject is a workflow as a list shows it.
func workflowObject(workflow store.Workflow, role string, people map[int64]store.Person) map[string]any {
	definition := workflowdoc.Definition{}
	source := workflow.Published
	if source == "" {
		source = workflow.Draft
	}
	_ = json.Unmarshal([]byte(source), &definition)
	object := map[string]any{"id": workflow.ID, "title": workflow.Title, "description": workflow.About,
		"trigger": definition.Trigger.Type, "is_published": workflow.Published != "", "can_manage": role == "manager",
		"created": workflow.CreatedAt, "updated": workflow.UpdatedAt}
	if person, ok := people[workflow.CreatedBy]; ok {
		object["created_by"] = person.ID
	}
	if bot, ok := people[workflow.Bot]; ok {
		object["bot"], object["image"] = bot.ID, photoURL(bot.Profile)
	}
	if workflow.Published != "" {
		object["published"] = workflow.PublishedAt
		if definition.Trigger.Type == workflowdoc.Link {
			object["link"] = Prefix + "shortcuts/" + workflow.Link
		}
	}
	return object
}

func (w *web) workflowsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	workflows, err := me.data.Workflows(ctx, me.workspace.ID, me.user.PK)
	if err != nil {
		return nil, err
	}
	makers := []int64{}
	for _, workflow := range workflows {
		makers = append(makers, workflow.CreatedBy, workflow.Bot)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, makers)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, workflow := range workflows {
		role, err := me.data.WorkflowRole(ctx, workflow, me.user.PK)
		if err != nil {
			return nil, err
		}
		objects = append(objects, workflowObject(workflow, role, people))
	}
	return slackapi.Result{"workflows": objects}, nil
}

// workflowsInfo is a workflow as its card shows it and, for who manages it,
// as its builder does: what is being edited, who may do what with it.
func (w *web) workflowsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	var workflow store.Workflow
	var role string
	if link := arg(call, "link"); link != "" {
		found, err := me.data.WorkflowByLink(ctx, link)
		if errors.Is(err, store.ErrNotFound) {
			return nil, slackapi.Refuse("workflow_not_found")
		} else if err != nil {
			return nil, err
		}
		workflow, role, err = w.workflowByID(ctx, me, found.ID)
		if err != nil {
			return nil, err
		}
	} else if workflow, role, err = w.workflowByID(ctx, me, arg(call, "workflow_id")); err != nil {
		return nil, err
	}
	managers, chosen, err := me.data.WorkflowPeople(ctx, workflow.ID)
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, append(append([]int64{workflow.CreatedBy, workflow.Bot}, managers...), chosen...))
	if err != nil {
		return nil, err
	}
	object := workflowObject(workflow, role, people)
	if role == "manager" {
		named := func(users []int64) []string {
			list := []string{}
			for _, user := range users {
				if person, ok := people[user]; ok {
					list = append(list, person.ID)
				}
			}
			return list
		}
		object["definition"] = json.RawMessage(workflow.Draft)
		object["is_changed"] = workflow.Published != "" && workflow.Published != workflow.Draft
		object["trigger_fixed"] = startFixed(workflow)
		object["managers"], object["chosen"] = named(managers), named(chosen)
		object["usable"], object["copyable"] = workflow.Usable, workflow.Copyable
		definition := workflowdoc.Definition{}
		_ = json.Unmarshal([]byte(workflow.Draft), &definition)
		if definition.Trigger.Type == workflowdoc.Webhook {
			object["webhook"] = Prefix + "triggers/" + workflow.Link + "/" + workflow.Secret
		}
		object["problem"] = problem(cmp.Or(definition.Check(), w.checkAppSteps(ctx, me, definition)))
	}
	return slackapi.Result{"workflow": object}, nil
}

// problem is what keeps a workflow from being published, as its builder
// shows it at the step it is in; nil for nothing.
func problem(err error) any {
	bad := &workflowdoc.Bad{}
	if errors.As(err, &bad) {
		return map[string]any{"step": bad.Step, "code": bad.Code, "detail": bad.Detail}
	}
	return nil
}

// definitionArg reads a call's definition of a workflow: only its shape is
// checked, as one being made is kept before it is whole.
func definitionArg(call *slackapi.Call) (string, bool, error) {
	definition := workflowdoc.Definition{}
	given, err := structured(call, "definition", &definition)
	if err != nil || !given {
		return "", false, err
	}
	if definition.Steps == nil {
		definition.Steps = []workflowdoc.Step{}
	}
	kept, err := json.Marshal(definition)
	if err == nil && len(kept) > 1<<20 {
		err = slackapi.Refuse("too_large")
	}
	return string(kept), true, err
}

func (w *web) workflowsCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	if err := w.mayPublish(ctx, me); err != nil {
		return nil, err
	}
	draft, given, err := definitionArg(call)
	if err != nil {
		return nil, err
	}
	if !given {
		draft = `{"trigger":{},"steps":[]}`
	}
	title, about := arg(call, "title"), arg(call, "description")
	if !workflowdoc.Titled(title, about) {
		return nil, slackapi.Refuse("invalid_name")
	}
	workflow, err := w.newWorkflow(ctx, me, store.Workflow{Title: title, About: about, Draft: draft})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"workflow_id": workflow.ID}, nil
}

func (w *web) newWorkflow(ctx context.Context, me caller, workflow store.Workflow) (store.Workflow, error) {
	var err error
	if workflow.ID, err = ids.Named("Wf", 12); err != nil {
		return workflow, err
	}
	if workflow.Link, err = ids.Named("Ft", 14); err != nil {
		return workflow, err
	}
	if workflow.Secret, err = ids.Named("", 32); err != nil {
		return workflow, err
	}
	workflow.Org, workflow.Workspace, workflow.CreatedBy, workflow.CreatedAt = me.workspace.Org, me.workspace.ID, me.user.PK, w.now().Unix()
	bot, err := ids.New(ids.User)
	if err != nil {
		return workflow, err
	}
	return workflow, me.data.Write(ctx, func(writer *store.Writer) error {
		if workflow.Bot, err = writer.NewBot(bot, workflow.Org, workflow.Title, w.now()); err != nil {
			return err
		}
		return writer.NewWorkflow(workflow)
	})
}

// workflowsUpdate keeps what a workflow's builder changed: its name, what
// it says of itself, its steps, and who manages, starts and
// copies it. What runs stays as it was published.
func (w *web) workflowsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	draft, given, err := definitionArg(call)
	if err != nil {
		return nil, err
	}
	if given {
		if err := keepsStart(workflow, draft); err != nil {
			return nil, err
		}
		workflow.Draft = draft
	}
	for name, field := range map[string]*string{"title": &workflow.Title, "description": &workflow.About} {
		if _, there := call.Args[name]; there {
			*field = arg(call, name)
		}
	}
	if !workflowdoc.Titled(workflow.Title, workflow.About) {
		return nil, slackapi.Refuse("invalid_name")
	}
	if usable := arg(call, "usable"); usable != "" {
		if usable != "everyone" && usable != "managers" && usable != "chosen" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		workflow.Usable = usable
	}
	if copyable := arg(call, "copyable"); copyable != "" {
		if copyable != "everyone" && copyable != "managers" {
			return nil, slackapi.Refuse("invalid_arguments")
		}
		workflow.Copyable = copyable
	}
	managers, chosen, err := me.data.WorkflowPeople(ctx, workflow.ID)
	if err != nil {
		return nil, err
	}
	_, withManagers := call.Args["managers"]
	_, withChosen := call.Args["chosen"]
	for name, list := range map[string]*[]int64{"managers": &managers, "chosen": &chosen} {
		if _, there := call.Args[name]; !there {
			continue
		}
		given, err := names(call, name)
		if err != nil {
			return nil, err
		}
		people, err := w.groupPeople(ctx, me, given)
		if err != nil {
			return nil, err
		}
		*list = (*list)[:0]
		for _, person := range people {
			*list = append(*list, person.PK)
		}
	}
	if len(managers) == 0 {
		return nil, slackapi.Refuse("no_managers")
	}
	workflow.UpdatedBy, workflow.UpdatedAt = me.user.PK, w.now().Unix()
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if withManagers || withChosen {
			if err := writer.SetWorkflowPeople(workflow.ID, managers, chosen); err != nil {
				return err
			}
		}
		if err := writer.NameBot(workflow.Bot, workflow.Org, workflow.Title, w.now()); err != nil {
			return err
		}
		return writer.SaveWorkflow(workflow)
	}); err != nil {
		return nil, err
	}
	if _, err := w.personChanged(ctx, me, workflow.Bot); err != nil {
		return nil, err
	}
	definition := workflowdoc.Definition{}
	_ = json.Unmarshal([]byte(workflow.Draft), &definition)
	return slackapi.Result{"problem": problem(cmp.Or(definition.Check(), w.checkAppSteps(ctx, me, definition)))}, nil
}

// workflowsPhoto gives a workflow its picture.
func (w *web) workflowsPhoto(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{workflow.Bot})
	if err != nil {
		return nil, err
	}
	return w.putPhoto(ctx, me, store.User{PK: workflow.Bot, ID: people[workflow.Bot].ID}, call)
}

// workflowsPublish has a workflow run as it is now, started by what it
// says, its steps done as the caller from then on.
func (w *web) workflowsPublish(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	if err := w.mayPublish(ctx, me); err != nil {
		return nil, err
	}
	definition := workflowdoc.Definition{}
	if err := json.Unmarshal([]byte(workflow.Draft), &definition); err != nil {
		return nil, err
	}
	if err := definition.Check(); err != nil {
		bad := &workflowdoc.Bad{}
		if errors.As(err, &bad) {
			return nil, &slackapi.Error{Code: "invalid_workflow", Detail: bad.Step + ": " + bad.Code + " " + bad.Detail}
		}
		return nil, err
	}
	if err := w.checkAppSteps(ctx, me, definition); err != nil {
		bad := &workflowdoc.Bad{}
		if errors.As(err, &bad) {
			return nil, &slackapi.Error{Code: "invalid_workflow", Detail: bad.Step + ": " + bad.Code + " " + bad.Detail}
		}
		return nil, err
	}
	watches, next, err := w.watches(ctx, me, definition.Trigger)
	if err != nil {
		return nil, err
	}
	now := w.now()
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.PublishWorkflow(workflow, workflow.Draft, me.user.PK, watches, next, now)
	}); err != nil {
		return nil, err
	}
	w.announceWorkflows(ctx, me)
	result := slackapi.Result{}
	switch definition.Trigger.Type {
	case workflowdoc.Link:
		result["link"] = Prefix + "shortcuts/" + workflow.Link
	case workflowdoc.Webhook:
		result["webhook"] = Prefix + "triggers/" + workflow.Link + "/" + workflow.Secret
	}
	return result, nil
}

// watches are what starts a workflow as it happens, as its publisher may
// watch it, and when its schedule first does.
func (w *web) watches(ctx context.Context, me caller, trigger workflowdoc.Trigger) ([]store.Watch, int64, error) {
	watches := []store.Watch{}
	switch trigger.Type {
	case workflowdoc.Schedule:
		next, err := trigger.Next(w.now())
		if err != nil || next.IsZero() {
			return nil, 0, &slackapi.Error{Code: "invalid_workflow", Detail: "the time has passed"}
		}
		return nil, next.Unix(), nil
	case workflowdoc.Reaction, workflowdoc.Keyword, workflowdoc.Joined:
		for _, id := range trigger.Channels {
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, id)
			if err != nil || !channel.IsMember && channel.Kind != "public" {
				return nil, 0, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
			}
			watches = append(watches, store.Watch{Kind: trigger.Type, Target: channel.PK})
		}
	case workflowdoc.ListItem:
		open, err := w.listByID(ctx, me, trigger.List)
		if err != nil {
			return nil, 0, err
		}
		watches = append(watches, store.Watch{Kind: trigger.Type, Target: open.file.PK})
	}
	return watches, 0, nil
}

// announceWorkflows tells a workspace that the workflows one may start
// changed.
func (w *web) announceWorkflows(ctx context.Context, me caller) {
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "workflows_changed"})
}

func (w *web) workflowsUnpublish(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.PublishWorkflow(workflow, "", me.user.PK, nil, 0, w.now())
	}); err != nil {
		return nil, err
	}
	w.announceWorkflows(ctx, me)
	return slackapi.Result{}, nil
}

func (w *web) workflowsDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.DeleteWorkflow(workflow.ID, w.now()) }); err != nil {
		return nil, err
	}
	w.announceWorkflows(ctx, me)
	return slackapi.Result{}, nil
}

// workflowsDuplicate makes the caller a workflow of their own like another
// they may copy, not yet published.
func (w *web) workflowsDuplicate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, role, err := w.workflow(ctx, call, "user")
	if err != nil {
		return nil, err
	}
	if role != "manager" && workflow.Copyable != "everyone" {
		return nil, slackapi.Refuse("restricted_action")
	}
	title := arg(call, "title")
	if title == "" {
		title = workflow.Title
	}
	draft := workflow.Draft
	if role != "manager" {
		draft = workflow.Published
	}
	if !workflowdoc.Titled(title, workflow.About) {
		return nil, slackapi.Refuse("invalid_name")
	}
	made, err := w.newWorkflow(ctx, me, store.Workflow{Title: title, About: workflow.About, Draft: draft})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"workflow_id": made.ID}, nil
}
