package messenger

import (
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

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
	answers, err := w.answersOf(ctx, me, workflow)
	if err != nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	response.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(request.PathValue("name")))
	// People's answers: never kept by a browser or guessed at as another kind.
	response.Header().Set("Cache-Control", "private, no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	// A read that fails breaks the download off, so it is never taken for
	// a whole one (as the other downloads do).
	if answers.write(ctx, response, query.Get("step")) != nil {
		panic(http.ErrAbortHandler)
	}
}

// workflowAnswers are what a workflow's answers are written with: its form
// steps that have any, the names of whoever its answers name, and the
// questions it asks now.
type workflowAnswers struct {
	data       *store.Store
	me         caller
	workflow   store.Workflow
	steps      []string
	names      map[string]string
	definition workflowdoc.Definition
}

// answersOf readies a workflow's answers to be written for whoever looks
// after it.
func (w *web) answersOf(ctx context.Context, me caller, workflow store.Workflow) (workflowAnswers, error) {
	answers := workflowAnswers{data: me.data, me: me, workflow: workflow, names: map[string]string{}}
	_, steps, err := me.data.FormAnswerCount(ctx, workflow.ID)
	if err != nil {
		return answers, err
	}
	everyone, err := w.people.named(ctx, me)
	if err != nil {
		return answers, err
	}
	for _, one := range everyone {
		answers.names[one.ID] = one.Name()
	}
	answers.steps = steps
	_ = json.Unmarshal([]byte(workflow.Draft), &answers.definition)
	return answers, nil
}

// errAnswersCut is a write of the answers that stopped before its end.
var errAnswersCut = errors.New("messenger: a form’s answers were cut off")

// write writes the answers of a step — every one where none is named — as
// CSV, as it reads them: a step's columns read first, then its rows. Only
// all of them is no error.
func (answers workflowAnswers) write(ctx context.Context, out io.Writer, only string) error {
	data, id := answers.data, answers.workflow.ID
	if _, err := io.WriteString(out, "\ufeff"); err != nil {
		return err
	}
	writer := csv.NewWriter(out)
	each := func(step string, do func(store.FormAnswer) bool) error {
		var afterAt, afterRow int64
		for {
			page, err := data.FormAnswersOf(ctx, id, step, afterAt, afterRow, answersAtOnce)
			if err != nil {
				return err
			}
			for _, one := range page {
				if !do(one) {
					return errAnswersCut
				}
			}
			if len(page) < answersAtOnce {
				return nil
			}
			afterAt, afterRow = page[len(page)-1].At, page[len(page)-1].Row
		}
	}
	for _, step := range onlyStep(answers.steps, only) {
		columns := formColumnsOf(answers.definition, step)
		if err := each(step, columns.see); err != nil {
			return err
		}
		head := []string{"Submitted at", "Submitted by"}
		for _, question := range columns.questions {
			head = append(head, question.Label)
		}
		_ = writer.Write(head)
		users := map[int64]store.Person{}
		if err := each(step, func(answer store.FormAnswer) bool {
			if _, known := users[answer.User]; !known {
				if found, err := data.PeopleByPK(ctx, answers.me.workspace, []int64{answer.User}); err == nil {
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
						called = append(called, answers.names[id])
					}
					words = strings.Join(called, ", ")
				}
				line = append(line, safeCell(words))
			}
			_ = writer.Write(line)
			return writer.Error() == nil
		}); err != nil {
			return errors.Join(err, writer.Error())
		}
		writer.Flush()
	}
	writer.Flush()
	return writer.Error()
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
