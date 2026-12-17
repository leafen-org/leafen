package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/messenger/workflowdoc"
)

// workflowEngine runs the workflows: each run goes from step to step, kept
// in the messenger's file after each, and stops where it waits — for a form
// someone fills in, a button, a time — until that comes. What its steps do
// is done as who published it, what they may not do it can't either, and
// its messages come from the workflow's own bot.
type workflowEngine struct {
	web *web
	mu  sync.Mutex
	// busy are the runs some turn goes on with now.
	// One asked for meanwhile (true) has its turn go on once more.
	busy map[string]bool
	// turns is how many runs go on at once.
	turns chan struct{}
}

func newWorkflowEngine(w *web) *workflowEngine {
	return &workflowEngine{web: w, busy: map[string]bool{}, turns: make(chan struct{}, 4)}
}

// mostDone is how many steps one run does in all, a repeat's each time
// counted: one that never ends stops there.
const mostDone = 2000

// runState is what a run has gathered and where it is.
type runState struct {
	Definition workflowdoc.Definition `json:"definition"`
	Vars       workflowdoc.Vars       `json:"vars"`
	At         []frame                `json:"at"`
	Done       int                    `json:"done"`
	// Doing is the step begun and not kept as done: one a server stopped in
	// is not done a second time.
	Doing string `json:"doing,omitempty"`
	// Person is who the run last heard from — its starter, who pressed a
	// button — by ID: a form opens for them.
	Person string `json:"person,omitempty"`
	// Log is what each step did and when.
	Log []stepLog `json:"log,omitempty"`
	// Origin is the server's address for the links its messages carry.
	Origin string `json:"origin,omitempty"`
	// ByApp says an app installed on the server started it: nothing it
	// writes has the server go out to an address.
	ByApp bool `json:"by_app,omitempty"`
	// Said is why an app couldn't do its step, in its own words.
	Said string `json:"said,omitempty"`
	// Bounded is the step the run waits on that fails, not passes, once its
	// time comes: an app's that never answered.
	Bounded string `json:"bounded,omitempty"`
}

// frame is a place in one of a workflow's blocks of steps: the next one's
// number, and for a repeat what it goes over.
type frame struct {
	Block string              `json:"block"`
	Next  int                 `json:"next"`
	Over  []workflowdoc.Value `json:"over,omitempty"`
	Item  int                 `json:"item,omitempty"`
}

type stepLog struct {
	Step string `json:"step"`
	At   int64  `json:"at"`
}

// happening is something that may start workflows: how, the values that
// come with it, and what each workflow asks of it.
type happening struct {
	how  string
	vars workflowdoc.Vars
	// person is who did it.
	person string
	fits   func(workflowdoc.Trigger) bool
	// byApp says an app installed on the server did it as them.
	byApp bool
	// once names it, for a workflow that starts once for each ("" for none).
	once string
}

// happened starts the published workflows something starts. What a workflow
// does starts none, so they don't start each other without end.
func (w *web) happened(ctx context.Context, me caller, watch store.Watch, what happening) {
	if w.workflows == nil || me.itself {
		return
	}
	found, err := me.data.Watching(ctx, watch)
	if err != nil || len(found) == 0 {
		return
	}
	what.byApp = what.byApp || me.account.App.ID != ""
	for _, workflow := range found {
		definition := workflowdoc.Definition{}
		if json.Unmarshal([]byte(workflow.Published), &definition) != nil || !what.fits(definition.Trigger) {
			continue
		}
		_, _ = w.workflows.start(ctx, me.data, workflow, what)
	}
}

// start keeps a new run of a workflow and goes on with it at once.
func (engine *workflowEngine) start(ctx context.Context, data *store.Store, workflow store.Workflow, what happening) (store.Run, error) {
	state := runState{Vars: workflowdoc.Vars{}, At: []frame{{}}, Person: what.person, Origin: engine.web.origin(), ByApp: what.byApp}
	if err := json.Unmarshal([]byte(workflow.Published), &state.Definition); err != nil {
		return store.Run{}, err
	}
	now := engine.web.now()
	for name, value := range what.vars {
		state.Vars["trigger."+name] = value
	}
	state.Vars["trigger.time"] = workflowdoc.Value{Type: workflowdoc.Time, Is: float64(now.Unix())}
	if what.person != "" {
		state.Vars["trigger.user"] = workflowdoc.Value{Type: workflowdoc.User, Is: what.person}
	}
	id, err := ids.Named("Wx", 12)
	if err != nil {
		return store.Run{}, err
	}
	run := store.Run{ID: id, Workflow: workflow.ID, How: what.how, Status: "running", StartedAt: now.Unix(), UpdatedAt: now.Unix()}
	err = data.Write(ctx, func(writer *store.Writer) error {
		if state.Definition.Trigger.Once && what.once != "" {
			if fresh, err := writer.Once(workflow.ID, what.once); err != nil || !fresh {
				return errors.Join(err, errStarted)
			}
		}
		if what.person != "" {
			if run.StartedBy, err = writer.UserNumber(what.person); err != nil {
				return err
			}
		}
		return engine.keep(writer, &run, state)
	})
	if errors.Is(err, errStarted) {
		return run, nil
	}
	if err == nil {
		engine.goOn(run.ID)
	}
	return run, err
}

var errStarted = errors.New("messenger: already started for this")

// keep keeps a run as it stands.
func (engine *workflowEngine) keep(writer *store.Writer, run *store.Run, state runState) error {
	kept, err := json.Marshal(state)
	if err != nil {
		return err
	}
	run.State, run.UpdatedAt = string(kept), engine.web.now().Unix()
	return writer.KeepRun(*run)
}

// runLife is how long an ended run's line stays in its workflow's log.
const runLife = 90 * 24 * time.Hour

// forget lets go of runs that ended long ago.
func (engine *workflowEngine) forget(ctx context.Context) {
	if data := engine.web.service.Data(); data != nil {
		_ = data.Write(ctx, func(writer *store.Writer) error { return writer.ForgetRuns(engine.web.now().Add(-runLife)) })
	}
}

// due goes on with every run whose turn came: those a server left running,
// and those whose time to go on did; and starts the scheduled workflows.
func (engine *workflowEngine) due(ctx context.Context) {
	data := engine.web.service.Data()
	if data == nil {
		return
	}
	now := engine.web.now()
	if runs, err := data.RunsToDo(ctx, now, 200); err == nil {
		for _, run := range runs {
			engine.goOn(run.ID)
		}
	}
	workflows, err := data.DueWorkflows(ctx, now)
	if err != nil {
		return
	}
	for _, workflow := range workflows {
		definition := workflowdoc.Definition{}
		if json.Unmarshal([]byte(workflow.Published), &definition) != nil {
			continue
		}
		next, err := definition.Trigger.Next(now)
		if err != nil {
			next = time.Time{}
		}
		at := int64(0)
		if !next.IsZero() {
			at = next.Unix()
		}
		if err := data.Write(ctx, func(writer *store.Writer) error { return writer.NextStart(workflow.ID, at) }); err != nil {
			continue
		}
		_, _ = engine.start(ctx, data, workflow, happening{how: workflowdoc.Schedule})
	}
}

// goOn goes on with a run beside the caller, unless a turn already does.
func (engine *workflowEngine) goOn(id string) {
	engine.mu.Lock()
	if _, busy := engine.busy[id]; busy {
		engine.busy[id] = true
		engine.mu.Unlock()
		return
	}
	engine.busy[id] = false
	engine.mu.Unlock()
	guard.Go("workflow run", func() {
		again := false
		engine.turns <- struct{}{}
		defer func() {
			<-engine.turns
			engine.mu.Lock()
			again = engine.busy[id]
			delete(engine.busy, id)
			engine.mu.Unlock()
			if again {
				engine.goOn(id)
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		engine.run(ctx, id)
	})
}

// settled waits, for a moment, until no turn goes on with a run; false where
// none did.
func (engine *workflowEngine) settled(ctx context.Context, id string) bool {
	for tries := 0; tries < 100; tries++ {
		engine.mu.Lock()
		_, busy := engine.busy[id]
		engine.mu.Unlock()
		if !busy {
			return tries > 0
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
	return false
}

// failed is a step that couldn't be done, with why as the log says it.
type failed struct {
	step string
	err  error
}

func (failure *failed) Error() string { return failure.step + ": " + failure.err.Error() }

// run takes a run as far as it goes: to its end, to what it waits for, or to
// a step that can't be done.
func (engine *workflowEngine) run(ctx context.Context, id string) {
	data := engine.web.service.Data()
	if data == nil {
		return
	}
	run, err := data.RunByID(ctx, id)
	if err != nil || run.Status != "running" && run.Status != "waiting" {
		return
	}
	if run.Status == "waiting" && (run.DueAt == 0 || run.DueAt > engine.web.now().Unix()) {
		return
	}
	state := runState{}
	if err := json.Unmarshal([]byte(run.State), &state); err != nil {
		return
	}
	if run.Status == "waiting" && state.Bounded != "" && state.Bounded == run.WaitingFor {
		// An app's step whose time came without its answer fails, saying so.
		if doing, err := data.FunctionRunOf(ctx, run.ID, run.WaitingFor); err == nil {
			_ = data.Write(ctx, func(writer *store.Writer) error { return writer.EndFunctionRun(doing.ID, engine.web.now()) })
		}
		workflow, _ := data.WorkflowByID(ctx, run.Workflow)
		step := state.Bounded
		state.Bounded = ""
		engine.end(ctx, data, workflow, &run, state, "failed", &failed{step, slackapi.Refuse("app_step_timed_out")})
		return
	}
	if run.Status == "waiting" {
		// Its time came: what it waited for is over.
		state.passed()
		run.Status, run.WaitingFor, run.WaitingUser, run.DueAt = "running", "", 0, 0
	}
	workflow, err := data.WorkflowByID(ctx, run.Workflow)
	if errors.Is(err, store.ErrNotFound) {
		engine.end(ctx, data, workflow, &run, state, "canceled", nil)
		return
	} else if err != nil {
		return
	}
	turn, err := engine.turn(ctx, data, workflow, &run, &state)
	if err != nil {
		engine.end(ctx, data, workflow, &run, state, "failed", &failed{"", err})
		return
	}
	if state.Doing != "" {
		// The server stopped in the midst of this step: done again, its
		// message would go twice.
		engine.end(ctx, data, workflow, &run, state, "failed", &failed{state.Doing, slackapi.Refuse("interrupted")})
		return
	}
	for {
		if ctx.Err() != nil {
			// Goes on at the next turn, where it stands.
			return
		}
		step, more := state.next()
		if !more {
			engine.end(ctx, data, workflow, &run, state, "completed", nil)
			return
		}
		if state.Done++; state.Done > mostDone {
			engine.end(ctx, data, workflow, &run, state, "failed", &failed{step.ID, slackapi.Refuse("too_many_steps")})
			return
		}
		state.Doing = step.ID
		if err := data.Write(ctx, func(writer *store.Writer) error { return engine.keep(writer, &run, state) }); err != nil {
			return
		}
		began := engine.web.now().Unix()
		wait, err := turn.do(ctx, step)
		state.Doing = ""
		if err != nil {
			engine.end(ctx, data, workflow, &run, state, "failed", &failed{step.ID, err})
			return
		}
		state.Vars[step.ID+".started"] = workflowdoc.Value{Type: workflowdoc.Time, Is: float64(began)}
		state.Log = append(state.Log, stepLog{Step: step.ID, At: began})
		if wait != nil {
			run.Status, run.WaitingFor, run.WaitingUser, run.DueAt = "waiting", step.ID, wait.user, wait.due
			if wait.bounded {
				state.Bounded = step.ID
			}
			if err := data.Write(ctx, func(writer *store.Writer) error { return engine.keep(writer, &run, state) }); err != nil {
				return
			}
			engine.tell(ctx, data, workflow, run, state)
			if wait.then != nil {
				wait.then(ctx)
			}
			return
		}
		if step.Type != "branch" && step.Type != "repeat" {
			state.passed()
		}
		state.Vars[step.ID+".ended"] = workflowdoc.Value{Type: workflowdoc.Time, Is: float64(engine.web.now().Unix())}
		if err := data.Write(ctx, func(writer *store.Writer) error { return engine.keep(writer, &run, state) }); err != nil {
			return
		}
	}
}

// next is the step a run is at, going out of the blocks that ended; false
// at its end.
func (state *runState) next() (workflowdoc.Step, bool) {
	for len(state.At) > 0 {
		at := &state.At[len(state.At)-1]
		steps := state.Definition.Block(at.Block)
		if at.Next < len(steps) {
			return steps[at.Next], true
		}
		if at.Item+1 < len(at.Over) {
			at.Item, at.Next = at.Item+1, 0
			state.Vars[at.Block+".item"] = at.Over[at.Item]
			state.Vars[at.Block+".number"] = workflowdoc.Value{Type: workflowdoc.Number, Is: float64(at.Item + 1)}
			continue
		}
		state.At = state.At[:len(state.At)-1]
		state.passed()
	}
	return workflowdoc.Step{}, false
}

// passed goes on to the step after the one a run is at.
func (state *runState) passed() {
	if len(state.At) > 0 {
		state.At[len(state.At)-1].Next++
	}
}

// end ends a run, its starter hearing it did and its managers why it
// couldn't go on.
func (engine *workflowEngine) end(ctx context.Context, data *store.Store, workflow store.Workflow, run *store.Run, state runState, status string, failure *failed) {
	run.Status, run.WaitingFor, run.WaitingUser, run.DueAt = status, "", 0, 0
	if failure != nil {
		run.ErrorStep, run.Error = failure.step, "internal_error"
		refusal := &slackapi.Error{}
		bad := &workflowdoc.Bad{}
		said := &appFailed{}
		if errors.As(failure.err, &said) {
			run.Error, state.Said = "app_step_failed", said.why
		} else if errors.As(failure.err, &refusal) {
			run.Error = refusal.Code
		} else if errors.As(failure.err, &bad) {
			run.Error = bad.Code
		} else {
			guard.Failed("workflow step", failure.err)
		}
	}
	if err := data.Write(context.WithoutCancel(ctx), func(writer *store.Writer) error { return engine.keep(writer, run, state) }); err != nil {
		return
	}
	engine.tell(ctx, data, workflow, *run, state)
}

// tell tells the one a run is with how it stands: the form that waits for
// them, that it goes on, that it ended.
func (engine *workflowEngine) tell(ctx context.Context, data *store.Store, workflow store.Workflow, run store.Run, state runState) {
	accounts, err := data.AccountsOf(ctx, []int64{run.StartedBy, run.WaitingUser})
	if err != nil {
		return
	}
	to := []string{}
	for _, account := range accounts {
		to = append(to, account)
	}
	engine.web.live.Send(to, realtime.Event{"type": "workflow_run", "run": runObject(workflow, run, state)})
}

// runObject is a run as its person's screen shows it: how far it is, and the
// form that waits for them.
func runObject(workflow store.Workflow, run store.Run, state runState) map[string]any {
	object := map[string]any{"id": run.ID, "workflow_id": run.Workflow, "title": workflow.Title, "status": run.Status,
		"error": run.Error, "error_step": run.ErrorStep, "started": run.StartedAt, "updated": run.UpdatedAt, "done": len(state.Log), "said": state.Said}
	count := 0
	state.Definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		count++
		if step.ID != run.WaitingFor || run.WaitingFor == "" {
			return
		}
		object["waiting_for"] = map[string]any{"id": step.ID, "type": step.Type}
		if step.Type == "form" {
			object["form"] = map[string]any{"step": step.ID, "title": state.Vars.Fill(step.Word("title")), "questions": step.Questions()}
		}
	})
	object["steps"] = count
	return object
}

// answer takes someone's answer to what a run waits for — a form's answers,
// a button's press — and goes on with it.
func (engine *workflowEngine) answer(ctx context.Context, me caller, id, step string, take func(*runState, workflowdoc.Step, *store.Writer, store.Run) error) error {
	answer := func(writer *store.Writer) error {
		run, waited, err := writer.TakeRun(id, step)
		if err != nil {
			return err
		}
		// A form is its one person's to fill in; a button, anyone's who sees it.
		if waited != 0 && waited != me.user.PK {
			return slackapi.Refuse("restricted_action")
		}
		state := runState{}
		if err := json.Unmarshal([]byte(run.State), &state); err != nil {
			return err
		}
		at, there := state.next()
		if !there || at.ID != step {
			return store.ErrNotFound
		}
		state.Person = me.user.ID
		if err := take(&state, at, writer, run); err != nil {
			return err
		}
		state.Vars[step+".user"] = workflowdoc.Value{Type: workflowdoc.User, Is: me.user.ID}
		state.Vars[step+".ended"] = workflowdoc.Value{Type: workflowdoc.Time, Is: float64(engine.web.now().Unix())}
		state.passed()
		return engine.keep(writer, &run, state)
	}
	err := me.data.Write(ctx, answer)
	// A button is seen a moment before its run is kept as waiting for it.
	if errors.Is(err, store.ErrNotFound) && engine.settled(ctx, id) {
		err = me.data.Write(ctx, answer)
	}
	if errors.Is(err, store.ErrNotFound) {
		return slackapi.Refuse("already_answered")
	}
	if err == nil {
		engine.goOn(id)
	}
	return err
}

// origin is the server's address as links in what a workflow writes carry
// it, "" while none is known.
func (w *web) origin() string {
	w.service.mu.RLock()
	server := w.service.notices.server
	w.service.mu.RUnlock()
	if server != nil {
		if origin := server.LinkOrigin(); origin != "" {
			return strings.TrimRight(origin, "/")
		}
	}
	if origin, ok := w.seenOrigin.Load().(string); ok {
		return origin
	}
	return ""
}
