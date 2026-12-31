package app

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// What an app's token sends outside Leafen. A page plugin reaches outside
// only through the addresses an administrator approved (its relay and its
// sockets, docs/app-platform.md 7, T7) and an installed app of the platform
// through none, as its worker reaches nothing there itself. So no app has
// the server read an address or deliver to one on its word, which would carry
// what it read out in the address itself. Held in three places, by what
// decides there:
//
//   - the routes that do so for a person are closed to it: to both by
//     appTokenClosedPaths, and to an installed app by its rule's mark besides
//     (neverApps, personAppClosed);
//   - a button whose steps send outside isn't an app's to press
//     (appButtonRefusal): an app that edits its page may write the address in it;
//   - and whatever a route not named here makes of a request, the clients that
//     read addresses people give refuse one made on an app's call as it leaves
//     (appTokenOutsideRefusal, asked by outboundPublicProxy).
//
// What people set up stays theirs: a row an app writes still starts the
// automations and webhooks that watch it, to the addresses people chose.

// appTokenClosedPaths is every route no page plugin's token uses: those that
// reach outside, and those that open content to people outside, some of which
// an installed app asks its person about instead (personAppAskedPaths).
var appTokenClosedPaths = []*regexp.Regexp{
	regexp.MustCompile(`^/(url-metadata|outside-image)(/.*)?$`),
	regexp.MustCompile(`^/public-content/.+/linked-pdf$`),
	regexp.MustCompile(`^/workspaces/[^/]+/webhooks(/.*)?$`),
	regexp.MustCompile(`^/pages/[^/]+/databases/[^/]+/automations(/.*)?$`),
	regexp.MustCompile(`^/workspaces/[^/]+/(notion-import|notion-migrations|onboarding/notion-import)(/.*)?$`),
	regexp.MustCompile(`^/pages/[^/]+/(view-links|public-mutations|share-inheritance|app-connections|agent-grant-scope|agents)(/.*)?$`),
	regexp.MustCompile(`^/view-links/.*$`),
	regexp.MustCompile(`^/forms(/.*)?$`),
}

func appTokenClosedPath(path string) bool {
	return slices.ContainsFunc(appTokenClosedPaths, func(pattern *regexp.Regexp) bool { return pattern.MatchString(path) })
}

// appOutsideRefusal says how far outside Leafen an app reaches.
func appOutsideRefusal(key userKeyAuthority) string {
	if key.personApp() {
		return "An app reaches nothing outside Leafen."
	}
	return "An app reaches outside Leafen only through the addresses approved for it."
}

// appTokenOutsideRefusal refuses a request to an address someone gave that is
// made on an app's call, by the key its context carries; nil for any other.
func appTokenOutsideRefusal(ctx context.Context) error {
	key, keyed := ctx.Value(userKeyContextKey{}).(userKeyAuthority)
	if !keyed || key.AppInstallID == "" {
		return nil
	}
	return refusedFor(http.StatusForbidden, errorCodeUserKeyClosed, appOutsideRefusal(key))
}

// appButtonRefusal refuses a button an app presses whose steps send outside
// Leafen, before any of them runs; nil for a person's or another key's press,
// and for a button that stays in Leafen.
func appButtonRefusal(ctx context.Context, steps []interactiveAutomationAction) error {
	key, keyed := ctx.Value(userKeyContextKey{}).(userKeyAuthority)
	if !keyed || key.AppInstallID == "" {
		return nil
	}
	outside := []string{}
	for _, step := range steps {
		if word, sends := automationStepsSentOutside[step.Type]; sends && !slices.Contains(outside, word) {
			outside = append(outside, word)
		}
	}
	if len(outside) == 0 {
		return nil
	}
	return refusedFor(http.StatusForbidden, errorCodeUserKeyClosed, "This button sends outside Leafen ("+strings.Join(outside, ", ")+
		"). "+appOutsideRefusal(key)+" A person presses this button.")
}

// automationStepsSentOutside are the steps that leave Leafen, as a refusal
// names them. A notification reaches people here, and an app's own action
// goes by that app's approval.
var automationStepsSentOutside = map[string]string{
	interactiveAutomationActionSendEmail:   "an email",
	interactiveAutomationActionSendWebhook: "a webhook",
	interactiveAutomationActionSendSlack:   "a Slack message",
}
