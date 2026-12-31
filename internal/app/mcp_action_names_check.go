package app

import (
	"fmt"
	"log"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// checkAskedActionNames names, as the server starts (checkRouteClasses),
// each route a key's call asks its person about — its rule confirms
// (user_key_*_routes.go), for every body or for the actions it names — whose
// question has no words of its own: the action named in
// mcp_action_approval_names.go, by the body's action where the body picks
// it, or by its kind (mcpActionFamily). Without them the person was asked
// in the route's raw path (2026-11-29: rebuilding a workspace's search asked
// "POST /workspaces/{workspaceId}/search/rebuild"). A development build stops
// there, so an asked route is named before it is merged; a release build
// starts, its question showing the path as before. So too a route the
// token's switch asks about that the switch's list (mcp_asked_kinds.go)
// doesn't say, and a kind in it no route is; and a route an installed app
// may ask its person for whose action has no meaning the screens know
// (person_app_ask_lines.go): their window would show a Japanese reader the
// server's English. And a route a person is asked about whose path has a
// value the question doesn't name (mcp_action_held_names.go): it asked
// whether to "delete a webhook" with nothing but an ID to say which.
func checkAskedActionNames(app core.App, routes []nativeRoute) error {
	unnamed, unsaid, unmeant, untold := []string{}, []string{}, []string{}, []string{}
	kindsAsked := map[string]bool{}
	for _, route := range routes {
		rule, named := userKeyRuleOfRoute(route.Method, route.Path)
		if !named {
			continue
		}
		operation := route.Method + " " + rule.path
		if line, _ := mcpActionCalled(operation, nil, accountLanguageEn); personAppAsksFor(rule) && !line.Known() {
			unmeant = append(unmeant, operation)
		}
		if rule.confirm || rule.asksWhereItOpens || personAppAsksFor(rule) {
			for _, value := range mcpActionPathValues(operation, rule.path) {
				if !mcpActionPathSays(operation, value[0]) {
					untold = append(untold, operation+" {"+value[0]+"}")
				}
			}
		}
		if !rule.confirm {
			continue
		}
		if !rule.everyTime {
			if kind := mcpAskedKind(operation); kind != "" {
				kindsAsked[kind] = true
			} else {
				unsaid = append(unsaid, operation)
			}
		}
		bodies := [][]byte{nil}
		if rule.confirmActions != nil {
			bodies = bodies[:0]
			for _, action := range rule.confirmActions {
				bodies = append(bodies, []byte(`{"action":"`+action+`"}`))
			}
		}
		for _, body := range bodies {
			if mcpActionNamed(operation, body) {
				continue
			}
			if action := mcpActionBodyAction(body); action != "" {
				unnamed = append(unnamed, operation+" ("+action+")")
			} else {
				unnamed = append(unnamed, operation)
			}
		}
	}
	unused := []string{}
	for _, kind := range mcpAskedKinds {
		if !kindsAsked[kind.kind] && mcpAskedKindHere(kind.kind) {
			unused = append(unused, kind.kind)
		}
	}
	problems := []string{}
	for _, list := range []struct {
		found []string
		said  string
	}{
		{unnamed, "routes a key asks its person about have no words to ask in: name each in mcp_action_approval_names.go"},
		{unsaid, "routes the token's switch asks about aren't in its list: give each its kind in mcp_asked_kinds.go"},
		{unused, "kinds in the token's switch's list no route is: take each out of mcp_asked_kinds.go"},
		{untold, "values in the paths of routes a person is asked about aren't named in the question: " +
			"name each in mcp_action_held_names.go, only to who is shown it, or say there why it needs none"},
		{unmeant, "routes an installed app may ask its person for have no line the screens know: give each one in person_app_ask_lines.go"},
	} {
		if len(list.found) > 0 {
			slices.Sort(list.found)
			found := slices.Compact(list.found)
			problems = append(problems, fmt.Sprintf("%d %s: %s", len(found), list.said, strings.Join(found, ", ")))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	if unclassifiedRoutesStopStart {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	log.Printf("leafen: what an agent's key asks its person about isn't all said; the question shows a route's path or the list misses it: %s",
		strings.Join(problems, "; "))
	app.Logger().Warn("leafen asked routes not all said", "problems", problems)
	return nil
}

// mcpActionNamed says whether the action has words in each language, not
// its route as sent.
func mcpActionNamed(operation string, body []byte) bool {
	for _, language := range []string{accountLanguageKo, "en"} {
		if name := mcpActionName(operation, body, language); name == "" || name == operation {
			return false
		}
	}
	return true
}

// personAppAsksFor says whether an installed app may make requests of a rule
// that its person is asked about, on a screen of Leafen's: what is left of
// what asks once the key's own checks refused the rest (user_key_auth.go).
func personAppAsksFor(rule userKeyRule) bool {
	return (rule.confirm || rule.asksWhereItOpens || rule.apps == userKeyAppsAsk) && !rule.own && !personAppClosed(rule, rule.path) &&
		rule.scope > userKeyScopeClosed && rule.scope <= personAppScope(account.AppChanges)
}
