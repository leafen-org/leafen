//go:build !leafen_noapps

package platformmount

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// `leafen app try run`: an action of the app's, run as one of the made-up
// people or as someone with no account.

// runs runs an action as someone, by the route their screen calls.
func (state *devState) runs(action, input, as, link string, allow bool, stdout io.Writer) error {
	if input == "" {
		input = "{}"
	}
	if !json.Valid([]byte(input)) {
		return fmt.Errorf("the input isn't JSON: %s", input)
	}
	answer := struct {
		Output json.RawMessage
		Needs  json.RawMessage
	}{}
	name, isGuest := as, as == devGuest || strings.HasPrefix(as, devGuest+":")
	var err error
	if isGuest {
		err = state.runsAsGuest(action, name, link, json.RawMessage(input), &answer)
	} else {
		if _, held := state.People[as]; !held {
			return fmt.Errorf("--as is %s, %s or %s (or %s:<name>, for another of them)", devMaker, devColleague, devGuest, devGuest)
		}
		if allow {
			if err := state.allows(as); err != nil {
				return err
			}
		}
		err = state.call(as, http.MethodPost, "/a/"+state.Slug+"/_/actions/"+url.PathEscape(action), json.RawMessage(input), &answer)
	}
	if err != nil {
		return err
	}
	if out, err := json.MarshalIndent(answer.Output, "", "  "); err == nil {
		fmt.Fprintln(stdout, string(out))
	}
	if len(answer.Needs) > 0 && string(answer.Needs) != "null" {
		fmt.Fprintf(stdout, "needs: %s\n", answer.Needs)
	}
	return nil
}

// allows lets the app do what it asks as one of the people, as they would on its page.
func (state *devState) allows(as string) error {
	info := struct {
		Allowed bool
		Uses    []struct{ Service, May string }
		Out     json.RawMessage
	}{}
	if err := state.call(as, http.MethodGet, "/a/"+state.Slug+"/_/info", nil, &info); err != nil || info.Allowed || len(info.Uses) == 0 {
		return err
	}
	uses := map[string]string{}
	for _, each := range info.Uses {
		uses[each.Service] = each.May
	}
	return state.call(as, http.MethodPost, "/a/"+state.Slug+"/_/allow", map[string]any{"uses": uses, "out": info.Out}, nil)
}

// runsAsGuest runs an action as someone with no account: on the visit their
// name already has, or a new one, by a link the app or a person made or else by
// the app's address.
func (state *devState) runsAsGuest(action, name, link string, input json.RawMessage, into any) error {
	session := state.tried.Visits[name]
	if session == "" || link != "" {
		opened, route, body := struct{ Session string }{}, "visit", map[string]string{}
		if link != "" {
			_, token, cut := strings.Cut(link, "#")
			if !cut || token == "" {
				return fmt.Errorf("%s is no link of a guest's: what opens it stands after its #", link)
			}
			route, body = "session", map[string]string{"token": token}
		}
		if err := state.callWith(nil, http.MethodPost, "/a/"+state.Slug+"/_/guest/"+route, body, &opened); err != nil {
			return err
		}
		if state.tried.Visits == nil {
			state.tried.Visits = map[string]string{}
		}
		session, state.tried.Visits[name] = opened.Session, opened.Session
		if err := state.keepTried(); err != nil {
			return err
		}
	}
	// It is run on purpose, as a press on a guest's page is.
	err := state.callWith(map[string]string{"X-Leafen-Guest": session, "X-Leafen-Pressed": "1"}, http.MethodPost,
		"/a/"+state.Slug+"/_/guest/actions/"+url.PathEscape(action), input, into)
	if over := (answered{}); errors.As(err, &over) && over.code == "guest_session_over" {
		// Their page loaded again would begin another visit.
		delete(state.tried.Visits, name)
		return errors.Join(fmt.Errorf("%w — run it again, and %s begins another visit", err, name), state.keepTried())
	}
	return err
}
