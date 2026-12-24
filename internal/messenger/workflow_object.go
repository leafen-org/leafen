package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// What the screens read of a workflow and of its runs, as the workflows
// contract writes them (contracts/messenger-workflows-wire.json): a
// workflow's card, and its builder's for who manages it; a run as its
// person's screen shows it, and as its log does.

// workflowObject is a workflow as a list shows it.
func workflowObject(workflow store.Workflow, role string, people map[int64]store.Person) workflowWire {
	definition := workflowdoc.Definition{}
	source := workflow.Published
	if source == "" {
		source = workflow.Draft
	}
	_ = json.Unmarshal([]byte(source), &definition)
	object := workflowWire{ID: workflow.ID, Title: workflow.Title, Description: workflow.About, Trigger: definition.Trigger.Type,
		IsPublished: workflow.Published != "", CanManage: role == "manager", Created: workflow.CreatedAt, Updated: workflow.UpdatedAt,
		CreatedBy: people[workflow.CreatedBy].ID, AppID: workflow.App}
	if bot, ok := people[workflow.Bot]; ok {
		image := photoURL(bot.Profile)
		object.Bot, object.Image = bot.ID, &image
	}
	if fixed := startFixed(workflow); role == "manager" {
		object.TriggerFixed = &fixed
	}
	if workflow.Published != "" {
		published := workflow.PublishedAt
		object.Published = &published
		object.ShareLink = Prefix + "shortcuts/" + workflow.Link
		if definition.Trigger.Type == workflowdoc.Link {
			object.Link = Prefix + "shortcuts/" + workflow.Link
		}
	}
	return object
}

// built puts on a workflow's object what its builder shows who manages it:
// what is being edited, who may do what with it, its web request address
// and what keeps it from being published.
func (w *web) built(ctx context.Context, me caller, object *workflowWire, workflow store.Workflow, people map[int64]store.Person,
	managers, chosen []int64) {
	named := func(users []int64) []string {
		list := []string{}
		for _, user := range users {
			if person, ok := people[user]; ok {
				list = append(list, person.ID)
			}
		}
		return list
	}
	changed := workflow.Published != "" && workflow.Published != workflow.Draft
	object.Definition, object.IsChanged = json.RawMessage(workflow.Draft), &changed
	object.Changes = changesOf(workflow)
	object.Managers, object.Chosen = named(managers), named(chosen)
	object.Usable, object.Copyable = workflow.Usable, workflow.Copyable
	outside, _ := me.data.WorkflowOutside(ctx, workflow.ID)
	object.Outside = &outside
	definition := workflowdoc.Definition{}
	_ = json.Unmarshal([]byte(workflow.Draft), &definition)
	if definition.Trigger.Type == workflowdoc.Webhook {
		// One no key opens is said so, to be made anew.
		hook := w.hookPath(workflow)
		unread := hook == ""
		object.Webhook, object.WebhookUnread = &hook, &unread
	}
	found := problem(cmp.Or(definition.Check(), w.checkAppSteps(ctx, me, definition)))
	object.Problem = &found
}

// changesOf is how many things in a published workflow's draft wait to be published; nil for one not published.
func changesOf(workflow store.Workflow) *int {
	if workflow.Published == "" {
		return nil
	}
	draft, published := workflowdoc.Definition{}, workflowdoc.Definition{}
	_, _ = json.Unmarshal([]byte(workflow.Draft), &draft), json.Unmarshal([]byte(workflow.Published), &published)
	count := draft.Changes(published)
	return &count
}

// problem is what keeps a workflow from being published, as its builder
// shows it at the step it is in; nil for nothing.
func problem(err error) *workflowProblemWire {
	bad := &workflowdoc.Bad{}
	if errors.As(err, &bad) {
		return &workflowProblemWire{Step: bad.Step, Code: bad.Code, Detail: bad.Detail}
	}
	return nil
}

// runObject is a run as its person's screen shows it: how far it is, and the
// form that waits for them.
func runObject(workflow store.Workflow, run store.Run, state runState) runWire {
	how := run.How
	object := runWire{How: &how, ID: run.ID, WorkflowID: run.Workflow, Title: workflow.Title, Status: run.Status, Error: run.Error, ErrorStep: run.ErrorStep,
		Started: run.StartedAt, Updated: run.UpdatedAt, Done: len(state.Log), Said: state.Said}
	state.Definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		object.Steps++
		if step.ID != run.WaitingFor || run.WaitingFor == "" {
			return
		}
		object.WaitingFor = &runWaitingForWire{ID: step.ID, Type: step.Type}
		if step.Type == "form" {
			form := runFormWire{Step: step.ID, Title: state.Vars.Fill(step.Word("title")), Questions: step.Questions()}
			if state.Definition.App != "" {
				state.formSays(step, &form)
			}
			object.Form = &form
		}
	})
	return object
}

// runTold is what the live line tells the one a run is with of it. The run
// goes as its record, its form's questions written as its definition writes
// them.
func runTold(run runWire) realtime.Event {
	return realtime.Event{"type": workflowRunEvent, "run": run}
}

// runPicture is the picture of a run's workflow, as its pill at the bottom
// shows it: its messages' sender's, "" while it has none. Not told to other
// servers, whose screens would read the address as their own.
func runPicture(ctx context.Context, data *store.Store, workflow store.Workflow) *string {
	picture := ""
	if workflow.Bot != 0 {
		people, err := data.PeopleByPK(ctx, store.Workspace{ID: workflow.Workspace, Org: workflow.Org}, []int64{workflow.Bot})
		if err == nil {
			picture = photoURL(people[workflow.Bot].Profile)
		}
	}
	return &picture
}

// logShown is what a run did, as its log shows it: each step as it was then,
// by its kind — a form by its title too —, and when.
func (state runState) logShown() []runLogLineWire {
	steps := map[string]workflowdoc.Step{}
	state.Definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) { steps[step.ID] = step })
	log := []runLogLineWire{}
	for _, one := range state.Log {
		done := runLogLineWire{Step: one.Step, At: one.At}
		if step, ok := steps[one.Step]; ok {
			done.Type = step.Type
			if step.Type == "form" {
				title := state.Vars.Fill(step.Word("title"))
				done.Title = &title
			}
		}
		log = append(log, done)
	}
	return log
}
