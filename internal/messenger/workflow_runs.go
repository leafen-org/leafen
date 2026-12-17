package messenger

import (
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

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
	objects := []map[string]any{}
	for _, run := range runs {
		state := runState{}
		_ = json.Unmarshal([]byte(run.State), &state)
		object := runObject(workflow, run, state)
		delete(object, "form")
		object["how"], object["log"] = run.How, state.Log
		if person, ok := people[run.StartedBy]; ok {
			object["user"] = person.ID
		}
		objects = append(objects, object)
	}
	return slackapi.Result{"runs": objects, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// workflowsWaiting are the runs that wait for a form of the caller's, as
// their screen opens.
func (w *web) workflowsWaiting(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	most := more(call, 50)
	before, after := keyset(call)
	runs, err := me.data.RunsWaitingFor(ctx, me.user.PK, before, after, most+1)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(runs) > most {
		runs = runs[:most]
		next = keysetOf(runs[most-1].UpdatedAt, runs[most-1].ID)
	}
	objects := []map[string]any{}
	for _, run := range runs {
		workflow, err := me.data.WorkflowByID(ctx, run.Workflow)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		state := runState{}
		if json.Unmarshal([]byte(run.State), &state) == nil {
			objects = append(objects, runObject(workflow, run, state))
		}
	}
	return slackapi.Result{"runs": objects, "response_metadata": map[string]any{"next_cursor": next}}, nil
}

// workflowsCancel ends a run that waits, as its starter or a manager may.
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
	if run.Status != "waiting" {
		return nil, slackapi.Refuse("already_answered")
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		taken, _, err := writer.TakeRun(run.ID, run.WaitingFor)
		if err != nil {
			return err
		}
		taken.Status, taken.UpdatedAt = "canceled", w.now().Unix()
		return writer.KeepRun(taken)
	})
	return slackapi.Result{}, found(err, "already_answered")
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
		return slackapi.Result{"count": count}, err
	}
	until := w.now().Add(exportLife).Unix()
	sig, err := w.sign(ctx, answersSigned(workflow.ID, me.user.ID), until)
	if err != nil {
		return nil, err
	}
	link := fmt.Sprintf("%sworkflow-answers/%s/answers.csv?as=%s&exp=%d&sig=%s", Prefix, workflow.ID, me.user.ID, until, sig)
	return slackapi.Result{"count": count, "download_url": link}, nil
}

func answersSigned(workflow, person string) string { return "answers:" + workflow + ":" + person }

// answersAtOnce is how many answers are read at a time as they are written.
const answersAtOnce = 500

// serveAnswers writes a workflow's answers as CSV as it reads them, a step's
// at a time: its columns read first, then its rows.
func (w *web) serveAnswers(response http.ResponseWriter, request *http.Request) {
	ctx, query, id := request.Context(), request.URL.Query(), request.PathValue("id")
	data := w.service.Data()
	if data == nil || !w.signedOK(ctx, answersSigned(id, query.Get("as")), query) {
		http.Error(response, "invalid_link", http.StatusForbidden)
		return
	}
	workflow, err := data.WorkflowByID(ctx, id)
	if err != nil {
		http.Error(response, "workflow_not_found", http.StatusNotFound)
		return
	}
	if set, err := settingsOf(ctx, data, workflow.Workspace); err != nil || !set.Answers {
		http.Error(response, "restricted_action", http.StatusForbidden)
		return
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	at := slices.IndexFunc(workspaces, func(one store.Workspace) bool { return one.ID == workflow.Workspace })
	person := store.Person{}
	if at >= 0 {
		person, err = data.PersonByID(ctx, workspaces[at], query.Get("as"))
	}
	me := caller{}
	if at >= 0 && err == nil {
		me, err = w.callerOf(ctx, data, workflow.Workspace, person.PK)
	}
	// Whoever asked still looks after it.
	if at < 0 || err != nil {
		http.Error(response, "restricted_action", http.StatusForbidden)
		return
	}
	if _, role, err := w.workflowByID(ctx, me, id); err != nil || role != "manager" {
		http.Error(response, "restricted_action", http.StatusForbidden)
		return
	}
	_, steps, err := data.FormAnswerCount(ctx, id)
	if err != nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	everyone, err := w.people.named(ctx, me)
	if err != nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	names := map[string]string{}
	for _, one := range everyone {
		names[one.ID] = one.Name()
	}
	definition := workflowdoc.Definition{}
	_ = json.Unmarshal([]byte(workflow.Draft), &definition)
	response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	response.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(request.PathValue("name")))
	// People's answers: never kept by a browser or guessed at as another kind.
	response.Header().Set("Cache-Control", "private, no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = response.Write([]byte("\ufeff"))
	writer := csv.NewWriter(response)
	each := func(step string, do func(store.FormAnswer) bool) error {
		var afterAt, afterRow int64
		for {
			page, err := data.FormAnswersOf(ctx, id, step, afterAt, afterRow, answersAtOnce)
			if err != nil {
				return err
			}
			for _, one := range page {
				if !do(one) {
					return nil
				}
			}
			if len(page) < answersAtOnce {
				return nil
			}
			afterAt, afterRow = page[len(page)-1].At, page[len(page)-1].Row
		}
	}
	for _, step := range onlyStep(steps, query.Get("step")) {
		columns := formColumnsOf(definition, step)
		// A read that fails breaks the download off, so it is never taken
		// for a whole one (as the other downloads do).
		if each(step, columns.see) != nil {
			panic(http.ErrAbortHandler)
		}
		head := []string{"Submitted at", "Submitted by"}
		for _, question := range columns.questions {
			head = append(head, question.Label)
		}
		_ = writer.Write(head)
		users := map[int64]store.Person{}
		if each(step, func(answer store.FormAnswer) bool {
			if _, known := users[answer.User]; !known {
				if found, err := data.PeopleByPK(ctx, me.workspace, []int64{answer.User}); err == nil {
					users[answer.User] = found[answer.User]
				}
			}
			given := map[string]workflowdoc.Value{}
			_ = json.Unmarshal([]byte(answer.Answers), &given)
			line := []string{time.Unix(answer.At, 0).UTC().Format(time.RFC3339), users[answer.User].Name()}
			for _, question := range columns.questions {
				value := given[question.ID]
				words := value.Words()
				if value.Type == workflowdoc.User || value.Type == workflowdoc.Users {
					called := []string{}
					for _, id := range value.IDs() {
						called = append(called, names[id])
					}
					words = strings.Join(called, ", ")
				}
				line = append(line, safeCell(words))
			}
			_ = writer.Write(line)
			return writer.Error() == nil
		}) != nil {
			panic(http.ErrAbortHandler)
		}
		writer.Flush()
	}
	writer.Flush()
}

// formColumns are the questions a step's answers are written under: those
// it asks now, in their order, then every other the answers answer — a
// question taken out, a step taken out — by what it was called then.
type formColumns struct {
	questions []workflowdoc.Question
	known     map[string]bool
}

func formColumnsOf(definition workflowdoc.Definition, step string) *formColumns {
	columns := &formColumns{known: map[string]bool{}}
	definition.Walk(func(one workflowdoc.Step, _ []workflowdoc.Step) {
		if one.ID == step {
			columns.questions = one.Questions()
		}
	})
	for _, question := range columns.questions {
		columns.known[question.ID] = true
	}
	return columns
}

// see takes in what an answer answers.
func (columns *formColumns) see(answer store.FormAnswer) bool {
	given, labels := map[string]json.RawMessage{}, map[string]string{}
	_ = json.Unmarshal([]byte(answer.Answers), &given)
	_ = json.Unmarshal([]byte(answer.Labels), &labels)
	for _, id := range slices.Sorted(maps.Keys(given)) {
		if !columns.known[id] {
			columns.known[id] = true
			columns.questions = append(columns.questions, workflowdoc.Question{ID: id, Label: cmp.Or(labels[id], id)})
		}
	}
	return true
}

// safeCell keeps a spreadsheet from running someone's answer as a formula.
func safeCell(words string) string {
	if words != "" && strings.ContainsRune("=+-@\t\r", rune(words[0])) {
		if _, err := strconv.ParseFloat(words, 64); err != nil {
			return "'" + words
		}
	}
	return words
}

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
	// read them, and the workspace (Slack's values of a link's start).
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
	run, err := w.workflows.start(ctx, me.data, workflow, happening{how: workflowdoc.Link, vars: vars, person: me.user.ID, byApp: me.account.App.ID != ""})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"run_id": run.ID}, nil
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

// workflowsPress takes a button's press in a workflow's message, as anyone
// who reads the message may.
func (w *web) workflowsPress(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(arg(call, "value"), "|")
	if len(parts) != 3 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	channel, message, err := w.message(ctx, me, call, "ts")
	if err != nil {
		return nil, err
	}
	if !strings.Contains(message.Blocks, arg(call, "value")) || message.Bot == "" {
		return nil, slackapi.Refuse("message_not_found")
	}
	err = w.workflows.answer(ctx, me, parts[0], parts[1], func(state *runState, at workflowdoc.Step, _ *store.Writer, _ store.Run) error {
		buttons := at.Buttons()
		pressed := slices.IndexFunc(buttons, func(button workflowdoc.Button) bool { return button.ID == parts[2] })
		if pressed < 0 {
			return store.ErrNotFound
		}
		state.Vars[parts[1]+".button"] = workflowdoc.Value{Type: workflowdoc.Text, Is: buttons[pressed].Label}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"channel": channel.ID}, w.pressed(ctx, me, channel, message, parts[2])
}

// pressed marks a workflow's message as answered: its buttons give way to
// who pressed which.
func (w *web) pressed(ctx context.Context, me caller, channel store.Channel, message store.Stored, button string) error {
	blocks := []map[string]any{}
	if err := json.Unmarshal([]byte(message.Blocks), &blocks); err != nil {
		return err
	}
	label := ""
	kept := []map[string]any{}
	for _, block := range blocks {
		elements, _ := block["elements"].([]any)
		if block["type"] != "actions" {
			kept = append(kept, block)
			continue
		}
		for _, one := range elements {
			element, _ := one.(map[string]any)
			value, _ := element["value"].(string)
			if strings.HasSuffix(value, "|"+button) {
				words, _ := element["text"].(map[string]any)
				label, _ = words["text"].(string)
			}
		}
	}
	kept = append(kept, map[string]any{"type": "context", "elements": []any{map[string]any{"type": "mrkdwn", "text": "<@" + me.user.ID + "> · " + label}}})
	raw, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetBlocks(channel.PK, message.TS, string(raw))
	}); err != nil {
		return err
	}
	changed, err := me.data.Message(ctx, channel.PK, message.TS)
	if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, usersOf([]store.Stored{changed}))
	if err != nil {
		return err
	}
	if accounts, err := me.data.MemberAccounts(ctx, channel.PK); err == nil {
		w.live.Send(accounts, messageChanged(channel, messageRecord(changed, people, me.workspace.ID), nil, store.TS(w.now().UnixMicro())))
	}
	return nil
}
