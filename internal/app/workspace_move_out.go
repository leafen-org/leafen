package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Moving one workspace to another Leafen server, the sending side
// (workspace_move_in.go is the receiving side). Its owner, given the code the
// new workspace's owner made, checks it: the new server answers with its
// version and the accounts there, and the workspace's people are each
// offered the account with the same email. Once the owner confirms the pairs,
// the workspace stops taking changes (workspace_move_fence.go), its bundle is
// made as Settings › Export makes one, sent, and handed over with its people;
// the new server brings it in, and the counts on both sides are compared.
// The private pages of the people paired go to their accounts there, in the
// move's bundle, which goes only from server to server. The workspace stays
// here, reading only, pointing to its new place; so do the private pages of
// the people not paired, as the move says before it starts, naming whose
// (workspace_move_kept_pages.go).

const (
	workspaceMoveOutStoreKey = "leafenWorkspaceMoveOut"
	workspaceMoveExportWait  = 2 * time.Hour
	workspaceMovePoll        = time.Second
)

type workspaceMoveOut struct {
	app  core.App
	jobs *durableJobRunner
	mu   sync.Mutex
	busy map[string]bool
	// letGo stops a move under way here, for one canceled while it waits
	// (workspace_move_wait.go).
	letGo map[string]context.CancelFunc
}

func workspaceMoveOutOf(app core.App, jobs *durableJobRunner) *workspaceMoveOut {
	return app.Store().GetOrSet(workspaceMoveOutStoreKey, func() any {
		return &workspaceMoveOut{app: app, jobs: jobs, busy: map[string]bool{}, letGo: map[string]context.CancelFunc{}}
	}).(*workspaceMoveOut)
}

// workspaceMovePerson is one of the workspace's people, and the account on
// the new server with the same email, if any.
type workspaceMovePerson struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	Suggestion string `json:"suggestion,omitempty"`
	// Self is whoever checks the code, who moves the workspace.
	Self bool `db:"-" json:"self,omitzero"`
}

type workspaceMoveCheck struct {
	To       string                 `json:"to"`
	Release  string                 `json:"release"`
	People   []workspaceMovePerson  `json:"people"`
	Accounts []workspaceMoveAccount `json:"accounts"`
	// PagesHere are the pages here; Stays, whose private pages the owner
	// doesn't open, which go with each person paired and otherwise stay here
	// (workspace_move_kept_pages.go).
	PagesHere int                      `json:"pagesHere"`
	Stays     []workspaceMoveKeptPages `json:"stays"`
	// OwnPages are the private pages of whoever checks the code: theirs there
	// too once matched, else the private pages of who made the code.
	OwnPages int `json:"ownPages,omitzero"`
	// Waits is what goes on in the workspace, which the move waits for
	// (workspace_move_wait.go).
	Waits []workspaceMoveWait `json:"waits,omitempty"`
	// Public is what is open to the web here, which arrives closed there.
	Public *workspaceMovePublic `json:"public,omitempty"`
}

// workspaceMoveReport is what a move says it carried, here and there.
type workspaceMoveReport struct {
	Here  workspaceMoveCounts `json:"here"`
	There workspaceMoveCounts `json:"there"`
	// Compared says both servers counted what went (workspace_move_compared.go):
	// only then do the two counts say whether everything is there. Stays are
	// the private pages that stay here, FilesOut the files its pages name
	// that couldn't go, and LeftOut the places the new server's import had to
	// leave out, which it names there.
	Compared bool `json:"compared,omitzero"`
	Stays    int  `json:"stays,omitzero"`
	FilesOut int  `json:"filesOut,omitzero"`
	LeftOut  int  `json:"leftOut,omitzero"`
	// Sent is kept while the new server brings it in.
	Sent *workspaceMoveSent `json:"sent,omitempty"`
	// Unheard is a move whose end this server hasn't heard, Apart one whose
	// workspace took changes in both places (workspace_move_unheard.go), and
	// Told that the new server knows this one heard it is there.
	Unheard *workspaceMoveUnheard `json:"unheard,omitempty"`
	Apart   *workspaceMoveApart   `json:"apart,omitempty"`
	Told    bool                  `json:"told,omitzero"`
	// Plan is what a move that waits was asked, and Waits what one that
	// stopped had waited for (workspace_move_wait.go).
	Plan  *workspaceMovePlan  `json:"plan,omitempty"`
	Waits []workspaceMoveWait `json:"waits,omitempty"`
}

type workspaceMoveOutStatus struct {
	State     string               `json:"state"`
	Step      string               `json:"step,omitempty"`
	MovedTo   string               `json:"movedTo,omitempty"`
	ErrorCode string               `json:"errorCode,omitempty"`
	Report    *workspaceMoveReport `json:"report,omitempty"`
	// Release is this server's, which the new one must be no older than: the
	// screen says it before a move.
	Release string `json:"release,omitempty"`
	// Waits is what a move at the step "wait" waits for, the workspace taking
	// changes until it begins, or what one that waited in vain had waited for
	// (workspace_move_wait.go).
	Waits []workspaceMoveWait `json:"waits,omitempty"`
	// UnheardSince is when the new server last answered, while it doesn't.
	UnheardSince string `json:"unheardSince,omitempty"`
	// Apart is told the workspace's owner alone, as is Public: what a
	// workspace that moved still has open to the web here.
	Apart  *workspaceMoveApart  `json:"apart,omitempty"`
	Public *workspaceMovePublic `json:"public,omitempty"`
}

func (out *workspaceMoveOut) read(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	status := readWorkspaceMoveOut(event.App, workspaceID)
	// dropped read: a member's check; unread, the guest's check below reads again and answers
	if _, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceRead); err != nil {
		// A guest hears it too, and where the pages they were given went; no more.
		if _, guestErr := readGuestWorkspaceChangeSnapshot(event.App, user.Id, workspaceID); guestErr != nil {
			return refusalUnlessStorage(guestErr, func() error {
				return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
			})
		}
		if status.Step == workspaceMoveStepWait {
			return event.JSON(http.StatusOK, workspaceMoveOutStatus{State: "none"})
		}
		return event.JSON(http.StatusOK, workspaceMoveOutStatus{State: status.State, MovedTo: status.MovedTo})
	}
	// dropped read: whom to tell; unread, no one is told this time
	if _, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceOwner); err != nil {
		status.Apart = nil
	} else {
		status = status.withPublic(event.App, workspaceID)
	}
	return event.JSON(http.StatusOK, status)
}

// withPublic is a workspace's status as its owner reads it: with what one that
// moved still has open to the web here.
func (status workspaceMoveOutStatus) withPublic(app core.App, workspaceID string) workspaceMoveOutStatus {
	if status.State == workspaceMoveMoved {
		// dropped read: a status only; unread, what is open to the web isn't told this time
		status.Public, _ = workspaceMovePublicOf(app, workspaceID)
	}
	return status
}

func readWorkspaceMoveOut(app core.App, workspaceID string) workspaceMoveOutStatus {
	stored := struct {
		MovedTo   string `db:"moved_to"`
		State     string `db:"state"`
		Step      string `db:"step"`
		ErrorCode string `db:"error_code"`
		Report    string `db:"report_json"`
	}{}
	// dropped read: a status only; unread, the move is told as none this time and the screen asks again
	if err := app.DB().NewQuery(`SELECT [[moved_to]], [[state]], [[step]], [[error_code]], [[report_json]]
		FROM {{leafen_workspace_moves_out}} WHERE [[workspace_id]] = {:id}`).Bind(dbx.Params{"id": workspaceID}).One(&stored); err != nil {
		return workspaceMoveOutStatus{State: "none", Release: ReleaseVersion()}
	}
	status := workspaceMoveOutStatus{Release: ReleaseVersion(), State: stored.State, Step: stored.Step, MovedTo: stored.MovedTo, ErrorCode: stored.ErrorCode}
	report := workspaceMoveReport{}
	if json.Unmarshal([]byte(stored.Report), &report) != nil {
		return status
	}
	if report.Unheard != nil {
		status.UnheardSince = time.UnixMilli(report.Unheard.Since).UTC().Format(time.RFC3339)
	}
	status.Apart, status.Waits = report.Apart, report.Waits
	if status.State == workspaceMoveSending && status.Step == workspaceMoveStepWait {
		// dropped read: a status only; unread, what it waits for is told on the next look
		status.Waits, _ = workspaceMoveWaitsOf(app, workspaceID)
	}
	if report.There.Pages > 0 || report.Compared || report.There.Bodies != nil {
		report.Sent, report.Unheard, report.Apart, report.Told = nil, nil, nil, false
		status.Report = &report
	}
	return status
}

type workspaceMoveOutInput struct {
	Code string `json:"code"`
	// Pairs are the accounts there the owner confirmed, by person here.
	Pairs map[string]string `json:"pairs"`
}

// owner is the workspace a request names and its decoded code, when its
// owner asks with a code that is open.
func (out *workspaceMoveOut) owner(event *core.RequestEvent, input *workspaceMoveOutInput) (workspaceAuthorization, serverMoveCode, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return workspaceAuthorization{}, serverMoveCode{}, false
	}
	if event.BindBody(input) != nil {
		_ = apiError(event, http.StatusBadRequest, errorCodeWorkspaceMoveCodeInvalid, "That isn't a workspace move code.")
		return workspaceAuthorization{}, serverMoveCode{}, false
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("workspaceId")), permissionWorkspaceOwner)
	if storageFailure(err) {
		_ = apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't read the workspace.", err)
		return workspaceAuthorization{}, serverMoveCode{}, false
	} else if err != nil {
		_ = apiError(event, http.StatusForbidden, errorCodePermissionDenied, "Only the workspace's owner moves a workspace.")
		return workspaceAuthorization{}, serverMoveCode{}, false
	}
	if refuseMovedWorkspaceMove(event, authorization.WorkspaceID) {
		return workspaceAuthorization{}, serverMoveCode{}, false
	}
	if strings.TrimSpace(input.Code) == "" {
		_ = refuseMissingInput(event, errorCodeWorkspaceMoveCodeInvalid, "code", "the workspace move code the workspace it moves to shows.")
		return workspaceAuthorization{}, serverMoveCode{}, false
	}
	code, err := decodeMoveCode(workspaceMoveCodePrefix, input.Code, time.Now())
	if err != nil {
		_ = apiError(event, http.StatusBadRequest, errorCodeWorkspaceMoveCodeInvalid,
			"That isn't a workspace move code, or it ran out; make a new one in the workspace it moves to.")
		return workspaceAuthorization{}, serverMoveCode{}, false
	}
	if err := setWorkspaceMoveReach(event.Request.Context(), event.App, &code, user.Id); err != nil {
		_ = apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't read who moves the workspace.", err)
		return workspaceAuthorization{}, serverMoveCode{}, false
	}
	if workspaceMoveInOf(event.App, out.jobs).madeHere(code) {
		_ = apiError(event, http.StatusBadRequest, errorCodeWorkspaceMoveSameServer,
			"That code is from this server, where this workspace already is; a workspace moves only to another server.")
		return workspaceAuthorization{}, serverMoveCode{}, false
	}
	return authorization, code, true
}

// workspaceMoveAsked is a move as its owner asked for it: with which
// accounts, and where to.
type workspaceMoveAsked struct {
	authorization workspaceAuthorization
	code          serverMoveCode
	reached, from string
	people        []workspaceImportPerson
	members       []string
}

var errWorkspaceMovePairUnknown = errors.New("a person was matched with an account the new server didn't offer")

// workspaceMoveAskedOf pairs the workspace's people of now as its owner asked.
func workspaceMoveAskedOf(app core.App, authorization workspaceAuthorization, code serverMoveCode, reached string, check workspaceMoveCheck,
	plan workspaceMovePlan) (workspaceMoveAsked, error) {
	accounts := map[string]bool{}
	for _, account := range check.Accounts {
		accounts[account.ID] = true
	}
	people := []workspaceImportPerson{}
	members := []string{}
	for _, person := range check.People {
		target := plan.Pairs[person.ID]
		if target != "" && !accounts[target] {
			return workspaceMoveAsked{}, errWorkspaceMovePairUnknown
		}
		guest := person.Role == workspaceMoveGuestRole
		people = append(people, workspaceImportPerson{SourceID: person.ID, TargetID: target, Name: person.Name, Email: person.Email, Guest: guest})
		// A guest paired stays a guest there, with the pages shared with them.
		if target != "" && !guest {
			members = append(members, target)
		}
	}
	// The people it keeps by name go too, not paired (workspace_move_kept_people.go).
	kept, err := workspaceMoveKeptPeopleOf(app, authorization.WorkspaceID)
	if err != nil {
		return workspaceMoveAsked{}, err
	}
	toBe, err := workspaceMoveMembersToBe(app, authorization.WorkspaceID)
	if err != nil {
		return workspaceMoveAsked{}, err
	}
	return workspaceMoveAsked{authorization: authorization, code: code, reached: reached, from: plan.From,
		people: append(append(people, kept...), toBe...), members: members}, nil
}

// start checks the code again, stops the workspace's changes and moves it,
// once what goes on in it is done (workspace_move_wait.go).
func (out *workspaceMoveOut) start(event *core.RequestEvent) error {
	input := workspaceMoveOutInput{}
	authorization, code, ok := out.owner(event, &input)
	if !ok {
		return nil
	}
	if held, err := heldBeforeMove(event, code); held {
		return err
	}
	check, reached, err := workspaceMoveCheckOf(event.Request.Context(), event.App, authorization, code)
	if err != nil {
		return workspaceMoveCheckRefused(event, err)
	}
	// Where the new server says to look for a workspace this one hasn't heard is there.
	from := serverMoveRequestOrigin(event.Request)
	if public := requestOrigin(event.Request); public != "" {
		from = public
	}
	plan := workspaceMovePlan{Pairs: input.Pairs, From: from}
	move, err := workspaceMoveAskedOf(event.App, authorization, code, reached, check, plan)
	if errors.Is(err, errWorkspaceMovePairUnknown) {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMoveFailed, "A person was matched with an account the new server didn't offer.")
	} else if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't read the workspace's people.", err)
	}
	// A key's call asks its person once the new server answered, every
	// person's account is one it offered and the workspace isn't moving
	// already (user_key_acting_ask.go).
	if !out.claim(authorization.WorkspaceID, true) {
		return apiError(event, http.StatusConflict, errorCodeWorkspaceMoveFailed, "This workspace is moving now.")
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	if !out.claim(authorization.WorkspaceID, false) {
		return apiError(event, http.StatusConflict, errorCodeWorkspaceMoveFailed, "This workspace is moving now.")
	}
	began, err := beginWorkspaceMove(event.App, authorization.WorkspaceID, authorization.PrincipalID, reached, plan, false)
	if err != nil {
		out.done(authorization.WorkspaceID)
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceMoveFailed, "Couldn't start the move.", err)
	}
	if !serverBackgroundOf(event.App).run("workspace move", func(ctx context.Context) { out.run(ctx, move, plan, began) }) {
		out.done(authorization.WorkspaceID)
	}
	return event.JSON(http.StatusAccepted, readWorkspaceMoveOut(event.App, authorization.WorkspaceID))
}

// claim marks the workspace as moving, false when it moves already; only
// looking, it marks nothing.
func (out *workspaceMoveOut) claim(workspaceID string, onlyLooking bool) bool {
	out.mu.Lock()
	defer out.mu.Unlock()
	if out.busy[workspaceID] {
		return false
	}
	if !onlyLooking {
		out.busy[workspaceID] = true
	}
	return true
}

func (out *workspaceMoveOut) done(workspaceID string) {
	out.mu.Lock()
	delete(out.busy, workspaceID)
	delete(out.letGo, workspaceID)
	out.mu.Unlock()
}

// move makes the bundle, sends it with the people, and waits for the new
// server to bring it in. A failure lifts the fence: the workspace is as it was.
// A server stopping (ctx) is no failure: the move stays as it stands, for the
// server's next start to go on with (workspace_move_resume.go).
func (out *workspaceMoveOut) move(ctx context.Context, move workspaceMoveAsked) {
	app := out.app
	authorization, code, origin, from, people, members := move.authorization, move.code, move.reached, move.from, move.people, move.members
	workspaceID, actorID := authorization.WorkspaceID, authorization.PrincipalID
	report := workspaceMoveReport{}
	step := func(name string) {
		_ = setWorkspaceMove(app, workspaceID, actorID, origin, workspaceMoveSending, name, "", report)
	}
	failWith := func(stage, code string, err error) {
		if ctx.Err() != nil {
			return
		}
		app.Logger().Warn("workspace move: it stopped", "workspaceId", workspaceID, "stage", stage, "error", err)
		failWorkspaceMove(app, workspaceID, actorID, origin, stage, code, nil)
	}
	fail := func(stage string, err error) { failWith(stage, errorCodeWorkspaceMoveFailed, err) }
	// The private pages of the people paired go too, each to its account
	// there, and every one of the owner's own, those their access was taken
	// off as well, which an export of theirs leaves out
	// (workspace_export_private_opens.go).
	carried := []string{actorID}
	for _, person := range people {
		if person.TargetID != "" && person.SourceID != actorID {
			carried = append(carried, person.SourceID)
		}
	}
	jobID, err := out.export(ctx, actorID, workspaceID, carried)
	if err != nil {
		fail(workspaceMoveStepExport, err)
		return
	}
	if report.Sent, err = workspaceMoveSentOf(app, authorization, jobID, carried); err != nil {
		fail("export", err)
		return
	}
	step("send")
	artifact, file, err := openWorkspaceExportArtifact(app, jobID, actorID, workspaceID)
	if err != nil {
		fail("export", err)
		return
	}
	bundlePath := file.Name()
	// Who the workspace names that is in it no more goes too, not paired
	// (workspace_move_former_people.go), and who isn't in it yet
	// (workspace_move_invitees.go).
	named, err := newWorkspaceMoveNamed(app, workspaceID, people)
	if err == nil {
		err = named.bundle(bundlePath)
	}
	if err != nil {
		_ = file.Close()
		fail("send", err)
		return
	}
	response, err := workspaceMoveAsk(ctx, code, origin, http.MethodPut, "/bundle", file, "application/vnd.leafen.archive+zip", 6*time.Hour)
	_ = file.Close()
	if err != nil {
		fail("send", err)
		return
	}
	sent := struct {
		SHA256 string `json:"sha256"`
		Bytes  int64  `json:"bytes"`
	}{}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&sent) != nil ||
		sent.SHA256 != artifact.SHA256 || sent.Bytes != artifact.Bytes {
		err := workspaceMoveError(response)
		_ = response.Body.Close()
		fail("send", err)
		return
	}
	_ = response.Body.Close()
	history, err := out.sendHistoryTo(ctx, code, origin, "/history", workspaceID, bundlePath, named)
	if err != nil {
		fail("send", err)
		return
	}
	historyFiles := []workspaceMoveHistoryFile{}
	if history != "" {
		if historyFiles, err = out.sendHistoryFiles(ctx, code, origin, "", workspaceID, bundlePath); err != nil {
			fail("send", err)
			return
		}
	}
	// Handed over, it goes on when this server starts again (workspace_move_resume.go).
	if err := keepWorkspaceMoveOutCode(app, workspaceID, code, origin); err != nil {
		fail("bring-in", err)
		return
	}
	step("bring-in")
	access, err := out.sendAccessTo(ctx, code, origin, workspaceID, bundlePath, carried)
	if err != nil {
		fail("bring-in", err)
		return
	}
	response, err = workspaceMoveAsk(ctx, code, origin, http.MethodPost, "/finish",
		workspaceMoveFinishInput{SHA256: sent.SHA256, History: history, People: append(people, named.people()...), Members: members,
			HistoryFiles: historyFiles, Access: access, From: from}, "", time.Minute)
	if err != nil {
		fail("bring-in", err)
		return
	}
	if response.StatusCode != http.StatusAccepted {
		err := workspaceMoveError(response)
		_ = response.Body.Close()
		failWith("bring-in", workspaceMoveRefusalCode(response), err)
		return
	}
	_ = response.Body.Close()
	out.awaitBringIn(ctx, workspaceID, actorID, code, origin)
}
