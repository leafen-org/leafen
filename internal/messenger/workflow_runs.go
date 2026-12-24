package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// workflowsRuns is a workflow's log, the newest run first.
func (w *web) workflowsRuns(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	const most = 50
	started, id, _ := strings.Cut(arg(call, "cursor"), "|")
	before, _ := strconv.ParseInt(started, 10, 64)
	runs, err := me.data.Runs(ctx, workflow.ID, before, id, most+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(runs) > most {
		runs = runs[:most]
		next = strconv.FormatInt(runs[most-1].StartedAt, 10) + "|" + runs[most-1].ID
	}
	starters := []int64{}
	for _, run := range runs {
		starters = append(starters, run.StartedBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, starters)
	if err != nil {
		return nil, err
	}
	objects := []runWire{}
	for _, run := range runs {
		state := runState{}
		_ = json.Unmarshal([]byte(run.State), &state)
		object := runObject(workflow, run, state)
		how := run.How
		object.Form, object.How, object.Log, object.User = nil, &how, state.logShown(), people[run.StartedBy].ID
		objects = append(objects, object)
	}
	return slackapi.Answer(workflowRunsAnswer{Runs: objects, ResponseMetadata: conversationsCursorWire{NextCursor: next}}), nil
}

// formClosed is what a run ended by its form being closed unsent says.
const formClosed = "form_closed"

// workflowsWaiting are the runs that wait for a form of the caller's, as
// their screen opens, a page at a time.
func (w *web) workflowsWaiting(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	most := more(call, 50)
	before, after := keyset(call)
	runs, err := w.runsWaiting(ctx, me, before, after, most+1)
	if err != nil {
		return nil, err
	}
	return waitingPage(runs, most), nil
}

// waitingRun is a run that waits for someone's form, by its place among
// them: the latest change first, then its ID. Its object is nil where its
// workflow is gone; it still holds its place.
type waitingRun struct {
	at     int64
	id     string
	object *runWire
}

// runsWaiting are so many of the runs of this server's workflows that wait
// for a form of the caller's, after a place among them.
func (w *web) runsWaiting(ctx context.Context, me caller, before int64, after string, limit int) ([]waitingRun, error) {
	runs, err := me.data.RunsWaitingFor(ctx, me.user.PK, before, after, limit)
	if err != nil {
		return nil, err
	}
	found := make([]waitingRun, 0, len(runs))
	for _, run := range runs {
		one := waitingRun{at: run.UpdatedAt, id: run.ID}
		workflow, err := me.data.WorkflowByID(ctx, run.Workflow)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		state := runState{}
		if err == nil && json.Unmarshal([]byte(run.State), &state) == nil {
			object := runObject(workflow, run, state)
			object.Image = runPicture(ctx, me.data, workflow)
			one.object = &object
		}
		found = append(found, one)
	}
	return found, nil
}

// waitingPage is a page of waiting runs, in their order: the first so many,
// and where the next page begins when there are more.
func waitingPage(runs []waitingRun, most int) slackapi.Result {
	next := ""
	if len(runs) > most {
		runs = runs[:most]
		next = keysetOf(runs[most-1].at, runs[most-1].id)
	}
	objects := []runWire{}
	for _, run := range runs {
		if run.object != nil {
			objects = append(objects, *run.object)
		}
	}
	return slackapi.Answer(workflowRunsAnswer{Runs: objects, ResponseMetadata: conversationsCursorWire{NextCursor: next}})
}

// workflowsCancel ends a run that waits, as its starter, the one its form
// waits for (closing it) or a manager may; the screens of the two it is with
// hear it ended. With step it ends only while it waits there: a form's window
// that went may have been sent in before.
func (w *web) workflowsCancel(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	run, err := me.data.RunByID(ctx, arg(call, "run_id"))
	if err != nil {
		return nil, found(err, "run_not_found")
	}
	if run.StartedBy != me.user.PK && run.WaitingUser != me.user.PK {
		if _, role, err := w.workflowByID(ctx, me, run.Workflow); err != nil || role != "manager" {
			return nil, errors.Join(err, slackapi.Refuse("run_not_found"))
		}
	}
	if step := arg(call, "step"); run.Status != "waiting" || step != "" && step != run.WaitingFor {
		return nil, slackapi.Refuse("already_answered")
	}
	ended, waited := store.Run{}, int64(0)
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		taken, who, err := writer.TakeRun(run.ID, run.WaitingFor)
		if err != nil {
			return err
		}
		taken.Status, taken.UpdatedAt = "canceled", w.now().Unix()
		// Closed by whom its form waited for, its log says so.
		if run.WaitingUser == me.user.PK {
			taken.Error = formClosed
		}
		ended, waited = taken, who
		return writer.KeepRun(taken)
	})
	if err != nil {
		return nil, found(err, "already_answered")
	}
	if workflow, err := me.data.WorkflowByID(ctx, ended.Workflow); err == nil {
		state := runState{}
		if json.Unmarshal([]byte(ended.State), &state) == nil {
			// Told to whom its form waited for too, though it waits no more.
			ended.WaitingUser = waited
			w.workflows.tell(ctx, me.data, workflow, ended, state)
		}
	}
	return slackapi.Result{}, nil
}

// workflowsResponses says how many answers a workflow's forms have, and
// the address its CSV is downloaded at for a while: written as it is read,
// never held whole.
func (w *web) workflowsResponses(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, workflow, _, err := w.workflow(ctx, call, "manager")
	if err != nil {
		return nil, err
	}
	count, _, err := me.data.FormAnswerCount(ctx, workflow.ID)
	if err != nil {
		return nil, err
	}
	// Downloaded as the workspace lets them be (admin › permissions).
	if set, err := settingsOf(ctx, me.data, me.workspace.ID); err != nil || !set.Answers {
		return slackapi.Answer(workflowResponsesAnswer{Count: count}), err
	}
	until := w.now().Add(exportLife).Unix()
	sig, err := w.sign(ctx, answersSigned(workflow.ID, me.user.ID), until)
	if err != nil {
		return nil, err
	}
	link := fmt.Sprintf("%sworkflow-answers/%s/answers.csv?as=%s&exp=%d&sig=%s", Prefix, workflow.ID, me.user.ID, until, sig)
	return slackapi.Answer(workflowResponsesAnswer{Count: count, DownloadURL: link}), nil
}

func answersSigned(workflow, person string) string { return "answers:" + workflow + ":" + person }

// workflowsTrip starts a workflow from its link, as whoever pressed it, in
// the channel they pressed it in.
func (w *web) workflowsTrip(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	id := arg(call, "workflow_id")
	if link := arg(call, "link"); link != "" {
		named, err := me.data.WorkflowByLink(ctx, link)
		if err != nil {
			return nil, found(err, "workflow_not_found")
		}
		id = named.ID
	}
	workflow, _, err := w.workflowByID(ctx, me, id)
	if err != nil {
		return nil, err
	}
	definition := workflowdoc.Definition{}
	if workflow.Published == "" || json.Unmarshal([]byte(workflow.Published), &definition) != nil || definition.Trigger.Type != workflowdoc.Link {
		return nil, slackapi.Refuse("workflow_not_published")
	}
	// Where it was started: the channel and the canvas, if the person may
	// read them, and the workspace (the values a link's start has).
	vars := workflowdoc.Vars{"workspace": {Type: workflowdoc.Text, Is: me.workspace.Name}}
	if channel := arg(call, "channel"); channel != "" {
		if here, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, channel); err == nil && (here.IsMember || here.Kind == "public") {
			vars["channel"] = workflowdoc.Value{Type: workflowdoc.Channel, Is: here.ID}
		}
	}
	if canvas := arg(call, "canvas"); canvas != "" {
		if file, _, err := w.canvasByID(ctx, me, canvas); err == nil {
			// As every canvas a run holds: its ID, title and address, so
			// words naming it show its link.
			here := turn{web: w, me: me, state: &runState{Origin: w.origin()}}
			vars["canvas"] = workflowdoc.Value{Type: workflowdoc.Canvas, Is: here.given(workflowdoc.Canvas, file.ID, file.Title)}
		}
	}
	what := happening{how: workflowdoc.Link, vars: vars, person: me.user.ID, byApp: me.account.App.ID != ""}
	if definition.App != "" {
		here, _ := vars["channel"].Is.(string)
		what.data = linkData(me.user.ID, here, arg(call, "location"), w.now())
		if what.given, err = givenInputs(call, workflow); err != nil {
			return nil, err
		}
		if err := w.signedInFor(ctx, me, workflow); err != nil {
			return nil, err
		}
	}
	run, err := w.workflows.start(ctx, me.data, workflow, what)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(workflowStartedAnswer{RunID: run.ID}), nil
}

// workflowsSubmit takes a form's answers.
func (w *web) workflowsSubmit(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	given := map[string]any{}
	if _, err := structured(call, "answers", &given); err != nil {
		return nil, err
	}
	step := arg(call, "step")
	return slackapi.Result{}, w.workflows.answer(ctx, me, arg(call, "run_id"), step, func(state *runState, at workflowdoc.Step, writer *store.Writer, run store.Run) error {
		if at.Type != "form" {
			return store.ErrNotFound
		}
		answers, err := workflowdoc.Answers(at.Questions(), given)
		if err != nil {
			bad := &workflowdoc.Bad{}
			if errors.As(err, &bad) {
				return &slackapi.Error{Code: bad.Code, Detail: bad.Step}
			}
			return err
		}
		for id, value := range answers {
			if value.Type == workflowdoc.Files {
				if value.Is, err = w.formFiles(ctx, me, writer, run, value.IDs()); err != nil {
					return err
				}
				answers[id] = value
			}
			state.Vars[step+"."+id] = value
		}
		labels := map[string]string{}
		for _, question := range at.Questions() {
			labels[question.ID] = question.Label
		}
		return writer.Answered(run, step, me.user.PK, answers, labels, w.now())
	})
}

// formFiles are the files someone put in a form, kept from then on as theirs
// and given to whoever published the workflow, whose steps go on with them.
func (w *web) formFiles(ctx context.Context, me caller, writer *store.Writer, run store.Run, uploads []string) ([]any, error) {
	workflow, err := me.data.WorkflowByID(ctx, run.Workflow)
	if err != nil {
		return nil, err
	}
	if len(uploads) > mostFiles {
		return nil, slackapi.Refuse("too_many_files")
	}
	files := []any{}
	for _, id := range uploads {
		upload, err := me.data.Upload(ctx, id)
		if err != nil {
			return nil, found(err, "file_not_found")
		}
		mimetype, filetype := fileKind(upload.Filename)
		file, err := writer.CompleteUpload(id, me.user.PK, me.workspace.Org, "", mimetype, filetype, w.now())
		if errors.Is(err, store.ErrNotUploaded) {
			return nil, slackapi.Refuse("file_upload_not_complete")
		} else if err != nil {
			return nil, found(err, "file_not_found")
		}
		if workflow.PublishedBy != me.user.PK {
			if err := writer.GrantFile(file.PK, store.FileGrant{User: workflow.PublishedBy, Access: "read"}); err != nil {
				return nil, err
			}
		}
		files = append(files, map[string]any{"id": file.ID, "title": file.Title})
	}
	return files, nil
}
