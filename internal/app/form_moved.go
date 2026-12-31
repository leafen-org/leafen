package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A form whose workspace moved to another server takes no answers here, and
// its address, sent out or printed long before, stays the old server's. Whoever
// it was open to is told that the form moved — 410 LEAFEN_WORKSPACE_MOVED —
// rather than that there is no such form, that it isn't open to the public, or
// that it was closed. A form closed or deleted before the move says what it did.
//
// Where it takes answers now is said too (movedTo) where the form is open to
// the web on the new server as well: the address that server gives out for it,
// told to this one as it follows the move (workspace_move_follow.go), never the
// one the two servers reach each other at. Someone of the workspace is told the
// new server itself, as their workspace list tells them. Anyone else is told to
// ask whoever made the form, and no one the form's name or its questions.

// formMovedError is a form refused as its workspace is on another server. It
// is a form not found to everything that doesn't ask.
type formMovedError struct{ address string }

func (moved *formMovedError) Error() string { return errFormNotFound.Error() + ": moved" }
func (moved *formMovedError) Unwrap() error { return errFormNotFound }

const (
	formMovedMessage   = "This form moved to another server and takes no responses here. Ask whoever made it for its new address."
	formMovedToMessage = "This form moved to another server and takes no responses here. It takes them at "
)

// refuseMovedForm refuses a form of a workspace on another server by now.
func refuseMovedForm(app core.App, link storedFormLink) error {
	if state, _ := workspaceMoveShown(app, link.WorkspaceID); state != workspaceMoveMoved {
		return nil
	}
	return &formMovedError{address: movedFormAddress(link)}
}

// movedFormForPerson is a form's refusal as moved, for someone who opens it as
// one of its workspace's people: with no address of its own there, it names the
// new server, at the form in its database for one who reads it here. Any other
// refusal stays as it is.
func movedFormForPerson(app core.App, principalID string, link storedFormLink, err error) error {
	var moved *formMovedError
	if !errors.As(err, &moved) || moved.address != "" {
		return err
	}
	to, _ := workspaceMovedTo(app, link.WorkspaceID)
	if to == "" {
		return err
	}
	if place := formMemberPlaceFor(app, principalID, link); place != nil {
		to += pagesPagePath(url.PathEscape(cmp.Or(place.DatabaseID, place.PageID))) + "?v=" + url.QueryEscape(place.ViewID)
	}
	return &formMovedError{address: to}
}

// writeFormMoved answers a form refused as moved.
func writeFormMoved(event *core.RequestEvent, moved *formMovedError) error {
	message := formMovedMessage
	if moved.address != "" {
		message = formMovedToMessage + moved.address
	}
	apiErrorBecause(event, "", pageBusyWorkspaceMoved)
	return apiErrorFrom(event, http.StatusGone, errorCodeWorkspaceMoved, message, moved)
}

// refusalMovedTo is where a refusal's cause says what was asked for is now,
// for the refusal's body to name (writeAPIErrorWithReference): "" for any other.
func refusalMovedTo(cause error) string {
	var moved *formMovedError
	if cause == nil || !errors.As(cause, &moved) {
		return ""
	}
	return moved.address
}

// movedFormAddresses are the addresses the new servers of workspaces that moved
// give out for the forms open to the web there, by their view, which keeps its
// ID as it moves: "" for one open there with none told. Each look at a workspace's new server replaces its own, so a
// form closed there is no longer named here; a server starting again looks at
// once, and names none till then.
var movedFormAddresses = struct {
	sync.RWMutex
	of map[string]map[string]string
}{of: map[string]map[string]string{}}

func movedFormAddress(link storedFormLink) string {
	movedFormAddresses.RLock()
	defer movedFormAddresses.RUnlock()
	return movedFormAddresses.of[link.WorkspaceID][link.ViewID]
}

// movedFormsOpenThere are the views of a moved workspace's forms open to the web
// on its new server, as that one said last.
func movedFormsOpenThere(workspaceID string) []string {
	movedFormAddresses.RLock()
	defer movedFormAddresses.RUnlock()
	return slices.Collect(maps.Keys(movedFormAddresses.of[workspaceID]))
}

// noteMovedFormAddresses keeps what a workspace's new server said last.
func noteMovedFormAddresses(workspaceID string, addresses map[string]string) {
	movedFormAddresses.Lock()
	defer movedFormAddresses.Unlock()
	if len(addresses) == 0 {
		delete(movedFormAddresses.of, workspaceID)
		return
	}
	movedFormAddresses.of[workspaceID] = addresses
}

// movedFormViews are the views of a moved workspace's forms whose address
// still answers here.
func movedFormViews(app core.App, workspaceID string) ([]string, error) {
	views := []string{}
	return views, app.DB().NewQuery(`SELECT [[view_id]] FROM {{leafen_form_links}}
		WHERE [[workspace_id]] = {:workspace} AND [[enabled]] = 1 ORDER BY [[view_id]]`).
		Bind(dbx.Params{"workspace": workspaceID}).Column(&views)
}

// webFormAddresses are, of the views the old server names, those a moved
// workspace has a form open to the web on here, each with the address this
// server gives out for it: "" where it gives out no address of its own, as the
// one its request came in on may be inside a network whoever opens the old
// address knows nothing of.
func webFormAddresses(app core.App, workspaceID string, views []string) (map[string]string, error) {
	addresses, origin := map[string]string{}, othersLinkOrigin()
	if len(views) == 0 {
		return addresses, nil
	}
	asked, err := json.Marshal(views)
	if err != nil {
		return nil, err
	}
	links := []storedFormLink{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[workspace_id]], [[page_id]], [[data_source_id]], [[view_id]],
			[[token_digest]], [[audience]], [[enabled]], [[submitter_access]], [[created_by]], [[created_at]], [[updated_at]]
		FROM {{leafen_form_links}}
		WHERE [[workspace_id]] = {:workspace} AND [[enabled]] = 1 AND [[audience]] = {:web}
			AND [[view_id]] IN (SELECT [[value]] FROM json_each({:views}))`).
		Bind(dbx.Params{"workspace": workspaceID, "web": formAudienceWeb, "views": string(asked)}).All(&links); err != nil {
		return nil, err
	}
	for _, link := range links {
		if gone, err := formGone(app, link); err != nil {
			return nil, err
		} else if gone {
			continue
		}
		if err := authorizeFormDefinition(app, "", link); err != nil && !errors.As(err, new(*formHeldError)) {
			if storageFailure(err) {
				return nil, err
			}
			continue
		}
		if origin == "" {
			addresses[link.ViewID] = ""
			continue
		}
		token, err := formToken(app, link.ID)
		if err != nil {
			return nil, err
		}
		addresses[link.ViewID] = origin + pagesAddress("/form/"+url.PathEscape(token))
	}
	return addresses, nil
}

// movedFormAddressTaken is an address another server gave for a form, as this
// one names it to whoever opens the old one: a web address, or "" for any other.
func movedFormAddressTaken(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || len(address) > 2048 || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
		return ""
	}
	return address
}
