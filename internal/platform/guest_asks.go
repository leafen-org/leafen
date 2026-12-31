package platform

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/nothingdone"
)

// A member who wanted to make a guest link in an app that takes no guests
// asks the server's administrators to let it, on the app's own page. One
// request waits for an app at a time: whoever else asks meanwhile joins it,
// and the administrators have the one notice of it in their inbox, where
// they allow it or say no at once. Everyone who asked hears the answer, one
// given anywhere else — in Server admin › Apps, on the app's page, in an
// install's review — among them. A request goes with its app as it is
// removed, and waits on while the server blocks every app's guest links:
// nothing is asked nor allowed then. A request to let an app run another
// app's actions goes the same way (app_asks.go), and so do one to use the app
// itself (use_asks.go) and one for a part of its manifest the administrator
// hasn't opened (explain.go): each says what it is about, and one for guests
// says nothing.

const (
	guestsAskAllowed  = "allowed"
	guestsAskDeclined = "declined"
	// guestAsksKept is how long an answered request is kept, for its
	// notice to say how it was answered.
	guestAsksKept = 90 * 24 * time.Hour
	// declinedHolds is how long someone who was told no asks for the same no
	// more; the administrator may let it whenever they like.
	declinedHolds = 30 * 24 * time.Hour
	// maxGuestAsksRead is how many requests one reading of them names.
	maxGuestAsksRead = 100
)

// askedFor says whether a person's request for an app waits: about its
// guests, "", or about another app it calls.
func (service *Service) askedFor(ctx context.Context, appID, about, userID string) bool {
	asked := false
	// dropped read: unread, they may ask again, which joins the request that waits
	_ = service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM guest_asks JOIN guest_ask_people ON ask_id = id
		WHERE app_id = ? AND about = ? AND answer = '' AND user_id = ?)`, appID, about, userID).Scan(&asked)
	return asked
}

// declinedLately says whether an administrator said no lately to a request a person was in.
func (service *Service) declinedLately(ctx context.Context, appID, about, userID string) bool {
	declined := false
	// dropped read: unread, they may ask, which at most tells the administrators once more
	_ = service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM guest_asks JOIN guest_ask_people ON ask_id = id
		WHERE app_id = ? AND about = ? AND answer = ? AND answered_at > ? AND user_id = ?)`,
		appID, about, guestsAskDeclined, stamp(appNow().Add(-declinedHolds)), userID).Scan(&declined)
	return declined
}

// mayAsk is what someone who isn't an administrator may do of what a request is
// about: "ask" the administrators, "asked" already, or "declined" lately.
func (service *Service) mayAsk(ctx context.Context, app *installed, about, userID string) string {
	switch {
	case service.askedFor(ctx, app.manifest.ID, about, userID):
		return "asked"
	case service.declinedLately(ctx, app.manifest.ID, about, userID):
		return "declined"
	}
	return "ask"
}

var errAskDeclined = errors.New("an administrator said no to this lately")

// sendAsk has a person ask, and answers them.
func (service *Service) sendAsk(response http.ResponseWriter, request *http.Request, app *installed, about, userID string) {
	switch err := service.joinAsk(request.Context(), app, about, userID); {
	case errors.Is(err, errAskDeclined):
		refuse(response, http.StatusConflict, "ask_declined", "An administrator said no to this lately.")
	case err != nil:
		refuse(response, http.StatusInternalServerError, "ask_failed", "The request wasn't sent.")
	default:
		answer(response, map[string]any{"ok": true, "asked": true})
	}
}

// askForGuests asks the administrators to let an app take guests: POST
// /a/<slug>/_/guests/ask, a person's own press on the app's page.
func (service *Service) askForGuests(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	switch {
	case !pressed(identity):
		refuse(response, http.StatusForbidden, "sign_in_needed", "Only a person, on the app's own page, asks for invite links: a key doesn't.")
		return
	case app.manifest.Guests == nil:
		refuse(response, http.StatusNotFound, "app_not_found", "The app takes no guests.")
		return
	case service.guestsBlocked(ctx):
		refuse(response, http.StatusForbidden, guestsBlockedCode, guestsBlockedSaid)
		return
	case service.guestsOn(ctx, app):
		answer(response, map[string]any{"ok": true, "on": true})
		return
	}
	service.sendAsk(response, request, app, "", identity.UserID)
}

// joinAsk puts a person among those who wait for an app's guests, or for
// another app it calls (about), and tells the administrators where they are
// the first. A request they couldn't be told of isn't kept: no one would answer
// it. Someone told no to the same lately joins none (errAskDeclined).
func (service *Service) joinAsk(ctx context.Context, app *installed, about, userID string) error {
	service.guestAsks.Lock()
	defer service.guestAsks.Unlock()
	if service.declinedLately(ctx, app.manifest.ID, about, userID) {
		return errAskDeclined
	}
	db, now := service.records(), stamp(appNow())
	id := ""
	err := db.QueryRowContext(ctx, `SELECT id FROM guest_asks WHERE app_id = ? AND about = ? AND answer = ''`, app.manifest.ID, about).Scan(&id)
	first := errors.Is(err, sql.ErrNoRows)
	if first {
		id = hookID()
		_, err = db.ExecContext(ctx, `INSERT INTO guest_asks (id, app_id, about, asked_at) VALUES (?, ?, ?, ?)`, id, app.manifest.ID, about, now)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `INSERT INTO guest_ask_people (ask_id, user_id, asked_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, id, userID, now)
	}
	if err == nil && first {
		if service.checks.TellAdministrators == nil {
			err = errors.New("the administrators can't be told")
		} else {
			notice := account.AppNotice{Kind: account.AppGuestsAsked, Key: id, Actor: userID, Names: app.manifest.Name, Target: adminPage(app.manifest.Slug)}
			door, ofDoor := strings.CutPrefix(about, aboutDoor)
			switch {
			case about == "":
			case about == askToUse:
				notice.Kind = account.AppUseAsked
			case ofDoor:
				notice.Kind, notice.Other = account.AppDoorAsked, app.doorNames(door)
				why, _ := service.whyShut(ctx, app, door)
				if at := setAt(door, why); at != "" {
					notice.Target = at
				}
			default:
				notice.Kind, notice.Other = account.AppLinkAsked, service.otherNames(about)
			}
			err = service.checks.TellAdministrators(ctx, notice)
		}
		if err != nil {
			_, _ = db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM guest_asks WHERE id = ?`, id)
		}
	}
	return err
}

// answerAsks answers the request that waits for an app's guests, or for
// another app it calls (about), if one does, and tells those who asked and
// may still use the app.
func (service *Service) answerAsks(ctx context.Context, app *installed, about, said, by string) {
	service.guestAsks.Lock()
	defer service.guestAsks.Unlock()
	db, id := service.records(), ""
	if err := db.QueryRowContext(ctx, `UPDATE guest_asks SET answer = ?, answered_by = ?, answered_at = ? WHERE app_id = ? AND about = ? AND answer = '' RETURNING id`,
		said, by, stamp(appNow()), app.manifest.ID, about).Scan(&id); err != nil {
		return
	}
	// Changed by what answers a row, which the file doesn't note (records.go).
	nothingdone.Did(ctx)
	asked, err := service.askerIDs(ctx, id)
	if err != nil {
		return
	}
	told := []string{}
	for _, person := range asked {
		// Someone told no to using the app hears so though they may not use it.
		if may, err := service.reaches(ctx, app, person); (err == nil && may || about == askToUse && said == guestsAskDeclined) && person != by {
			told = append(told, person)
		}
	}
	if len(told) == 0 || service.checks.TellPeople == nil {
		return
	}
	notice := account.AppNotice{Kind: map[string]string{guestsAskAllowed: account.AppGuestsAllowed, guestsAskDeclined: account.AppGuestsDeclined}[said],
		Key: id, Actor: by, Names: app.manifest.Name, Target: Prefix + app.manifest.Slug + "/"}
	door, ofDoor := strings.CutPrefix(about, aboutDoor)
	switch {
	case about == "":
	case about == askToUse:
		notice.Kind = map[string]string{guestsAskAllowed: account.AppUseAllowed, guestsAskDeclined: account.AppUseDeclined}[said]
		if said == guestsAskDeclined {
			// Not its name, which they weren't told: the address they asked at.
			notice.Names = map[string]string{"en": Prefix + app.manifest.Slug + "/"}
		}
	case ofDoor:
		notice.Kind, notice.Other = map[string]string{guestsAskAllowed: account.AppDoorAllowed, guestsAskDeclined: account.AppDoorDeclined}[said], app.doorNames(door)
	default:
		notice.Kind = map[string]string{guestsAskAllowed: account.AppLinkAllowed, guestsAskDeclined: account.AppLinkDeclined}[said]
		notice.Other = service.otherNames(about)
	}
	// dropped write: a notice only; the app's page says how it stands as they ask again
	_ = service.checks.TellPeople(ctx, told, notice)
}

// guestAskView is a request for an app's guests as its notice shows it.
type guestAskView struct {
	ID string `json:"id"`
	// Answer is "" while it waits, "allowed" or "declined" once answered, by
	// whom and when.
	Answer         string `json:"answer"`
	AnsweredBy     string `json:"answeredBy,omitempty"`
	AnsweredByName string `json:"answeredByName,omitempty"`
	AnsweredAt     string `json:"answeredAt,omitempty"`
	// Blocked says the server blocks every app's guest links: allowing it
	// waits until it doesn't.
	Blocked bool `json:"blocked,omitempty"`
	// Manage says allowing it takes more than a word here — the other app
	// isn't installed, isn't open to them or is stopped, or what it would run
	// can't be undone —: the administrator does it in Server admin › Apps.
	Manage bool `json:"manage,omitempty"`
	// At is where else in Server admin it is settled, where it is (setAt).
	At string `json:"at,omitempty"`
	// Opens is what allowing it opens, told as an install's review tells it,
	// for a part of the app's manifest that is opened there.
	Opens []askedLine `json:"opens,omitempty"`
	// Sends is what the app could send then, and where to (sendsOnceOpen).
	Sends string `json:"sends,omitempty"`
	// People are those who asked to use the app, whom allowing it gives it to.
	People []chosenView `json:"people,omitempty"`
	// AsksAgain is how many people allowing it here asks again (asks_again.go).
	AsksAgain int `json:"asksAgain,omitempty"`
}

// guestAsksNamed are the requests named that are still there: one goes with
// its app as that is removed. What each opens is told in the language given.
func (service *Service) guestAsksNamed(ctx context.Context, ids []string, language string) ([]guestAskView, error) {
	asks, blocked := []guestAskView{}, service.guestsBlocked(ctx)
	answerers, again := map[string]string{}, service.countsAgain(ctx)
	for _, id := range ids {
		view, appID, about := guestAskView{ID: id}, "", ""
		err := service.records().QueryRowContext(ctx, `SELECT answer, answered_by, answered_at, app_id, about FROM guest_asks WHERE id = ?`, id).
			Scan(&view.Answer, &view.AnsweredBy, &view.AnsweredAt, &appID, &about)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		view.Blocked = blocked && view.Answer == "" && about == ""
		if about != "" && view.Answer == "" {
			app := service.appByID(appID)
			door, ofDoor := strings.CutPrefix(about, aboutDoor)
			switch {
			case ofDoor:
				// What it needed was set elsewhere meanwhile: it is answered.
				why, _ := service.whyShut(ctx, app, door)
				if app != nil && why == "" {
					service.answerAsks(context.WithoutCancel(ctx), app, about, guestsAskAllowed, "")
					view.Answer = guestsAskAllowed
				}
				if view.Manage = view.Answer == "" && !service.opensHere(app, door); view.Manage {
					if view.At = setAt(door, why); view.At == "" && app != nil {
						view.At = adminPage(app.manifest.Slug)
					}
				} else if view.Answer == "" {
					view.Opens = service.toldOfDoor(ctx, app.openedBy(door), door, language)
					view.Sends = service.sendsOnceOpen(ctx, app, door, language)
				}
			case about == askToUse:
				view.Manage = app == nil
			default:
				view.Manage = app == nil || !service.letsAny(ctx, app, about)
			}
		}
		if app := again.now.byID(appID); app != nil && view.Answer == "" && !view.Manage && !view.Blocked {
			switch door, ofDoor := strings.CutPrefix(about, aboutDoor); {
			case ofDoor:
				view.AsksAgain = again.byDoor(app, door)
			case about == "":
				view.AsksAgain = again.byGuests(app)
			case about != askToUse:
				view.AsksAgain = again.byLink(app, about)
			}
		}
		if about == askToUse {
			if view.People, err = service.askers(ctx, id); err != nil {
				return nil, err
			}
		}
		if view.AnsweredBy != "" {
			answerers[view.AnsweredBy] = ""
		}
		asks = append(asks, view)
	}
	if len(answerers) > 0 && service.checks.Accounts != nil {
		wanted := account.AccountsWanted{Most: account.MostAccounts}
		for id := range answerers {
			wanted.IDs = append(wanted.IDs, id)
		}
		// dropped read: the name only; unread, the notice says someone answered
		found, _ := service.checks.Accounts(ctx, wanted)
		for _, each := range found {
			answerers[each.UserID] = each.Name
		}
		for index := range asks {
			asks[index].AnsweredByName = answerers[asks[index].AnsweredBy]
		}
	}
	return asks, again.unread
}

// adminGuestAsks answers how the requests an administrator's notices are of
// stand: GET api/admin/guest-asks?ids=<id>,<id>.
func (service *Service) adminGuestAsks(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administrator(response, request)
	if !ok {
		return
	}
	ids := strings.Split(request.URL.Query().Get("ids"), ",")
	if len(ids) > maxGuestAsksRead {
		ids = ids[:maxGuestAsksRead]
	}
	asks, err := service.guestAsksNamed(request.Context(), ids, service.language(request.Context(), identity.UserID))
	if err != nil {
		refuse(response, http.StatusInternalServerError, "asks_unread", "The requests couldn't be read.")
		return
	}
	answer(response, map[string]any{"asks": asks})
}

// adminAnswerGuestAsk answers a request from its notice, the administrator's
// own press: POST api/admin/guest-asks/{id} {"allow": true} lets the app
// take guests, or gives it to the people named who asked to use it
// ({"allow": true, "people": ["…"]}). One answered meanwhile stands as it was
// answered.
func (service *Service) adminAnswerGuestAsk(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorPresses(response, request)
	if !ok {
		return
	}
	given := struct {
		Allow  *bool    `json:"allow"`
		People []string `json:"people"`
	}{}
	if err := readJSON(request, &given); err != nil || given.Allow == nil {
		refuse(response, http.StatusBadRequest, "answer_invalid", `An answer is {"allow": true} or {"allow": false}.`)
		return
	}
	ctx, id := request.Context(), request.PathValue("id")
	appID, about, answered := "", "", ""
	if err := service.records().QueryRowContext(ctx, `SELECT app_id, about, answer FROM guest_asks WHERE id = ?`, id).Scan(&appID, &about, &answered); err != nil {
		refuse(response, http.StatusNotFound, "ask_gone", "This isn't waiting any more.")
		return
	}
	app := service.appByID(appID)
	if app == nil || about == "" && app.manifest.Guests == nil && *given.Allow {
		refuse(response, http.StatusNotFound, "ask_gone", "The app is gone, or takes no guests now.")
		return
	}
	switch {
	case answered != "":
		nothingChanged(ctx)
	case !*given.Allow:
		service.notedDeclined(ctx, identity.UserID, app, about)
		service.answerAsks(context.WithoutCancel(ctx), app, about, guestsAskDeclined, identity.UserID)
	case about == askToUse:
		if err := service.giveAskers(ctx, app, id, given.People, identity.UserID); errors.Is(err, errAppGone) {
			refuse(response, http.StatusConflict, "ask_gone", "Name the people who asked, as the request shows them.")
			return
		} else if err != nil {
			refuse(response, http.StatusInternalServerError, "audience_failed", "Who may use the app wasn't kept.")
			return
		}
	case strings.HasPrefix(about, aboutDoor):
		// Opened, the request is answered with it (doorsAnswered), or waits for what is still to be given, and says where.
		door := strings.TrimPrefix(about, aboutDoor)
		if err := service.openAsked(ctx, app, door, identity.UserID); errors.Is(err, errAroundShut) {
			refuse(response, http.StatusConflict, "door_around_shut", "The part it is in is shut: open that in Server admin first.")
			return
		} else if err != nil {
			refuse(response, http.StatusInternalServerError, "door_unsaved", "It wasn't saved.")
			return
		}
	case about != "":
		if err := service.letLink(ctx, app, about, "", true, identity.UserID); err != nil {
			refuseLink(response, err)
			return
		}
		service.answerAsks(context.WithoutCancel(ctx), app, about, guestsAskAllowed, identity.UserID)
	case service.guestsBlocked(ctx):
		refuse(response, http.StatusForbidden, guestsBlockedCode, guestsBlockedSaid)
		return
	default:
		if err := service.letGuests(ctx, app, service.linksToo(ctx, app), identity.UserID); err != nil {
			refuse(response, http.StatusInternalServerError, "guests_unsaved", "It wasn't saved.")
			return
		}
	}
	asks, err := service.guestAsksNamed(ctx, []string{id}, service.language(ctx, identity.UserID))
	if err != nil || len(asks) == 0 {
		refuse(response, http.StatusInternalServerError, "asks_unread", "The request couldn't be read.")
		return
	}
	answer(response, map[string]any{"ok": true, "ask": asks[0]})
}

// openAsked opens the part of an app a request is for, or one of its public endpoints.
func (service *Service) openAsked(ctx context.Context, app *installed, door, by string) error {
	if _, one := app.whole.endpointCalled(door); !one {
		_, err := service.setDoor(ctx, app, door, true, by)
		return err
	}
	endpoint, lets := app.manifest.endpointCalled(door)
	switch {
	case !lets:
		return errAroundShut
	case !endpoint.Public:
		return nil
	}
	// One open already keeps the short address it has, and one shut lately has it back.
	service.endpointDoor.Lock()
	defer service.endpointDoor.Unlock()
	opened, short, err := service.endpointStanding(ctx, app.manifest.ID, endpoint.Key)
	if err == nil && !opened {
		short, err = service.shortBefore(ctx, app, endpoint.Key)
	}
	if err != nil {
		return err
	}
	return service.setEndpoint(ctx, app, endpoint, true, short, by)
}

// dropGuestAsker takes a person whose account goes out of the requests they
// made; one no one else waits for goes with them.
func (service *Service) dropGuestAsker(ctx context.Context, userID string) error {
	service.guestAsks.Lock()
	defer service.guestAsks.Unlock()
	_, err := service.records().ExecContext(ctx, `DELETE FROM guest_ask_people WHERE user_id = ?`, userID)
	if err == nil {
		_, err = service.records().ExecContext(ctx, `DELETE FROM guest_asks WHERE answer = '' AND NOT EXISTS (SELECT 1 FROM guest_ask_people WHERE ask_id = id)`)
	}
	return err
}
