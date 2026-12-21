package app

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The window's side of the first run's steps (first_run_state.go): which are
// left for the person who set the server up, a step done or left for later,
// the steps over, and those left for later brought back from Settings; while
// an agent goes through the first run by commands, that person's window
// follows it and opens the screen a command asked for. And, for a setup
// screen open while an agent sets the server up from its conversation
// (first_run_person_ask.go), that it is set up now and,
// to the screen that holds the setup code, the one sign-in that lets it go
// on as the first administrator the person said yes to.

type setupStepsResponse struct {
	Steps   []string `json:"steps"`
	Skipped []string `json:"skipped"`
	Done    bool     `json:"done"`
	// The steps' round (setupState.Round), which the window's presses name.
	Round int `json:"round"`
	// For the setup person (owner): an agent's command was taken a short
	// while ago, and the screen the last one asked to open.
	Owner  bool       `json:"owner,omitzero"`
	Follow bool       `json:"follow,omitzero"`
	Open   *setupOpen `json:"open,omitempty"`
	// For the setup person: the start settings' address while it is the
	// server's (standingStartAddress), so the address step opens saying so
	// rather than asking first.
	StartAddress string `json:"startAddress,omitzero"`
}

type setupStepInput struct {
	Step string `json:"step"`
	Done bool   `json:"done"`
	// The round the press was made in, where the window names it.
	Round *int `json:"round,omitempty"`
}

// setupRoundInput is a step's or the steps' end press's round.
type setupRoundInput struct {
	Round *int `json:"round,omitempty"`
}

// inRound says whether a press belongs to the steps as they stand: one the
// window kept while the server couldn't be reached goes once it answers
// again (web/src/lib/firstRunSteps.ts), and steps Settings brought back
// meanwhile — on another device too — are not passed or ended by it. A press
// that names no round (an older window, a command) is taken as before.
func (state setupState) inRound(round *int) bool {
	return round == nil || *round == state.Round
}

type setupAgentStartInput struct {
	SetupCode string `json:"setupCode"`
	// The asking screen's own claim, if it sent one (setup_claims.go).
	Claim string `json:"claim,omitempty"`
}

type setupAgentStartResponse struct {
	Configured bool `json:"configured,omitzero"`
	// The asking screen's own claim set the server up: nothing elsewhere to follow.
	Own bool `json:"own,omitzero"`
	// A one-time device code that signs the setup screen in.
	SignIn string `json:"signIn,omitempty"`
}

func registerSetupRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/first-run", readSetupSteps)
	event.Router.POST(apiRoot+"/first-run/steps", passSetupStep)
	event.Router.POST(apiRoot+"/first-run/finish", finishSetupSteps)
	event.Router.POST(apiRoot+"/first-run/reopen", reopenSetupSteps)
	event.Router.POST(apiRoot+"/setup/agent-start", readSetupAgentStart)
}

// setupStepsFor answers with the steps the signed-in person has: none for
// anyone but whoever set the server up.
func setupStepsFor(event *core.RequestEvent, state setupState) error {
	user, _ := authenticatedUser(event)
	response := setupStepsResponse{Steps: []string{}, Skipped: []string{}, Done: true}
	if state.SetupBy == user.Id {
		response = setupStepsResponse{Steps: state.stepsLeft(), Skipped: skippedStillToDo(event.App, state), Done: state.Done, Round: state.Round}
	}
	// A server that takes no changes of its own asks for none of them: a press
	// in one wouldn't be kept, and whoever comes there looks after the pair.
	if serverChangesElsewhere(event.App) || replicationPaused(event.App) {
		response.Steps, response.Skipped = []string{}, []string{}
	}
	if setupOwner(event.App, state) == user.Id {
		response.Owner = true
		response.StartAddress = standingStartAddress()
		response.Follow = state.following()
		if state.Open != nil && time.Since(time.UnixMilli(state.Open.At)) < setupRequestLasting {
			response.Open = state.Open
		}
	}
	return event.JSON(http.StatusOK, response)
}

// skippedStillToDo are the steps left for later that are still to do: one
// done elsewhere since — the outside address an agent or the person turned
// on, an agent connected — isn't offered again (2026-12-02: Settings still
// offered to finish "access from outside" after an agent had turned it on).
func skippedStillToDo(app core.App, state setupState) []string {
	return slices.DeleteFunc(slices.Clone(state.Skipped), func(step string) bool {
		switch step {
		case "address":
			return outsideOrigin(configuredPublicOrigin())
		case "agents":
			return len(setupAgentNames(app, state.SetupBy)) > 0
		}
		return false
	})
}

func setupSignedIn(event *core.RequestEvent) bool {
	if _, ok := authenticatedUser(event); ok {
		return true
	}
	_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	return false
}

func readSetupSteps(event *core.RequestEvent) error {
	if !setupSignedIn(event) {
		return nil
	}
	return setupStepsFor(event, setupKeeperOf(event.App).read())
}

func passSetupStep(event *core.RequestEvent) error {
	if !setupSignedIn(event) {
		return nil
	}
	input := setupStepInput{}
	if err := event.BindBody(&input); err != nil || !slices.Contains(setupStepNames, input.Step) {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the step.",
			firstNonempty(requestBodyProblem("step", err), fmt.Sprintf("step is %s, not %.80q", strings.Join(setupStepNames, " or "), input.Step))))
	}
	keeper := setupKeeperOf(event.App)
	user, _ := authenticatedUser(event)
	if state := keeper.read(); state.SetupBy != user.Id || !state.inRound(input.Round) {
		return setupStepsFor(event, state)
	}
	keeper.pass(event.App, input.Step, input.Done)
	return setupStepsFor(event, keeper.read())
}

func finishSetupSteps(event *core.RequestEvent) error {
	if !setupSignedIn(event) {
		return nil
	}
	user, _ := authenticatedUser(event)
	// No body, as an older window or a command sends, names no round.
	input := setupRoundInput{}
	_ = event.BindBody(&input)
	state := setupKeeperOf(event.App).change(event.App, func(state *setupState) {
		if state.SetupBy == user.Id && state.inRound(input.Round) {
			state.Done = true
		}
	})
	return setupStepsFor(event, state)
}

// reopenSetupSteps brings back the steps left for later; on a server set up
// before the steps were the server's, by its administrator.
func reopenSetupSteps(event *core.RequestEvent) error {
	if !setupSignedIn(event) {
		return nil
	}
	user, _ := authenticatedUser(event)
	administrator, err := isAdministrator(event.App, user.Id)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the setup state.", err)
	}
	state := setupKeeperOf(event.App).change(event.App, func(state *setupState) {
		if state.SetupBy == "" && administrator {
			state.SetupBy = user.Id
		}
		if state.SetupBy == user.Id {
			state.Skipped = []string{}
			state.Done = false
			state.Round++
		}
	})
	return setupStepsFor(event, state)
}

// readSetupAgentStart tells a setup screen that the server is set up — by
// that screen's own claim, or elsewhere — and, where the screen holds the
// setup code (a server that takes none can't tell its setup person's screen
// from anyone's), gives it the sign-in an agent's confirmed name left, once.
func readSetupAgentStart(event *core.RequestEvent) error {
	input := setupAgentStartInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the setup code.", bodyRefusalReason("setup code", err)))
	}
	configured, err := administratorConfigured(event.App)
	if err != nil {
		return err
	}
	if !configured {
		return event.JSON(http.StatusOK, setupAgentStartResponse{})
	}
	if claims := setupClaimsOf(event.App); claims.own(input.Claim) {
		return event.JSON(http.StatusOK, setupAgentStartResponse{Configured: true, Own: true})
	} else if claims.agentStarting() {
		// Not yet: the agent's start is still making what this screen goes on with.
		return event.JSON(http.StatusOK, setupAgentStartResponse{})
	}
	if !setupCodeRequired() || strings.TrimSpace(input.SetupCode) == "" {
		return event.JSON(http.StatusOK, setupAgentStartResponse{Configured: true})
	}
	state, address := setupCodeStateOf(event.App), "address:"+requestLimitAddress(event.RealIP())
	if admitted, _ := state.failures.admit(address, time.Now()); !admitted {
		event.Response.Header().Set("Retry-After", "900")
		return apiError(event, http.StatusTooManyRequests, errorCodeSetupCodeLimited, "Too many setup codes were tried. Wait a while and try again.")
	}
	if !setupCodeAccepts(event.App, input.SetupCode) {
		return event.JSON(http.StatusOK, setupAgentStartResponse{Configured: true})
	}
	state.failures.refund(address)
	return event.JSON(http.StatusOK, setupAgentStartResponse{Configured: true, SignIn: setupKeeperOf(event.App).takeHandoff(event.App)})
}
