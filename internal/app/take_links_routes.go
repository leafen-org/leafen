package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// The calls by which someone makes, sees and ends the links that let other
// Leafens take what they keep (take_links.go), and what each answers.

func registerTakeLinkRoutes(event *core.ServeEvent) {
	event.Router.Route(takeLinkOfferMethod, apiRoot+takeLinkOfferPath, offerTakeLinkRoute).Bind(requestBodyLimit(bringInMaxBodyBytes))
	event.Router.Route(takeLinkCreateMethod, apiRoot+takeLinkCreatePath, createTakeLinkRoute).Bind(requestBodyLimit(bringInMaxBodyBytes))
	event.Router.Route(takeLinkListMethod, apiRoot+takeLinkListPath, listTakeLinksRoute)
	event.Router.Route(takeLinkReadMethod, apiRoot+takeLinkReadPath, readTakeLinkRoute)
	event.Router.Route(takeLinkRenewMethod, apiRoot+takeLinkRenewPath, renewTakeLinkRoute).Bind(requestBodyLimit(bringInMaxBodyBytes))
	event.Router.Route(takeLinkEndMethod, apiRoot+takeLinkEndPath, endTakeLinkRoute)
	event.Router.Route(takeLinkFileMethod, apiRoot+takeLinkFilePath, downloadTakeLinkRoute)
	event.Router.Route(takeLinkSubmissionMethod, apiRoot+takeLinkSubmissionPath, submitTakeLinkRoute).Bind(requestBodyLimit(bringInMaxBodyBytes))
}

// answerBringInNotReady answers a route whose part isn't written yet.
func answerBringInNotReady(event *core.RequestEvent) error {
	return apiError(event, http.StatusNotImplemented, errorCodeBringInNotReady, "This isn’t ready yet.")
}

// takeLinkReach is who opens this server's links by the address they carry:
// "here" for this computer's own alone, "network" for its network's, a
// tailnet's among them, and "anywhere".
func takeLinkReach(origin string) takeReach {
	address, err := url.Parse(origin)
	if err != nil {
		return takeReachAnywhere
	}
	switch placeOfHost(hostName(address.Host)) {
	case placeThisComputer:
		return takeReachHere
	case placeNetwork:
		return takeReachNetwork
	}
	return takeReachAnywhere
}

func answerTakeLink(event *core.RequestEvent, link storedTakeLink) (takeLink, error) {
	// dropped read: how its things stand now, which each taking asks for itself; unread, the link is said as it was last kept
	standing, err := takeLinkStandingOf(event.Request.Context(), event.App, link)
	if err == nil {
		// Said to go with its site, it is kept so: no one may have taken by it yet (take_links_sites.go).
		var followed storedTakeLink
		if followed, err = followTakeLinkSite(event.App, link, standing); err == nil {
			link = followed
		}
	}
	if err != nil && !errors.Is(err, errTakeLinkGone) {
		event.App.Logger().Warn("how a take link stands wasn't read", "linkId", link.ID, "error", err)
	}
	answer := takeLink{ID: link.ID, State: link.State, Title: link.Title, Words: link.Words, ShapeOnly: link.ShapeOnly,
		Roles: []bringin.Role{}, Bytes: link.FileBytes, MadeAt: link.MadeAt, Follows: link.Follows}
	things, err := link.things()
	if err != nil {
		return answer, err
	}
	answer.Things = things
	answer.CanFollow = standing.Follows && !standing.Public
	language := requestTextLanguageIn(event.App, event.Request)
	roles, err := link.roles()
	if err != nil {
		return answer, err
	}
	answer.Roles = append(answer.Roles, roles...)
	if link.AboutJSON != "" {
		answer.About = &bringin.About{}
		if err := json.Unmarshal([]byte(link.AboutJSON), answer.About); err != nil {
			return answer, err
		}
	}
	if link.Failure != "" {
		said := takeLinkSaid{}
		if err := json.Unmarshal([]byte(link.Failure), &said); err != nil {
			return answer, err
		}
		answer.Failure = said.said(language)
	}
	if standing.Stopped != nil {
		answer.State, answer.Failure = takeLinkStopped, standing.Stopped.said(language)
	}
	origin, err := publicServerOrigin(event.Request)
	if err != nil {
		return answer, err
	}
	answer.Reach = takeLinkReach(origin)
	token, err := decryptAdministratorSetting(event.App, link.TokenSealed)
	// dropped read: the address for its maker to copy; where the server's key opens it no more the link goes on for
	// whoever has it, and its maker sees it, and turns it off, with none
	if err != nil {
		event.App.Logger().Warn("a take link's address isn't to be read any more", "linkId", link.ID, "error", err)
		return answer, nil
	}
	answer.Address = origin + "/take/" + token
	return answer, nil
}

func offerTakeLinkRoute(event *core.RequestEvent) error {
	by, ok := accountIdentity(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := takeLinkOfferRequest{}
	if err := event.BindBody(&input); err != nil {
		return takeLinkError(event, bodyRefusal(errTakeLinkInvalid, "things to share", err), "bind")
	}
	if err := takeThingsProblem(input.Things); err != nil {
		return takeLinkError(event, err, "offer")
	}
	standing, err := askTakeStanding(event.Request.Context(), by, input.Things)
	if err != nil {
		return takeLinkError(event, err, "offer")
	}
	offers, _, err := takeOffers(event.Request.Context(), by, input.Things, input.ShapeOnly, standing.Public)
	if err != nil {
		return takeLinkError(event, err, "offer")
	}
	follows, err := takeLinkFollowsAsked(standing, false)
	if err != nil {
		return takeLinkError(event, err, "offer")
	}
	origin, err := publicServerOrigin(event.Request)
	if err != nil {
		return takeLinkError(event, err, "origin")
	}
	return event.JSON(http.StatusOK, takeLinkOfferResponse{Offers: offers, Reach: takeLinkReach(origin), Follows: follows, CanFollow: standing.Follows && !standing.Public})
}

func createTakeLinkRoute(event *core.RequestEvent) error {
	by, ok := accountIdentity(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := takeLinkCreateRequest{}
	if err := event.BindBody(&input); err != nil {
		return takeLinkError(event, bodyRefusal(errTakeLinkInvalid, "link", err), "bind")
	}
	link, token, err := newTakeLink(event.Request.Context(), event.App, by, input)
	if err != nil {
		return takeLinkError(event, err, "create")
	}
	if err := sayTakeLinkGives(event, by, link); err != nil {
		return takeLinkError(event, err, "create")
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	err = keepTakeLink(event.App, link, token)
	return writeTakeLink(event, http.StatusAccepted, link, err, "create")
}

func listTakeLinksRoute(event *core.RequestEvent) error {
	by, ok := accountIdentity(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	query := event.Request.URL.Query()
	thing := bringin.Thing{Kind: strings.TrimSpace(query.Get("kind")), ID: strings.TrimSpace(query.Get("id"))}
	if (thing.Kind == "") != (thing.ID == "") {
		return takeLinkError(event, refuse(errTakeLinkInvalid, "kind and id name one thing together: give both, or neither for every link of yours"), "list")
	}
	links, err := listTakeLinks(event.App, by.UserID, thing)
	if err != nil {
		return takeLinkError(event, err, "list")
	}
	answers := make([]takeLink, 0, len(links))
	for _, link := range links {
		answer, err := answerTakeLink(event, link)
		if err != nil {
			return takeLinkError(event, err, "list-answer")
		}
		answers = append(answers, answer)
	}
	return event.JSON(http.StatusOK, takeLinkListResponse{Links: answers})
}

func readTakeLinkRoute(event *core.RequestEvent) error {
	by, ok := accountIdentity(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	link, err := loadTakeLink(event.App, by.UserID, event.Request.PathValue("linkId"))
	return writeTakeLink(event, http.StatusOK, link, err, "read")
}

func renewTakeLinkRoute(event *core.RequestEvent) error {
	by, ok := accountIdentity(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := takeLinkRenewRequest{}
	if err := event.BindBody(&input); err != nil {
		return takeLinkError(event, bodyRefusal(errTakeLinkInvalid, "making the link's file again", err), "bind")
	}
	renewed, err := takeLinkRenewed(event.Request.Context(), event.App, by, event.Request.PathValue("linkId"), input.Follow)
	if err != nil {
		return takeLinkError(event, err, "renew")
	}
	if err := sayTakeLinkGives(event, by, renewed); err != nil {
		return takeLinkError(event, err, "renew")
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	link, err := renewTakeLink(event.App, renewed)
	return writeTakeLink(event, http.StatusAccepted, link, err, "renew")
}

func endTakeLinkRoute(event *core.RequestEvent) error {
	by, ok := accountIdentity(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	if err := endTakeLink(event.App, by.UserID, event.Request.PathValue("linkId")); err != nil {
		return takeLinkError(event, err, "end")
	}
	return event.NoContent(http.StatusNoContent)
}

// downloadTakeLinkRoute gives a link's maker its file, to put anywhere else.
func downloadTakeLinkRoute(event *core.RequestEvent) error {
	by, ok := accountIdentity(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	link, err := loadTakeLink(event.App, by.UserID, event.Request.PathValue("linkId"))
	if err != nil {
		return takeLinkError(event, err, "file")
	}
	gift, err := takeLinkGiftOf(event.Request.Context(), event.App, link, takeAskOf(event.Request))
	if err != nil {
		return takeLinkError(event, err, "file")
	}
	event.Response.Header().Set("Cache-Control", "private, no-store")
	return serveTakeLinkFile(event, gift, false)
}

func writeTakeLink(event *core.RequestEvent, status int, link storedTakeLink, err error, stage string) error {
	if err != nil {
		return takeLinkError(event, err, stage)
	}
	answer, err := answerTakeLink(event, link)
	if err != nil {
		return takeLinkError(event, err, stage+"-answer")
	}
	return event.JSON(status, answer)
}

// takeLinkAskAgain is how many seconds to wait for a file that is being made.
const takeLinkAskAgain = 2

// takeLinkError answers why a call about a take link did nothing.
func takeLinkError(event *core.RequestEvent, err error, stage string) error {
	var refusal *bringin.Refusal
	var later takeLinkLater
	switch {
	case errors.As(err, &later):
		header := event.Response.Header()
		header.Set("Retry-After", strconv.Itoa(takeLinkAskAgain))
		header.Set(takeLinkAskedHeader, strconv.FormatInt(later.asked.UnixMilli(), 10))
		return apiError(event, http.StatusServiceUnavailable, errorCodeTakeLinkPacking, "The file is being made. Ask again in a moment.")
	case errors.Is(err, errTakeLinkChanged):
		return apiError(event, http.StatusPreconditionFailed, errorCodeTakeLinkChanged, "What the link gives changed since it was shown. Look at what it gives now.")
	case errors.Is(err, errTakeLinkUnpublished):
		return apiError(event, http.StatusConflict, errorCodeTakeLinkUnpublished,
			"This isn’t on the web any more, so more of it may go than the web showed. Look at what would go, and make the link’s file again with follow set to false.")
	case errors.As(err, &refusal):
		return apiError(event, http.StatusForbidden, refusal.Code, refusal.Why.In(requestTextLanguageIn(event.App, event.Request)))
	case errors.Is(err, errTakeLinkInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeTakeLinkInvalid, refusalMessage("Check what to share.", refusalReason(err)))
	case errors.Is(err, errBringInNotReady):
		return answerBringInNotReady(event)
	case errors.Is(err, errTakeLinkNotFound):
		return apiError(event, http.StatusNotFound, errorCodeTakeLinkNotFound, "No such link of yours.")
	case errors.Is(err, errTakeLinkGone):
		return apiError(event, http.StatusNotFound, errorCodeTakeLinkOff, "This can’t be taken any more. Ask who shared it.")
	case errors.Is(err, errTakeLinkBusy):
		event.Response.Header().Set("Retry-After", strconv.Itoa(takeLinkAskAgain))
		return apiError(event, http.StatusConflict, errorCodeTakeLinkPacking, "The file is being made.")
	}
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeTakeLinkFailed, "Couldn't read the link.", "take_link", stage, errorCodeTakeLinkFailed, err)
}
