package platform

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// How a run sets something to be done later: with leafen_later, or by a
// statement of a leafen_sql batch, which is kept or undone with the rest of
// it. Both are one statement in a transaction on the app's file (setLater).
//
// Whose run it will be is settled as it is set. What someone with no account
// sets going stays theirs, by the link they came by and the action they ran
// first, however often it sets itself anew: it never becomes the app's own.
// With person it runs as whoever the asking run is for, by an agent's grade
// where an agent set it going; everything else is the app's own.

// later answers leafen_later for a run.
func (service *Service) later(run performance, person account.Identity) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := laterAsked{}
		if json.Unmarshal(payload, &asked) != nil {
			return nil, saysNo(reasonRequest, `leafen_later takes {"action", "id", "at", "input", "person"}, or {"id", "drop": true}`)
		}
		put, err := service.laterOf(ctx, run, person, asked)
		if err != nil {
			return nil, err
		}
		answers, err := run.app.data.inTurn(ctx, []appStatement{{later: put}}, false, false)
		if failed := (*sqlFailure)(nil); errors.As(err, &failed) {
			return nil, saysNo(failed.Reason, "%s", failed.Message)
		}
		if err != nil {
			return nil, err
		}
		return answers[0], nil
	}
}

// laterStatements makes what a batch sets to be done later ready to be put in
// with it, for the run that sent it.
func (service *Service) laterStatements(ctx context.Context, run performance, person account.Identity, statements []appStatement, reads bool) error {
	for index, each := range statements {
		if each.asked == nil {
			continue
		}
		put, err := (*laterAsk)(nil), service.opens(ctx, run, "leafen_later", reads)
		if err == nil {
			put, err = service.laterOf(ctx, run, person, *each.asked)
		}
		if no := (*hostNo)(nil); errors.As(err, &no) {
			return failure(no.Reason, "%s", no.Message).of(index)
		}
		if err != nil {
			return asFailure(err).of(index)
		}
		statements[index].later = put
	}
	return nil
}

// laterOf is what a run asks for as its app's file keeps it.
func (service *Service) laterOf(ctx context.Context, run performance, person account.Identity, asked laterAsked) (*laterAsk, error) {
	now := appNow()
	due, err := asked.read(run.app.manifest, now)
	if err != nil {
		return nil, err
	}
	if !run.app.data.keepsLater.Load() {
		return nil, saysNo(reasonFailed, "the app's data can't keep what is done later")
	}
	row := laterRow{ID: asked.ID, Action: asked.Action, Input: "null", Due: due.UnixMilli(), Next: due.UnixMilli(), As: runOfApp}
	if asked.Drop {
		return &laterAsk{row: row, drop: true}, nil
	}
	if len(asked.Input) > 0 {
		row.Input = string(asked.Input)
	}
	if !due.After(now) {
		// At once, whatever becomes of the clock; and a piece of a long work, where one of its pieces sets the next.
		row.Next, row.GoesOn = 0, run.later != nil
	}
	guest := run.kind() == runOfGuest
	switch {
	case guest && asked.Person:
		return nil, saysNo(reasonGuests, "a run that someone with no account set going has no person to do it as later")
	case guest:
		row.As, row.First = runOfGuest, run.first()
		if run.guest != nil {
			row.Guest = run.guest.ID
			if run.guest.Link != nil {
				row.Link, row.Open = run.guest.Link.ID, run.guest.Link.Open
			}
		}
		row.Language = run.language()
	case asked.Person && person.UserID == "":
		return nil, saysNo(reasonRequest, `"person": true is for a run that has a person to do it as later, and this one is the app's own`)
	case asked.Person:
		held, err := service.allowed(ctx, run.app, person.UserID)
		if err != nil {
			return nil, saysNo(reasonFailed, "what the person lets the app do couldn't be read")
		}
		let, _ := json.Marshal(held)
		row.As, row.Person, row.Grade, row.Allowed = runOfPerson, person.UserID, string(person.Grade), string(let)
		if run.byProgram() {
			row.First = byAgent
		}
	}
	return &laterAsk{row: row}, nil
}

// What set a guest's run going where that wasn't an action of theirs, as
// laterRow.First names it: a name no action has.
const (
	firstRoom     = "room:"
	firstEndpoint = "endpoint:"
)

// first is what set a guest's run going at first, by which the relay's
// addresses that it may call are found in the manifest as it is then.
func (run performance) first() string {
	switch {
	case run.later != nil:
		return run.later.First
	case run.by == byRoom:
		return firstRoom
	case run.by == byEndpoint:
		if endpoint, told := run.told["endpoint"].(map[string]any); told {
			key, _ := endpoint["key"].(string)
			return firstEndpoint + key
		}
	}
	return run.action
}

// reachesOf are the relay's addresses a version lets what a guest set going
// at first call, none for what it lets them do no more.
func (manifest Manifest) reachesOf(first string) []string {
	if first == firstRoom {
		return partOf(manifest.Realtime).Reaches
	}
	if key, isEndpoint := strings.CutPrefix(first, firstEndpoint); isEndpoint {
		for _, each := range manifest.Endpoints {
			if each.Key == key {
				return each.Reaches
			}
		}
		return nil
	}
	action, _ := manifest.guestAction(first)
	return action.Reaches
}

// language is the language a run was told, "" for none.
func (run performance) language() string {
	told, _ := run.told["language"].(string)
	return told
}
