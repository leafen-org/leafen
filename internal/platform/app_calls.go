package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// leafen_call to another app: POST /a/<app>/_/actions/<action>. The action
// runs as whom the calling run is for — that person, by what they may do in
// the app called and let the calling app do there, or no one, where the
// administrator's word alone stands — and is told which app called. It is
// answered as a screen's own press of it is.
//
// A calling run holds its place while it waits for the answer, so the runs
// called have places of their own (takePlace), which no other run takes and
// whose runs wait for none: they call no app further, by a mark on the run
// itself. So they always end, and no two apps wait for each other, however
// many call at once.

// calledBy marks a run another app called.
type calledBy struct {
	app *installed
	// request is the caller's own name for a change, "" for a read.
	request string
	// until is when the calling run is out of time, less what it needs to
	// read the answer.
	until time.Time
}

// callRefusal is why another app's action isn't run.
type callRefusal struct {
	status        int
	code, message string
	// need is what the server's administrator could do about it, nil where nothing.
	need *appNeed
}

func (refused callRefusal) Error() string { return refused.message }

func (refused callRefusal) answer() account.AppAnswer {
	return refusedCall(refused.status, refused.code, refused.message)
}

// appNeed is another app a run needed and the administrator hasn't given it:
// the platform's page tells the person, and has them ask (app_asks.go).
type appNeed struct {
	// App is the other app's id, Name what people call it, and Action the
	// action's name in their words where it is known.
	App    string `json:"app"`
	Name   string `json:"name"`
	Action string `json:"action,omitempty"`
	// For is what the calling app says it uses the other for (the manifest's why).
	For string `json:"for,omitempty"`
	// Why is the refusal's code, and May what the person may do of it: "let"
	// for an administrator who lets it there, "ask", "asked" or
	// "declined" lately for anyone else.
	Why string `json:"why"`
	May string `json:"may,omitempty"`
	// AsksAgain tells them how many people letting it there asks again (asks_again.go).
	AsksAgain int `json:"asksAgain,omitempty"`
}

// How often an app runs another's actions for each person, a run for no one
// counting as one person's: the numbers of its calls to the services.
const (
	appCallsPerMinute   = 600
	appChangesPerMinute = 120
)

// callCounts count an app's calls of others in the minute under way, by app and person.
type callCounts struct {
	mu      sync.Mutex
	minute  int64
	calls   map[string]int
	changes map[string]int
}

// admits counts a call, and says whether it is within the minute's.
func (counts *callCounts) admits(app, person string, changes bool, now time.Time) bool {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	if minute := now.Unix() / 60; minute != counts.minute || counts.calls == nil {
		counts.minute, counts.calls, counts.changes = minute, map[string]int{}, map[string]int{}
	}
	key := app + "\x00" + person
	if counts.calls[key] >= appCallsPerMinute || changes && counts.changes[key] >= appChangesPerMinute {
		return false
	}
	counts.calls[key]++
	if changes {
		counts.changes[key]++
	}
	return true
}

// mayCall says whether a run may run another app's action now, by everything
// but the request itself: the manifest, the administrator, the person, and
// what the run is. It is asked before an action runs, again once it has its
// place, and before the answer of a request made before is given again.
func (service *Service) mayCall(ctx context.Context, run performance, callee *installed, action string) (openedAction, error) {
	caller, language := run.app, service.language(ctx, run.person.UserID)
	calleeID := callee.manifest.ID
	if calleeID == caller.manifest.ID {
		return openedAction{}, callRefusal{status: http.StatusForbidden, code: "own_action", message: "An app runs its own functions itself, not through leafen_call."}
	}
	if shut := caller.keptShut("uses.apps"); shut != nil && caller.whole.Uses.runs(calleeID, action) {
		return openedAction{}, callRefusal{status: http.StatusForbidden, code: reasonNotApproved, message: shut.Error()}
	}
	if !caller.manifest.Uses.runs(calleeID, action) {
		return openedAction{}, callRefusal{status: http.StatusForbidden, code: "not_declared",
			message: "The manifest's uses.apps doesn't name this action of " + calleeID + "."}
	}
	links, err := readLinks(ctx, service.records(), `caller_id = ? AND callee_id = ? AND action = ?`, caller.manifest.ID, calleeID, action)
	if err != nil {
		return openedAction{}, callRefusal{status: http.StatusInternalServerError, code: "app_unread", message: "Whether the app may be called couldn't be read."}
	}
	held := link{}
	if len(links) > 0 {
		held = links[0]
	}
	_, opened, state := service.linkState(calleeID, action, held, len(links) > 0)
	need := func(code string) *appNeed {
		named := nameIn(opened.Name, language)
		return &appNeed{App: calleeID, Name: callee.manifest.NameIn(language), Action: named, For: nameIn(caller.manifest.Why[calleeID], language), Why: code}
	}
	reads := caller.manifest.actionReads(run.action)
	switch {
	case state == linkUnopened:
		return opened, callRefusal{status: http.StatusForbidden, code: "not_opened", message: "The app doesn't open this action to other apps, or doesn't any more.", need: need("not_opened")}
	case state == linkOff:
		return opened, callRefusal{status: http.StatusForbidden, code: "not_approved", message: "The server's administrator doesn't let this app run it.", need: need("not_approved")}
	case state == linkPaused:
		return opened, callRefusal{status: http.StatusServiceUnavailable, code: "app_paused", message: "The app is stopped.", need: need("app_paused")}
	case callee.data == nil:
		return opened, callRefusal{status: http.StatusServiceUnavailable, code: "app_unavailable", message: "The app's data can't be used now; the server's administrator sees why."}
	case reads && opened.Does != doesRead:
		return opened, callRefusal{status: http.StatusForbidden, code: "changes_something",
			message: "The manifest says the calling action only reads (reads): it runs only what reads in another app."}
	case run.person.UserID == "":
		return opened, nil
	}
	if service.checks.MayAct != nil {
		if may, err := service.checks.MayAct(ctx, run.person.UserID); err != nil || !may {
			return opened, callRefusal{status: http.StatusForbidden, code: "person_held", message: "No app may act as this person now."}
		}
	}
	if !service.mayUse(ctx, callee, run.person.UserID) {
		return opened, callRefusal{status: http.StatusForbidden, code: "not_given", message: "That app isn't open to this person.", need: need("not_given")}
	}
	let, err := service.allowed(ctx, caller, run.person.UserID)
	switch {
	case err != nil:
		return opened, callRefusal{status: http.StatusInternalServerError, code: "app_unread", message: "What the person let the app do couldn't be read."}
	case !let.Covers(account.AppAccess{calleeID + "/" + action: opened.may()}):
		return opened, callRefusal{status: http.StatusForbidden, code: "not_allowed", message: "The person hasn't let this app run it."}
	case run.byProgram() && opened.Does != doesRead:
		// What an agent, or a program with an app password, sets going changes
		// in the app called only what that app gives agents and asks no one about.
		if given, gives := callee.manifest.agentAction(action); !gives || given.Asks != "" {
			return opened, callRefusal{status: http.StatusForbidden, code: "asks_person",
				message: "Only the person does this, at a screen: an agent can't have it done through another app."}
		}
	}
	return opened, nil
}

// callAction answers a run's leafen_call to another app's action.
func (service *Service) callAction(ctx context.Context, run performance, method, path string, request string, body []byte) account.AppAnswer {
	slug, action, named := strings.Cut(strings.TrimPrefix(path, Prefix), "/_/actions/")
	refused := func(refusal callRefusal) account.AppAnswer {
		if refusal.need != nil && run.asks != nil {
			run.asks.needs(*refusal.need)
		}
		return refusal.answer()
	}
	callee, held := (*installed)(nil), false
	if named {
		callee, held = service.app(slug)
	}
	switch {
	case !named || !slugPattern.MatchString(slug) || !actionPattern.MatchString(action):
		return refusedCall(http.StatusNotFound, "no_service", "An app reaches another app by its actions alone: POST "+Prefix+"<app>/_/actions/<action>.")
	case run.called != nil:
		return refusedCall(http.StatusForbidden, "one_level", "An action another app called runs no other app's.")
	case run.guests || run.heldAsGuests():
		return refusedCall(http.StatusForbidden, "guests", "What a guest who came by a link sets going runs no other app's action.")
	case method != http.MethodPost:
		return refusedCall(http.StatusMethodNotAllowed, "method_not_allowed", "An action is run by POST.")
	case !held:
		refusal := callRefusal{status: http.StatusNotFound, code: "app_not_installed", message: "No app is installed at " + Prefix + slug + "/."}
		// The one of its uses that isn't there: a slug names no app that isn't installed.
		for id := range run.app.manifest.Uses.Apps {
			if service.appByID(id) == nil && len(run.app.manifest.Uses.Apps) == 1 {
				refusal.need = &appNeed{App: id, Name: id, For: nameIn(run.app.manifest.Why[id], service.language(ctx, run.person.UserID)), Why: refusal.code}
			}
		}
		return refused(refusal)
	}
	input, err := actionInput(strings.NewReader(string(body)))
	if err != nil {
		return refusedCall(http.StatusBadRequest, "input_invalid", "An action takes JSON.")
	}
	opened, err := service.mayCall(ctx, run, callee, action)
	refusal := callRefusal{}
	if errors.As(err, &refusal) {
		return refused(refusal)
	}
	changes := opened.Does != doesRead
	if !service.appCalls.admits(run.app.manifest.ID, run.person.UserID, changes, appNow()) {
		return refusedCall(http.StatusTooManyRequests, "too_many", "The app calls others too often: at most 600 a minute for each person, 120 of them changes.")
	}
	if !changes {
		answer, _ := service.runCalled(ctx, run, callee, action, input, "")
		return answer
	}
	if !requestPattern.MatchString(request) {
		return refusedCall(http.StatusBadRequest, "request_needed",
			`An action that changes something takes a name for the request, of 1–100 letters, digits, ".", "_", ":" or "-", in the header Idempotency-Key: the same one again is done once.`)
	}
	return service.once(ctx, appRequest{caller: run.app.manifest.ID, callee: callee.manifest.ID, action: action, request: request,
		person: run.person.UserID, input: input}, func() (account.AppAnswer, requestOutcome) {
		return service.runCalled(ctx, run, callee, action, input, request)
	})
}

// runCalled runs another app's action for a run, and says what came of the
// change it was asked for: whether it is done, didn't begin, or isn't known.
func (service *Service) runCalled(ctx context.Context, run performance, callee *installed, action string, input json.RawMessage,
	request string) (account.AppAnswer, requestOutcome) {
	until, bounded := ctx.Deadline()
	if !bounded {
		until = time.Now().Add(appCallWait)
	}
	until = until.Add(-appengine.WrapUp)
	if time.Until(until) <= 0 {
		return refusedCall(http.StatusGatewayTimeout, "app_too_slow", "Too little of the calling action's time is left."), requestLeft
	}
	called := performance{app: callee, person: run.person, action: action, by: byCaller, as: run.kind(), reaches: run.reachesOfOthers(), made: run.made, asks: &asksOfRun{},
		told: map[string]any{"input": input, "caller": map[string]string{"app": run.app.manifest.ID,
			"name": run.app.manifest.NameIn(service.language(ctx, run.person.UserID)), "request": request}},
		called: &calledBy{app: run.app, request: request, until: until},
		stands: func(ctx context.Context, callee *installed) error {
			_, err := service.mayCall(ctx, run, callee, action)
			return err
		}}
	within, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	output, err := service.perform(within, called)
	refusal := callRefusal{}
	switch {
	case errors.As(err, &refusal):
		return refusal.answer(), requestLeft
	case err != nil:
		status, code, message := actionRefusal(err)
		outcome := requestUnknown
		if errors.As(err, new(appengine.Refusal)) || neverRan(err) {
			outcome = requestLeft
		}
		return refusedCall(status, code, message), outcome
	}
	if !json.Valid(output) {
		output, _ = json.Marshal(string(output))
	}
	body, err := json.Marshal(map[string]any{"ok": true, "output": json.RawMessage(output)})
	if err != nil || len(body) > maxCallBody {
		return refusedCall(http.StatusRequestEntityTooLarge, "answer_too_large", "The action's answer is larger than 1 MiB."), requestDone
	}
	return account.AppAnswer{Status: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: body}, requestDone
}

// neverRan says a run failed before anything of its action ran.
func neverRan(err error) bool {
	return tooBusy(err) || errors.Is(err, errAppGone) || errors.Is(err, errUnread) || errors.As(err, new(appPaused)) || appengine.DoesntLoad(err)
}
