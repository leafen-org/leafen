package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// The administrators' search of the workspace's workflows, whoever manages
// them, as the Web API's admin.workflows.search asks for them.

// workflowSources are where the search may ask for workflows from, by who made
// those here: an app in its code, people in the editor, and for the two of
// what isn't here, no one.
var workflowSources = map[string]string{"code": "app", "workflow_builder": "people", "sales_home": "", "agent": ""}

// builtinSteps are the built-in functions that the editor's own steps are, by
// the kind of step: the ones a search by the function finds.
var builtinSteps = map[string]string{
	"send_channel": "send_message", "send_user": "send_dm", "send_ephemeral": "send_ephemeral_message", "reply": "reply_in_thread",
	"add_reaction": "add_reaction", "remove_reaction": "remove_reaction", "form": "open_form", "delay": "delay", "channel_create": "create_channel",
	"channel_archive": "archive_channel", "channel_topic": "update_channel_topic", "channel_add": "invite_user_to_channel", "pin": "add_pin",
	"group_create": "create_usergroup", "group_add": "add_user_to_usergroup", "group_remove": "remove_user_from_usergroup",
	"canvas_create": "canvas_create", "canvas_copy": "canvas_copy", "canvas_update": "canvas_update_content", "canvas_share": "share_canvas", "canvas_reply": "share_canvas_in_thread",
}

// workflowsAsked is what a search asks for: which workflows, those that do
// all of some functions (functions, by their IDs), and which page of them.
type workflowsAsked struct {
	wanted       store.WorkflowsWanted
	functions    []string
	none         bool
	after, limit int
	triggers     int
}

// wordAmong is an argument that is one of a few words, or none's word without it.
func wordAmong(call *slackapi.Call, name, none string, words ...string) (string, error) {
	said := cmpOr(arg(call, name), none)
	if !slices.Contains(words, said) {
		return "", slackapi.Refuse("invalid_arguments")
	}
	return said, nil
}

func askedWorkflows(call *slackapi.Call) (workflowsAsked, error) {
	asked := workflowsAsked{wanted: store.WorkflowsWanted{Text: strings.TrimSpace(arg(call, "query")), App: arg(call, "app_id"),
		Managers: listed(call, "collaborator_ids"), Unmanaged: flag(call, "no_collaborators")}, functions: listed(call, "step_function_ids")}
	var err error
	bounded := func(name string, none, least, most int) int {
		given, wrong := number(call, name, none)
		if wrong != nil || given < least || given > most {
			err = slackapi.Refuse("invalid_arguments")
		}
		return given
	}
	asked.limit, asked.triggers = bounded("limit", 20, 1, 50), bounded("num_trigger_ids", 10, 0, 100)
	if err != nil {
		return asked, err
	}
	if cursor := arg(call, "cursor"); cursor != "" {
		if asked.after, err = strconv.Atoi(cursor); err != nil || asked.after < 0 {
			return asked, slackapi.Refuse("invalid_cursor")
		}
	}
	source := arg(call, "source")
	made, known := workflowSources[source]
	// The IDs of the kinds of triggers aren't told here, so none asked for is one.
	if source != "" && !known || arg(call, "trigger_type_id") != "" {
		return asked, slackapi.Refuse("invalid_arguments")
	}
	asked.wanted.Made, asked.none = made, source != "" && made == "" || flag(call, "is_sales_elevate")
	if _, err = wordAmong(call, "sort", "name", "name"); err != nil {
		return asked, err
	}
	way, err := wordAmong(call, "sort_dir", "desc", "asc", "desc")
	if err != nil {
		return asked, err
	}
	asked.wanted.Down = way == "desc"
	status, err := wordAmong(call, "publish_status", "published", "all", "published", "unpublished")
	if status != "all" {
		asked.wanted.Status = status
	}
	return asked, err
}

// functionsDone are the IDs of the functions a workflow's steps do, as it
// runs, or as its builder has it while it isn't published.
func functionsDone(workflow store.Workflow) []string {
	definition, done := workflowdoc.Definition{}, []string{}
	_ = json.Unmarshal([]byte(cmpOr(workflow.Published, workflow.Draft)), &definition)
	definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		if app, callback, ok := step.App(); ok {
			done = append(done, functionID(app, callback))
			return
		}
		name, slacks := strings.CutPrefix(step.Type, slackStep)
		if !slacks {
			name = builtinSteps[step.Type]
		}
		if line, ok := slackFunctionLines[name]; ok {
			done = append(done, line.id)
		}
	})
	return done
}

// searched is a page of what a search asks for, and how many there are in all.
func (asked workflowsAsked) searched(ctx context.Context, me caller) ([]store.Workflow, int, error) {
	if asked.none {
		return nil, 0, nil
	}
	if len(asked.functions) == 0 {
		return me.data.AllWorkflows(ctx, me.workspace.ID, asked.wanted, asked.after, asked.limit)
	}
	list, _, err := me.data.AllWorkflows(ctx, me.workspace.ID, asked.wanted, 0, -1)
	list = slices.DeleteFunc(list, func(one store.Workflow) bool {
		done := functionsDone(one)
		return slices.ContainsFunc(asked.functions, func(id string) bool { return !slices.Contains(done, id) })
	})
	from := min(asked.after, len(list))
	return list[from:min(from+asked.limit, len(list))], len(list), err
}

// adminWorkflows are the workspace's, whoever manages them.
func (w *web) adminWorkflows(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	asked, err := askedWorkflows(call)
	if err != nil {
		return nil, err
	}
	list, total, err := asked.searched(ctx, me)
	if err != nil {
		return nil, err
	}
	next := ""
	if asked.after+len(list) < total && len(list) > 0 {
		next = strconv.Itoa(asked.after + len(list))
	}
	objects := []adminWorkflowWire{}
	for _, workflow := range list {
		managers, _, err := me.data.WorkflowPeople(ctx, workflow.ID)
		if err != nil {
			return nil, err
		}
		people, err := me.data.PeopleByPK(ctx, me.workspace, append([]int64{workflow.UpdatedBy}, managers...))
		if err != nil {
			return nil, err
		}
		look := []string{}
		for _, pk := range managers {
			if person, ok := people[pk]; ok {
				look = append(look, person.ID)
			}
		}
		from := "workflow_builder"
		if workflow.App != "" {
			from = "app"
		}
		// What starts one is one trigger, by its link's ID.
		triggers := []string{}
		if workflow.Link != "" && asked.triggers > 0 {
			triggers = append(triggers, workflow.Link)
		}
		objects = append(objects, adminWorkflowWire{ID: workflow.ID, AppID: workflow.App, TeamID: me.workspace.ID, Title: workflow.Title, Description: workflow.About,
			IsPublished: workflow.Published != "", DateUpdated: workflow.UpdatedAt, LastUpdatedBy: people[workflow.UpdatedBy].ID,
			Collaborators: look, Source: from, TriggerIDs: triggers})
	}
	return slackapi.Answer(adminWorkflowsSearchAnswer{Workflows: objects, TotalFound: total, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}
