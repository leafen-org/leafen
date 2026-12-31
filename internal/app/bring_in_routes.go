package app

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// The calls by which someone brings in what a link or a file gives, sees how it
// goes, and undoes it. A person's own are theirs alone; what came in shut is
// also opened by whoever may change it (bring_in_held.go).

var (
	errBringInInvalid = errors.New("the import isn't one that can be begun so")
	errBringInState   = errors.New("the import isn't where this is done")
	errBringInTooMany = errors.New("too many servers were asked in a minute")
)

// bringInLinkRefused is something pasted that a link's window has no way for, by what it is.
type bringInLinkRefused struct {
	code, said string
}

func (refused bringInLinkRefused) Error() string { return refused.said }

func registerBringInRoutes(event *core.ServeEvent) {
	for _, route := range []struct {
		method, path string
		body         bool
		call         func(*core.RequestEvent, account.Identity) error
	}{
		{bringInCreateMethod, bringInCreatePath, true, createBringInRoute},
		{bringInListMethod, bringInListPath, false, listBringInsRoute},
		{bringInReadMethod, bringInReadPath, false, readBringInRoute},
		{bringInPlacesMethod, bringInPlacesPath, false, placesOfBringInRoute},
		{bringInStartMethod, bringInStartPath, true, startBringInRoute},
		{bringInAskAdministratorMethod, bringInAskAdministratorPath, true, askAdministratorRoute},
		{bringInHeldMethod, bringInHeldPath, false, heldOfBringInRoute},
		{bringInHeldOpenMethod, bringInHeldOpenPath, true, turnHeldRoute(true)},
		{bringInHeldCloseMethod, bringInHeldClosePath, true, turnHeldRoute(false)},
		{bringInUndoMethod, bringInUndoPath, true, undoBringInRoute},
		{bringInStopMethod, bringInStopPath, false, stopBringInRoute},
	} {
		given := event.Router.Route(route.method, apiRoot+route.path, bringInRoute(route.method+" "+route.path, route.call))
		if route.body {
			given.Bind(requestBodyLimit(bringInMaxBodyBytes))
		}
	}
	startBringIns(event)
}

const (
	// bringInHostsAMinute is how many servers a person has this one ask in a minute: a link is pasted by hand.
	bringInHostsAMinute = 5
	bringInUnderWayMost = 20
)

var bringInHosts = &bringInHostsAsked{asked: map[string]map[string]time.Time{}}

// bringInHostsAsked counts the servers each person had asked in the last minute, one asked again counting once.
type bringInHostsAsked struct {
	mu    sync.Mutex
	asked map[string]map[string]time.Time
}

func (hosts *bringInHostsAsked) admit(userID, host string, now time.Time) bool {
	hosts.mu.Lock()
	defer hosts.mu.Unlock()
	for person, asked := range hosts.asked {
		for each, at := range asked {
			if now.Sub(at) >= time.Minute {
				delete(asked, each)
			}
		}
		if len(asked) == 0 {
			delete(hosts.asked, person)
		}
	}
	asked := hosts.asked[userID]
	if asked == nil {
		asked = map[string]time.Time{}
	}
	if _, again := asked[host]; !again && len(asked) >= bringInHostsAMinute {
		return false
	}
	asked[host] = now
	hosts.asked[userID] = asked
	return true
}

// bringInRoute is a call about bringing in, for a person logged in.
func bringInRoute(stage string, call func(event *core.RequestEvent, by account.Identity) error) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		by, ok := accountIdentity(event)
		if !ok {
			return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		}
		event.Response.Header().Set("Cache-Control", "private, no-store")
		if err := call(event, by); err != nil {
			return bringInError(event, err, stage)
		}
		return nil
	}
}

func createBringInRoute(event *core.RequestEvent, by account.Identity) error {
	input := bringInCreateRequest{}
	if err := event.BindBody(&input); err != nil {
		return bodyRefusal(errBringInInvalid, "import", err)
	}
	source, origin, err := bringInFromInput(event.App, by, input)
	if err != nil {
		return err
	}
	// The server asks the link's own server what it gives, by every letter of
	// it: an agent that read what came from outside is asked for first, as a
	// link may be what that says to bring in, or carry what is here away. One
	// of the reviewed list, a file sent here and this server's own ask no one.
	if held, err := heldBeforeOutside(event, bringInGoesTo(source)...); held {
		return err
	}
	if err := askSharedListAgain(event.App); err != nil {
		return err
	}
	host := bringInHostOf(event.App)
	sealed, err := host.sealed(source)
	if err != nil {
		return err
	}
	bring := storedBringIn{ID: security.RandomString(15), Owner: by.UserID, FromOrigin: origin, LinkCipher: sealed, State: bringInReading}
	err = event.App.RunInTransaction(func(txApp core.App) error {
		var under int
		if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_bring_ins}} WHERE [[owner]]={:owner} AND [[state]] IN ('reading','running')`).
			Bind(dbx.Params{"owner": by.UserID}).Row(&under); err != nil {
			return err
		}
		if under >= bringInUnderWayMost {
			return errBringInTooMany
		}
		now := time.Now().UnixMilli()
		if _, err := txApp.DB().Insert(bringInsTable, dbx.Params{"id": bring.ID, "owner": bring.Owner, "from_origin": origin, "link_cipher": sealed,
			"state": bring.State, "file_key": bring.ID + bringin.Extension, "created": now, "updated": now}).Execute(); err != nil {
			return err
		}
		return queueBringIn(txApp, bring)
	})
	if err != nil {
		return err
	}
	return answerBringIn(event, by, bring.ID, http.StatusAccepted)
}

// bringInGoesTo is the address outside that reading what someone gave asks.
func bringInGoesTo(source bringInSource) []outsideGoing {
	address := firstNonempty(source.Page, source.File)
	if source.Token != "" && source.Origin != "" {
		address = source.Origin + "/take/" + source.Token
	}
	if address == "" || source.Listed {
		return nil
	}
	return []outsideGoing{outsideGoingTo(outsideWeb, outsideSaysBrings, addressAsAsked(address))}
}

// bringInFromInput is where what a person gave leads, and the origin of it the windows name.
func bringInFromInput(app core.App, by account.Identity, input bringInCreateRequest) (bringInSource, string, error) {
	given := 0
	for _, each := range []string{input.Link, input.UploadID, input.Listed} {
		if strings.TrimSpace(each) != "" {
			given++
		}
	}
	if given != 1 {
		return bringInSource{}, "", refuse(errBringInInvalid, "give one of link, uploadId and listed")
	}
	if utf8.RuneCountInString(input.Link) > bringInLinkRunes {
		return bringInSource{}, "", refuse(errBringInInvalid, "link is at most %d characters", bringInLinkRunes)
	}
	if input.UploadID != "" {
		if _, err := bringInUpload(app, by.UserID, input.UploadID); err != nil {
			if errors.Is(err, errBringInFileLost) {
				return bringInSource{}, "", refuse(errBringInInvalid, "uploadId is an upload of yours with all its parts sent, and not ended in a file")
			}
			return bringInSource{}, "", err
		}
		return bringInSource{Upload: input.UploadID}, "", nil
	}
	// A file of the list is the one it signed, or isn't brought in: that is what the person was shown.
	// Its address is never a link, whose Leafen would say anew what it gives (sharedListEntryProblem).
	listed, seen := input.Listed != "", ""
	if listed {
		address, digest, _, err := listedShare(app, input.Listed)
		if err != nil {
			return bringInSource{}, "", err
		}
		input.Link, seen = address, digest
	}
	own := serverOwnAddresses(app)
	link := readBringInLink(input.Link, func(origin string) bool { return own[addressKey(origin)] })
	source := bringInSource{Origin: link.Origin, Listed: listed, Seen: seen}
	switch link.Kind {
	case bringInLinkHere:
		return bringInSource{Token: link.Token}, link.Origin, nil
	case bringInLinkTake:
		source.Token = link.Token
	case bringInLinkPublished:
		source.Page = link.Address
	case bringInLinkFile:
		source.File = link.Address
	case bringInLinkPage:
		return source, "", bringInLinkRefused{errorCodeBringInHere, "That page is on this server already: open it."}
	case bringInLinkApp:
		return source, "", bringInLinkRefused{errorCodeBringInApp, "That is an app on GitHub: an administrator installs it under Server admin › Apps."}
	case bringInLinkTool:
		return source, "", bringInLinkRefused{errorCodeBringInOtherTool, "That link isn't Leafen's. Settings › Import moves what other tools keep."}
	case bringInLinkPlain:
		return source, "", bringInLinkRefused{errorCodeBringInNotSecure, "A file is downloaded from an https address only."}
	default:
		return source, "", bringInLinkRefused{errorCodeBringInNoLink, "Paste a link shared from Leafen. It has /take/ in it."}
	}
	at, err := url.Parse(link.Origin)
	if err != nil {
		return source, "", err
	}
	if !bringInHosts.admit(by.UserID, at.Hostname(), time.Now()) {
		return source, "", errBringInTooMany
	}
	return source, link.Origin, nil
}

func listBringInsRoute(event *core.RequestEvent, by account.Identity) error {
	ids, err := listBringIns(event.App, by.UserID)
	if err != nil {
		return err
	}
	host, language, answers := bringInHostOf(event.App), requestTextLanguageIn(event.App, event.Request), []bringIn{}
	for _, id := range ids {
		bring, parts, err := loadBringIn(event.App, id)
		if err != nil {
			return err
		}
		answer, err := host.answers(event.Request.Context(), by, bring, parts, language, false)
		if err != nil {
			return err
		}
		answers = append(answers, answer)
	}
	return event.JSON(http.StatusOK, bringInListResponse{BringIns: answers})
}

func readBringInRoute(event *core.RequestEvent, by account.Identity) error {
	// What it waits for may have come since its job last looked: an app has no moment of its own that tells.
	bring, parts, err := ownBringIn(event.App, by, event.Request.PathValue("bringInId"))
	if err != nil {
		return err
	}
	if bring.State == bringInWaiting {
		if came, err := bringInHostOf(event.App).came(event.Request.Context(), by, parts); err != nil {
			return err
		} else if came {
			bringInsGoOn(event.App)
		}
	}
	return answerBringIn(event, by, event.Request.PathValue("bringInId"), http.StatusOK)
}

func answerBringIn(event *core.RequestEvent, by account.Identity, id string, status int) error {
	bring, parts, err := ownBringIn(event.App, by, id)
	if err != nil {
		return err
	}
	answer, err := bringInHostOf(event.App).answers(event.Request.Context(), by, bring, parts, requestTextLanguageIn(event.App, event.Request), true)
	if err != nil {
		return err
	}
	return event.JSON(status, answer)
}

// ownBringIn is one of a person's own: another's is none.
func ownBringIn(app core.App, by account.Identity, id string) (storedBringIn, []storedBringInPart, error) {
	bring, parts, err := anyBringIn(app, id)
	if err == nil && bring.Owner != by.UserID {
		return storedBringIn{}, nil, errBringInNotFound
	}
	return bring, parts, err
}

func placesOfBringInRoute(event *core.RequestEvent, by account.Identity) error {
	bring, _, err := ownBringIn(event.App, by, event.Request.PathValue("bringInId"))
	if err != nil {
		return err
	}
	about, err := readKept[bringin.About](bring.AboutJSON)
	if err != nil {
		return err
	}
	query := event.Request.URL.Query()
	at := slices.IndexFunc(about.Parts, func(part bringin.Part) bool { return strconv.Itoa(part.N) == query.Get("part") })
	if at < 0 {
		return refuse(errBringInInvalid, "part is the n of one of this import's parts")
	}
	words := strings.TrimSpace(query.Get("words"))
	if utf8.RuneCountInString(words) > bringInPlaceWordsRunes {
		return refuse(errBringInInvalid, "words is at most %d characters", bringInPlaceWordsRunes)
	}
	places := []bringin.Place{}
	if kind := bringInKindOf(about.Parts[at].Kind); kind.On && kind.Placed {
		found, err := kind.Service.Places(event.Request.Context(), by, about.Parts[at].Kind, words)
		if err != nil {
			return err
		}
		places = append(places, found[:min(len(found), bringInPlaceWindow)]...)
	}
	return event.JSON(http.StatusOK, bringInPlacesResponse{Places: places})
}

func startBringInRoute(event *core.RequestEvent, by account.Identity) error {
	input := bringInStartRequest{}
	if err := event.BindBody(&input); err != nil {
		return bodyRefusal(errBringInInvalid, "import's start", err)
	}
	bring, parts, err := ownBringIn(event.App, by, event.Request.PathValue("bringInId"))
	if err != nil {
		return err
	}
	if answered, err := startBringIn(event, by, bring, parts, input); answered || err != nil {
		return err
	}
	return answerBringIn(event, by, bring.ID, http.StatusOK)
}

// startBringIn has the parts a person chose come in: the first time, or again
// those that didn't.
func startBringIn(event *core.RequestEvent, by account.Identity, bring storedBringIn, parts []storedBringInPart, input bringInStartRequest) (answered bool, err error) {
	if bring.State != bringInAsking && bring.State != bringInFailed && bring.State != bringInDone || bring.AboutJSON == "" {
		return false, errBringInState
	}
	about, err := readKept[bringin.About](bring.AboutJSON)
	if err != nil {
		return false, err
	}
	people := map[string]string{}
	for role, userID := range input.People {
		if userID == "" {
			continue
		}
		if !slices.ContainsFunc(about.Roles, func(each bringin.Role) bool { return each.ID == role }) {
			return false, refuse(errBringInInvalid, "people are accounts by the id of a role this import has, not %.40q", role)
		}
		people[role] = userID
	}
	chosen := map[int]bringInStartPart{}
	for _, choice := range input.Parts {
		said, found := aboutPart(about, choice.N)
		if _, twice := chosen[choice.N]; twice || !found {
			return false, refuse(errBringInInvalid, "parts name this import's parts by their n, each once")
		}
		if bring.State != bringInAsking && slices.ContainsFunc(parts, func(part storedBringInPart) bool {
			return part.N == choice.N && part.State != bringInPartLeft && part.State != bringInPartChosen
		}) {
			return false, refuse(errBringInState, "part %d is in already", choice.N)
		}
		kind := bringInKindOf(said.Kind)
		if !kind.Known || !kind.reads(said.Version) {
			return false, refuse(errBringInInvalid, "this server's Leafen doesn't have the kind of part %d", choice.N)
		}
		if kind.Placed && kind.On && strings.TrimSpace(choice.Place) == "" {
			places, err := kind.Service.Places(event.Request.Context(), by, said.Kind, "")
			if err != nil {
				return false, err
			}
			if len(places) == 0 {
				return false, refuse(errBringInInvalid, "say where part %d goes: there is no place it would go by itself", choice.N)
			}
			choice.Place = places[0].ID
		}
		for _, id := range choice.Take {
			if !slices.ContainsFunc(said.Holds.Risky, func(file bringin.RiskyFile) bool { return file.ID == id }) {
				return false, refuse(errBringInInvalid, "take names risky files of the part by their id")
			}
		}
		chosen[choice.N] = choice
	}
	if len(chosen) == 0 {
		return false, refuse(errBringInInvalid, "choose at least one part")
	}
	given, err := keptJSON(people)
	if err != nil {
		return false, err
	}
	if err := sayBringInTakes(event, by, bring, about, chosen, people); err != nil {
		return false, err
	}
	if answered, err := askBeforeActing(event); answered || err != nil {
		return answered, err
	}
	return false, event.App.RunInTransaction(func(txApp core.App) error {
		changed := dbx.Params{"state": bringInRunning, "failure_json": "", "before_json": "", "ended": 0}
		if bring.State == bringInAsking || len(people) > 0 {
			changed["people_json"] = given
		}
		moved, err := moveBringIn(txApp, bring, changed)
		if err != nil {
			return err
		}
		if !moved {
			return errBringInState
		}
		if bring.State == bringInAsking {
			// What was chosen among what its link gave before is chosen anew.
			if _, err := txApp.DB().Delete(bringInPartsTable, dbx.HashExp{"bring_in": bring.ID}).Execute(); err != nil {
				return err
			}
			parts = nil
		}
		for _, said := range about.Parts {
			choice, take := chosen[said.N]
			known := slices.ContainsFunc(parts, func(part storedBringInPart) bool { return part.N == said.N })
			if known && !take {
				continue
			}
			line := dbx.Params{"state": bringInPartLeft}
			if take {
				taken, err := keptJSON(append([]string{}, choice.Take...))
				if err != nil {
					return err
				}
				line = dbx.Params{"state": bringInPartChosen, "place": strings.TrimSpace(choice.Place), "take_json": taken, "failure_json": "", "waits_json": "",
					"turn_state": "", "brought_json": "", "done": 0, "total": 0}
			}
			if known {
				_, err = txApp.DB().Update(bringInPartsTable, line, dbx.HashExp{"bring_in": bring.ID, "n": said.N, "state": []any{bringInPartLeft, bringInPartChosen}}).Execute()
			} else {
				line["bring_in"], line["n"], line["kind"], line["version"] = bring.ID, said.N, said.Kind, said.Version
				_, err = txApp.DB().Insert(bringInPartsTable, line).Execute()
			}
			if err != nil {
				return err
			}
		}
		return queueBringIn(txApp, bring)
	})
}

// undoBringInRoute puts away all that came in, for its person.
func undoBringInRoute(event *core.RequestEvent, by account.Identity) error {
	bring, parts, err := ownBringIn(event.App, by, event.Request.PathValue("bringInId"))
	if err != nil {
		return err
	}
	if bring.State != bringInDone || !slices.ContainsFunc(parts, func(part storedBringInPart) bool { return part.State == bringInPartIn }) {
		return errBringInState
	}
	if answered, err := askBeforeActing(event); answered || err != nil {
		return err
	}
	err = event.App.RunInTransaction(func(txApp core.App) error {
		moved, err := moveBringIn(txApp, bring, dbx.Params{"state": bringInUndoing})
		if err != nil {
			return err
		}
		if !moved {
			return errBringInState
		}
		// One its service kept the last time is asked of again.
		if _, err := txApp.DB().Update(bringInPartsTable, dbx.Params{"failure_json": "", "turn_state": ""}, dbx.HashExp{"bring_in": bring.ID, "state": bringInPartIn}).Execute(); err != nil {
			return err
		}
		return queueBringIn(txApp, bring)
	})
	if err != nil {
		return err
	}
	return answerBringIn(event, by, bring.ID, http.StatusAccepted)
}

// stopBringInRoute gives one up: what was made of it is put away, and one of
// which nothing was is gone.
func stopBringInRoute(event *core.RequestEvent, by account.Identity) error {
	bring, parts, err := ownBringIn(event.App, by, event.Request.PathValue("bringInId"))
	if err != nil {
		return err
	}
	host := bringInHostOf(event.App)
	switch bring.State {
	case bringInRunning, bringInWaiting:
		moved, err := moveBringIn(event.App, bring, dbx.Params{"state": bringInCanceled})
		if err != nil {
			return err
		}
		if !moved {
			return errBringInState
		}
		bringInsGoOn(event.App)
	case bringInReading, bringInAsking, bringInFailed:
		if slices.ContainsFunc(parts, func(part storedBringInPart) bool {
			return part.State == bringInPartIn || part.State == bringInPartRunning
		}) {
			return errBringInState
		}
		if _, err := event.App.DB().Delete(bringInsTable, dbx.HashExp{"id": bring.ID, "state": bring.State}).Execute(); err != nil {
			return err
		}
		host.forget(bring.ID)
		host.drop(bring)
	default:
		return errBringInState
	}
	return event.NoContent(http.StatusNoContent)
}

func heldOfBringInRoute(event *core.RequestEvent, by account.Identity) error {
	return answerHeld(event, by, event.Request.PathValue("bringInId"), false)
}

// answerHeld tells what of it is held, as far as they may see. Whoever sees
// none of another's isn't told there is one, but for who turned some of it: an
// administrator turns off what was revoked on pages they can't read.
func answerHeld(event *core.RequestEvent, by account.Identity, id string, turned bool) error {
	bring, parts, err := anyBringIn(event.App, id)
	if err != nil {
		return err
	}
	held, err := bringInHostOf(event.App).held(event.Request.Context(), by, bring, parts)
	if err != nil {
		return err
	}
	if len(held) == 0 && bring.Owner != by.UserID && !turned {
		return errBringInNotFound
	}
	return event.JSON(http.StatusOK, bringInHeldResponse{Held: held})
}

func turnHeldRoute(open bool) func(event *core.RequestEvent, by account.Identity) error {
	return func(event *core.RequestEvent, by account.Identity) error {
		input := bringInHeldChosen{}
		if err := event.BindBody(&input); err != nil {
			return bodyRefusal(errBringInInvalid, "ids of what is held", err)
		}
		bring, parts, err := anyBringIn(event.App, event.Request.PathValue("bringInId"))
		if err != nil {
			return err
		}
		if len(input.IDs) == 0 {
			return refuse(errBringInInvalid, "ids names at least one of what is held")
		}
		host := bringInHostOf(event.App)
		chosen, err := host.chosenHeld(parts, input.IDs)
		if err != nil {
			return err
		}
		if open {
			if err := sayBroughtOpens(event, by, bring, parts, input.IDs); err != nil {
				return err
			}
			if answered, err := askBeforeActing(event); answered || err != nil {
				return err
			}
		}
		if err := turnsHeld(event.Request.Context(), by, bring, chosen, open); err != nil {
			return err
		}
		return answerHeld(event, by, bring.ID, true)
	}
}

// askAdministratorRoute tells the administrators what a part of theirs waits for.
func askAdministratorRoute(event *core.RequestEvent, by account.Identity) error {
	bring, parts, err := ownBringIn(event.App, by, event.Request.PathValue("bringInId"))
	if err != nil {
		return err
	}
	if err := askBringInAdministrator(event.Request.Context(), event.App, by, bring, parts); err != nil {
		return err
	}
	return answerBringIn(event, by, bring.ID, http.StatusAccepted)
}

// bringInError answers why a call about bringing in did nothing.
func bringInError(event *core.RequestEvent, err error, stage string) error {
	var refused bringInLinkRefused
	var refusal *bringin.Refusal
	switch {
	case errors.As(err, &refused):
		return apiError(event, http.StatusUnprocessableEntity, refused.code, refused.said)
	case errors.As(err, &refusal):
		return apiError(event, http.StatusForbidden, refusal.Code, refusal.Why.In(requestTextLanguageIn(event.App, event.Request)))
	case errors.Is(err, errBringInNotFound):
		return apiError(event, http.StatusNotFound, errorCodeBringInNotFound, "Import not found.")
	case errors.Is(err, errSharedListNotFound):
		return sharedListMissing(event)
	case errors.Is(err, errBringInState):
		return apiError(event, http.StatusConflict, errorCodeBringInState, refusalMessage("This import isn't at the point where that is done.", refusalReason(err)))
	case errors.Is(err, errBringInTooMany):
		event.Response.Header().Set("Retry-After", "60")
		return apiError(event, http.StatusTooManyRequests, errorCodeBringInTooMany, "Too many imports in a minute. Wait a little and try again.")
	case errors.Is(err, errBringInInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeBringInInvalid, refusalMessage("Check what to import.", refusalReason(err)))
	}
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeBringInFailed, "Couldn't go on with the import.", "bring_in", stage, errorCodeBringInFailed, err)
}
