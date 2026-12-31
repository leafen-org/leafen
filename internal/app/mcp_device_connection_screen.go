package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An agent's request to connect (mcp_device_connections.go) may also be
// allowed on Leafen's own screen — its settings, in the browser or the
// desktop app, where a person with no agent connected yet is — with the code the agent showed:
// signed in themselves, never with a key, the screen's confirm is their
// yes, as for what they do there. The connection reaches all their
// workspaces with everything they may do, as `leafen connect` makes one — or,
// with pages chosen (pageIds), those alone —, and
// its key lives as long as the screen's key life says (expiresIn, as a
// connection code's) — or doesn't end, chosen so —, within its
// organizations' days.

func registerMCPDeviceConnectionScreenRoutes(event *core.ServeEvent) {
	event.Router.POST(apiRoot+mcpDeviceConnectionPath+"/find", findMCPDeviceConnectionOnScreen)
	event.Router.POST(apiRoot+mcpDeviceConnectionPath+"/decide", decideMCPDeviceConnectionOnScreen)
}

type mcpDeviceConnectionScreenInput struct {
	Code      string `json:"code"`
	Allow     bool   `json:"allow"`
	ExpiresIn string `json:"expiresIn"`
	// PageIDs are the pages the person keeps it to, left out for every page
	// (mcp_connection_given_pages.go).
	PageIDs []string `json:"pageIds"`
}

// The screen words its confirm itself, in the language it reads in, from
// the parts: which agent, as which account, from where — the address, its
// country, or that a container's network hid it — and when. The server's
// own sentences beside them (question, effect) are in Korean or English
// only, the languages its words have: on a Vietnamese screen the confirm's
// body read in English (2026-11-29).
type mcpDeviceConnectionScreenView struct {
	Name        string `json:"name"`
	Account     string `json:"account"`
	From        string `json:"from"`
	FromCountry string `json:"fromCountry,omitempty"`
	FromHidden  bool   `json:"fromHidden,omitzero"`
	AskedAt     int64  `json:"askedAt"`
	ExpiresAt   int64  `json:"expiresAt"`
	Question    string `json:"question"`
	Effect      string `json:"effect"`
	// GuestOnly says the person is only a guest where it would reach, whose
	// confirm says the pages shared with them (agentConnectGuestOnly).
	GuestOnly bool `json:"guestOnly,omitzero"`
}

// mcpDeviceConnectionOnScreen is the request with the code typed and what
// allowing it gives, for the person signed in; handled when it answered.
func mcpDeviceConnectionOnScreen(event *core.RequestEvent, input *mcpDeviceConnectionScreenInput) (mcpDeviceConnection, mcpDevicePlan, personAsk, bool, error) {
	user, ok, err := signedInPerson(event)
	if !ok {
		return mcpDeviceConnection{}, mcpDevicePlan{}, personAsk{}, true, err
	}
	if err := event.BindBody(input); err != nil {
		return mcpDeviceConnection{}, mcpDevicePlan{}, personAsk{}, true, apiError(event, http.StatusBadRequest,
			errorCodeMCPDeviceConnectionInvalid, refusalMessage("Check the request to connect.", bodyRefusalReason("request", err)))
	}
	if !mcpTokenLifetimeKnown(input.ExpiresIn) {
		return mcpDeviceConnection{}, mcpDevicePlan{}, personAsk{}, true, apiError(event, http.StatusBadRequest, errorCodeMCPDeviceConnectionInvalid,
			"expiresIn is 7d, 30d, 90d, 180d, 1y or never (no expiry), or left out for a year.")
	}
	limiter := mcpDeviceConnectionLimiterOf(event.App)
	now := time.Now()
	tooMany := func() error {
		event.Response.Header().Set("Retry-After", "900")
		apiErrorBecause(event, "", mcpDeviceRefusedTooManyWrongCodes)
		return apiError(event, http.StatusTooManyRequests, errorCodeMCPDeviceConnectionLimited,
			"Too many wrong codes were tried. Wait a while and try again.")
	}
	if admitted, _ := limiter.wrongCodes.admit("person:"+user.Id, now); !admitted {
		return mcpDeviceConnection{}, mcpDevicePlan{}, personAsk{}, true, tooMany()
	}
	if admitted, _ := limiter.serverWrongs.admit("server", now); !admitted {
		limiter.wrongCodes.refund("person:" + user.Id)
		return mcpDeviceConnection{}, mcpDevicePlan{}, personAsk{}, true, tooMany()
	}
	request, found, err := findWaitingMCPDeviceConnection(event.App, input.Code)
	if err != nil {
		return request, mcpDevicePlan{}, personAsk{}, true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeMCPDeviceConnectionFailed,
			"Couldn't read the request to connect.", err)
	}
	if !found {
		return request, mcpDevicePlan{}, personAsk{}, true, mcpDeviceScreenRefused(event, http.StatusNotFound, mcpDeviceRefusedCodeUnknown,
			"No agent waits with this code: it may be mistyped, used, or past its ten minutes.")
	}
	limiter.wrongCodes.refund("person:" + user.Id)
	limiter.serverWrongs.refund("server")
	connect, err := planAgentConnection(event.App, request.ClientName, "", user.Id)
	if _, refused := agentConnectRefusalWords(err); refused {
		cause, said := mcpDeviceRefusalOf(err)
		return request, mcpDevicePlan{}, personAsk{}, true, mcpDeviceScreenRefused(event, http.StatusConflict, cause, said)
	}
	if err != nil {
		return request, mcpDevicePlan{}, personAsk{}, true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeMCPDeviceConnectionFailed,
			"Couldn't read the workspaces an agent would reach.", err)
	}
	plan := mcpDevicePlan{OwnerID: user.Id, Lifetime: input.ExpiresIn}
	for _, row := range connect.Workspaces {
		plan.WorkspaceIDs = append(plan.WorkspaceIDs, row.ID)
	}
	if input.PageIDs != nil {
		given, err := connectionKeptToPages(event.App, user.Id, "", input.PageIDs)
		if err != nil {
			return request, mcpDevicePlan{}, personAsk{}, true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeMCPDeviceConnectionFailed,
				"Couldn't read the pages an agent would reach.", err)
		}
		plan.WorkspaceIDs, plan.PageIDs = given.WorkspaceIDs, given.PageIDs
	}
	return request, plan, mcpDeviceAsk(event.Request.Context(), event.App, request, plan), false, nil
}

// findMCPDeviceConnectionOnScreen shows the request with the code typed.
func findMCPDeviceConnectionOnScreen(event *core.RequestEvent) error {
	request, plan, ask, handled, err := mcpDeviceConnectionOnScreen(event, &mcpDeviceConnectionScreenInput{})
	if handled {
		return err
	}
	// The question's head is the confirm's title; where it asked from leads its body.
	lines := strings.SplitN(ask.Question, "\n", 2)
	effect := ask.Effect
	if len(lines) == 2 {
		effect = lines[1] + " " + effect
	}
	view := mcpDeviceConnectionScreenView{Name: request.ClientName, Account: mcpDeviceAccountName(event.App, plan.OwnerID),
		From: request.RequestIP, AskedAt: request.CreatedAt, ExpiresAt: request.ExpiresAt, Question: lines[0], Effect: effect}
	// dropped read: words only; unread, the confirm says the whole reach, the wider side
	view.GuestOnly, _ = agentConnectGuestOnly(event.App, plan.OwnerID, plan.WorkspaceIDs)
	if clientAddressHidden(request.RequestIP) {
		view.FromHidden = true
	} else if request.RequestIP != "" {
		view.FromCountry = deviceCountry(request.RequestIP)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, view)
}

// decideMCPDeviceConnectionOnScreen keeps the person's answer to it.
func decideMCPDeviceConnectionOnScreen(event *core.RequestEvent) error {
	input := mcpDeviceConnectionScreenInput{}
	request, plan, _, handled, err := mcpDeviceConnectionOnScreen(event, &input)
	if handled {
		return err
	}
	if input.Allow {
		if err := checkMCPDevicePlan(event.App, request, plan); err != nil {
			return mcpDeviceScreenRefusal(event, err)
		}
	}
	by, err := letInByOf(event)
	if err == nil {
		err = event.App.RunInTransaction(func(txApp core.App) error {
			if err := decideMCPDeviceConnection(txApp, request, input.Allow, plan, "", "screen"); err != nil || !input.Allow {
				return err
			}
			return by.noteLogin(txApp, request.ID, plan.OwnerID)
		})
	}
	if errors.Is(err, errMCPDeviceConnectionMissing) {
		return mcpDeviceScreenRefused(event, http.StatusNotFound, mcpDeviceRefusedDecidedMeanwhile, "The request ran out or was decided meanwhile.")
	}
	if cause, said := mcpDeviceRefusalOf(err); cause != "" {
		// Allowing widens at once, checked again as it does (mcp_device_connection_widen.go).
		return mcpDeviceScreenRefused(event, http.StatusForbidden, cause, said)
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeMCPDeviceConnectionFailed, "Couldn't keep the answer.", err)
	}
	return event.NoContent(http.StatusNoContent)
}
