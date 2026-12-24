package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
)

// Someone whose administrator didn't give them an app and who opens its
// address asks for it there, by a press of theirs: a request about using it
// (askToUse), which goes the way one for invite links does (guest_asks.go) —
// one waiting for each app, whoever else asks joining it, so the
// administrators have the one notice however many ask. Who asks is whom the
// server knows is signed in, never what the page says. The notice names
// everyone who asked, and an administrator who allows it there gives the app
// to those they saw: someone who joined since waits on in a request of its
// own. The answer tells the asker nothing of the app they didn't have: its name
// only once it is theirs.

// askToUse is what a request to use the app is about, where one about another
// app has that one's id: a word no app has for its id.
const askToUse = "use"

// refuseNotGiven refuses an app that isn't given to the person who opened its
// page, with what they may do of it: "ask" the administrators, "asked"
// already, or "declined" lately; nothing for a guest, whom an app is opened
// to with every other, and for a key.
func (service *Service) refuseNotGiven(response http.ResponseWriter, request *http.Request, app *installed, identity account.Identity) {
	body, ctx := refusalBody("not_given", notGivenSaid), request.Context()
	if pressed(identity) && !service.guest(ctx, identity.UserID) {
		body["may"] = service.mayAsk(ctx, app, askToUse, identity.UserID)
	}
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(response).Encode(body)
}

// askForUse asks the administrators for an app that isn't given to the person:
// POST /a/<slug>/_/use/ask, their own press on its page.
func (service *Service) askForUse(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.person(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	app, held := service.app(request.PathValue("slug"))
	switch {
	case !held:
		refuse(response, http.StatusNotFound, "app_not_found", "No app is installed here.")
		return
	case !pressed(identity):
		refuse(response, http.StatusForbidden, "sign_in_needed", "Only the person asks for an app, on its own page: a key doesn't.")
		return
	case service.mayUse(ctx, app, identity.UserID):
		answer(response, map[string]any{"ok": true, "given": true})
		return
	case service.guest(ctx, identity.UserID):
		refuse(response, http.StatusForbidden, "not_given", notGivenSaid)
		return
	}
	service.sendAsk(response, request, app, askToUse, identity.UserID)
}

// askers are the people in a request who have an account now and are no
// guest, the first to ask first.
func (service *Service) askers(ctx context.Context, askID string) ([]chosenView, error) {
	asked, err := service.askerIDs(ctx, askID)
	if err != nil {
		return nil, err
	}
	found, err := service.accountsNamed(ctx, asked)
	if err != nil {
		return nil, err
	}
	people := []chosenView{}
	for _, person := range asked {
		if who, there := found[person]; there && !who.Guest {
			people = append(people, chosenView{UserID: person, Name: who.Name, Email: who.Email})
		}
	}
	return people, nil
}

func (service *Service) askerIDs(ctx context.Context, askID string) ([]string, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT user_id FROM guest_ask_people WHERE ask_id = ? ORDER BY asked_at, user_id`, askID)
	if err != nil {
		return nil, err
	}
	asked := []string{}
	for rows.Next() {
		person := ""
		if err := rows.Scan(&person); err != nil {
			_ = rows.Close()
			return nil, err
		}
		asked = append(asked, person)
	}
	return asked, errors.Join(rows.Err(), rows.Close())
}

// giveAskers gives an app to the people of a request the administrator saw in
// its notice, beside those who have it, and answers the request. Whoever is in
// it but wasn't among those seen goes on waiting, in a request of their own.
func (service *Service) giveAskers(ctx context.Context, app *installed, askID string, seen []string, by string) error {
	people, err := service.askers(ctx, askID)
	if err != nil {
		return err
	}
	given, rest := []string{}, []string{}
	for _, person := range people {
		if slices.Contains(seen, person.UserID) {
			given = append(given, person.UserID)
		} else {
			rest = append(rest, person.UserID)
		}
	}
	if len(given) == 0 {
		return errAppGone
	}
	// The rest leave this request before its answer, which would be theirs too.
	for _, person := range rest {
		if _, err := service.records().ExecContext(ctx, `DELETE FROM guest_ask_people WHERE ask_id = ? AND user_id = ?`, askID, person); err != nil {
			return err
		}
	}
	err = service.giveApp(ctx, app.manifest.Slug, func(now audience) audience {
		// Opened to every account meanwhile, it is theirs already.
		if !now.narrowed() {
			return now
		}
		now.Some, now.People = true, slices.Clone(now.People)
		for _, person := range given {
			if !slices.Contains(now.People, person) {
				now.People = append(now.People, person)
			}
		}
		return now
	}, by)
	if err != nil {
		return err
	}
	if now, held := service.app(app.manifest.Slug); held {
		app = now
	}
	ctx = context.WithoutCancel(ctx)
	service.answerAsks(ctx, app, askToUse, guestsAskAllowed, by)
	for _, person := range rest {
		// dropped write: they may ask again on the app's page
		_ = service.joinAsk(ctx, app, askToUse, person)
	}
	return nil
}
