package platform

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"leafen.org/leafen/internal/account"
)

// installAnswers are what the administrator answered in an install's review.
type installAnswers struct {
	// guests says whether the app takes guests (guestsAnswered), nil to leave them as they are.
	guests *guestsAllowed
	// open names the links whose action can't be undone that they ticked (links.go).
	open []string
	// closed names the parts of the manifest they left closed (doors_opened.go).
	closed []string
	// let names the boxes that start empty they ticked, and withheld the
	// parts of those they didn't, or that nothing was said of: closed as well,
	// but waiting for them. joined are the other apps whose box they ticked,
	// and cut those whose links stay off (asked_boxes.go).
	let, withheld, joined, cut []string
	// who is who may use an app installed for the first time, nil to leave
	// it: everyone but guests, or those who could before it was removed.
	who *audience
	// credentials says whether people may give the app accounts of theirs, nil
	// for an install that says nothing of it (people_give.go).
	credentials *bool
	// over is the digest of the version installed that a version coming by
	// itself was held against (self_update.go), "" for an install a person asked for.
	over string
	// cutOff says a stop cut the install off, and it goes to its end as the
	// server starts, before anything of the apps runs (updates_begun.go).
	cutOff bool
}

// installAnswered reads what an install says of its review: ?guests=on, and
// ?close=<part> for each part of the manifest they leave closed, and
// ?open=<link> for each action of another app's that can't be undone they
// ticked, and ?let=<part> for each box that starts empty: a way out that
// reaches anyone by their own press, never a key's, and an access as they told
// their agent, whose question names it (agent_access.go).
func installAnswered(query url.Values, identity account.Identity, pack Package) (installAnswers, *account.AppRefusal) {
	guests, refusal := guestsAnswered(query, identity, pack)
	said := installAnswers{guests: guests, open: query["open"], closed: query["close"], let: query["let"]}
	if refusal == nil && len(said.open) > 0 && !pressed(identity) {
		refusal = &account.AppRefusal{Status: http.StatusForbidden, Body: refusalBody("final_person_only",
			"Only the server's administrator, ticking it in the app's review, lets an app run what can't be undone in another.")}
	}
	if refusal == nil && !pressed(identity) && slices.ContainsFunc(said.let, func(door string) bool { return !pack.Manifest.opensAsTold(door) }) {
		refusal = boxPersonOnly()
	}
	for _, name := range append(slices.Clone(said.closed), said.let...) {
		if part, known := doorNamed(name); refusal == nil && (!known || !part.has(pack.Manifest)) && name != boxLinks {
			refusal = &account.AppRefusal{Status: http.StatusBadRequest, Body: refusalBody("door_not_found", "The manifest has no such part to open or close: "+name+".")}
		}
	}
	for _, name := range said.closed {
		if refusal == nil && freeParts[name] {
			refusal = &account.AppRefusal{Status: http.StatusBadRequest, Body: alwaysOpen(name)}
		}
	}
	return said, refusal
}

// ticks are the boxes of the review as the install says them.
func (said installAnswers) ticks(boxes []askedBox) []askedBox {
	for index, box := range boxes {
		boxes[index].Ticked = (box.Ticked || slices.Contains(said.let, box.Door)) && !slices.Contains(said.closed, box.Door)
	}
	return boxes
}

// alwaysOpen says of a part that it isn't one to close: by itself it lets the
// app at nothing (freeParts), and what it does with the rest goes by those.
func alwaysOpen(name string) map[string]any {
	return refusalBody("door_always_open", "This part opens nothing by itself, so it can't be kept closed: "+name+".")
}

// opens is what an install opens of a version, over what is installed now,
// nil for none: all it asks where the administrator reviewed it, but for what
// they left closed there, what they closed before and what waits for a box of
// theirs; and for one that comes by itself no more than was open.
func (said installAnswers) opens(next Manifest, now *installed) opened {
	if now != nil && said.over != "" {
		return now.opened.carried(next)
	}
	closed := slices.Clone(said.closed)
	if now != nil {
		for _, name := range now.opened.closed {
			// One closed before has a box again where the app sends out for the first time (accessBoxes).
			if !slices.Contains(closed, name) && !slices.Contains(said.let, name) {
				closed = append(closed, name)
			}
		}
	}
	is := openedWhole(next, closed)
	for _, name := range said.withheld {
		// The parts within go first: the changing of pages out of what is let of them, then the rest.
		for _, each := range append(doorsIn(name), name) {
			_ = takePart(is.parts, each)
		}
	}
	if now != nil && (said.guests == nil || !said.guests.Address && opensFirst(next, now)) {
		// Whom it lets in with no account, and to what, waits for the administrator's
		// own press: nothing was said of it, or its box was left as it stood.
		is.guestsAsLet(next, now.opened)
	}
	return is
}

// answeredFor completes what an install says by the package it is of: the
// boxes left empty, who may use it, and whether people may give it accounts of
// theirs.
func (service *Service) answeredFor(ctx context.Context, query url.Values, identity account.Identity, pack Package, from source, said installAnswers) (installAnswers, *account.AppRefusal) {
	boxes := service.boxesOf(ctx, pack, from, service.askedOf(ctx, pack.Manifest, "en", func(name string) []byte { return pack.Files[name] }))
	// Only what has a box in this install is opened by it: what the administrator closed before stays so, whatever it says.
	said.let = slices.DeleteFunc(said.let, func(door string) bool {
		return !slices.ContainsFunc(boxes, func(box askedBox) bool { return box.Door == door })
	})
	said.withheld = shutBoxes(boxes, said.let)
	said.joined, said.cut = linkedApps(boxes, said.let)
	who, refusal := service.firstAudience(ctx, query, identity, pack)
	if said.who = who; refusal == nil {
		said.credentials, refusal = service.peopleGiveAnswered(ctx, query, pack.Manifest)
	}
	return said, refusal
}

// firstAudience reads who may use an app installed for the first time:
// ?who=everyone, ?who=me for the administrator alone, or ?who=some with
// ?person= and ?group= for each chosen. nil says nothing of it.
func (service *Service) firstAudience(ctx context.Context, query url.Values, identity account.Identity, pack Package) (*audience, *account.AppRefusal) {
	refused := func(status int, code, message string) (*audience, *account.AppRefusal) {
		return nil, &account.AppRefusal{Status: status, Body: refusalBody(code, message)}
	}
	asked := audienceAsked{}
	switch query.Get("who") {
	case "":
		return nil, nil
	case "everyone":
		asked.Everyone = true
	case "me":
		asked.People = []string{identity.UserID}
	case "some":
		asked.People, asked.Groups = query["person"], query["group"]
	default:
		return refused(http.StatusBadRequest, "audience_invalid", "who is everyone, me, or some with person and group for each chosen.")
	}
	if _, held := service.app(pack.Manifest.Slug); held {
		return refused(http.StatusConflict, "audience_installed", "The app is installed: who may use it stays as it is, and changes in Server admin › Apps.")
	}
	to, err := service.audienceSaid(ctx, asked, audience{})
	if refusal := (audienceRefusal{}); errors.As(err, &refusal) {
		return refused(refusal.status, refusal.code, refusal.message)
	}
	return &to, nil
}

// installReviewed installs a package the administrator reviewed, or their
// agent with their yes, and answers what was installed, with what the way it
// came says beside.
func (service *Service) installReviewed(response http.ResponseWriter, request *http.Request, identity account.Identity, pack Package, from source,
	beside map[string]any) {
	said, refusal := installAnswered(request.URL.Query(), identity, pack)
	if refusal == nil {
		said, refusal = service.answeredFor(request.Context(), request.URL.Query(), identity, pack, from, said)
	}
	if refusal != nil {
		refuseAs(response, refusal)
		return
	}
	let := service.guestsLet(request.Context(), pack.Manifest.ID)
	if err := service.install(request.Context(), pack, identity.UserID, from, said); err != nil {
		refuseInstall(response, pack, err)
		return
	}
	if app, held := service.app(pack.Manifest.Slug); held && said.guests != nil {
		service.notedGuests(request.Context(), identity.UserID, let.said(app.audience), app)
	}
	beside["ok"], beside["slug"], beside["version"], beside["digest"], beside["signedBy"] = true, pack.Manifest.Slug, pack.Manifest.Version, pack.Digest, pack.SignedBy
	// Letting people with no account in is the administrator's own press, never an agent's (guest_lets.go).
	if said := service.guestsInstalled(request.Context(), pack.Manifest); said != "" {
		beside["guests"] = said
	}
	if said := service.peopleGiveInstalled(request.Context(), pack.Manifest.Slug); said != "" {
		beside["credentials"] = said
	}
	// The drive comes on with an app that uses it, as its review said.
	service.driveComes(request.Context(), pack.Manifest, identity.UserID, beside)
	if len(said.withheld)+len(said.cut) > 0 {
		beside["off"] = append(append([]string{}, said.withheld...), said.cut...)
	}
	answer(response, beside)
}

// changeOf is what installing a package does to the app installed, as its
// review says it: "unchanged" for the very package installed, "update" to a
// later version, "downgrade" to an earlier one, "reinstall" for the same
// version of another package, or of one whose signature the server hasn't kept.
func (service *Service) changeOf(app *installed, pack Package) string {
	switch {
	case app.digest == pack.Digest && !app.unkept:
		return "unchanged"
	case service.checks.VersionChange == nil:
		return "update"
	}
	return service.checks.VersionChange(app.manifest.Version, pack.Manifest.Version)
}
