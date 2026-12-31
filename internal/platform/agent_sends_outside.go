package platform

import (
	"cmp"
	"context"
	"net/http"

	"leafen.org/leafen/internal/account"
)

// sends says whether an app may tell anyone outside Leafen anything: what its
// worker reaches, the mail it sends, the web it reads, or what its screen asks
// itself.
func (network *networkPart) sends() bool {
	return network != nil && (network.Web || network.Mail != nil ||
		len(network.Relay)+len(network.Sockets)+len(network.OAuth)+len(network.Direct)+len(network.Hooks) > 0)
}

// seenOutside says whether people with no account come to an app now, by a link,
// its address or an endpoint open to anyone.
func (service *Service) seenOutside(ctx context.Context, app *installed) (bool, error) {
	if service.guestsOn(ctx, app) || service.opensByAddress(ctx, app) {
		return true, nil
	}
	opened, err := service.endpointsOpened(ctx, app.manifest.ID)
	return len(opened) > 0, err
}

// AgentSends is the action an agent's request runs, of an app that may send
// what it is given outside, or that changes something in one people from
// outside come to (app.Service's AgentSends). One the app asks its
// person about each time says by that where it goes, unless it can't be
// undone: that is asked about on a connection that asks alone.
func (service *Service) AgentSends(request *http.Request, language string) ([]account.OutsidePlace, error) {
	app, action, found := service.actionOf(request.URL.Path)
	if !found || request.Method != http.MethodPost {
		return nil, nil
	}
	seen := false
	if !app.manifest.Network.sends() {
		if app.manifest.actionReads(action) {
			return nil, nil
		}
		var err error
		if seen, err = service.seenOutside(request.Context(), app); err != nil || !seen {
			return nil, err
		}
	}
	given, offered := app.manifest.agentAction(action)
	if !offered || given.Asks != "" && !app.manifest.finalForAgents(given) {
		return nil, nil
	}
	input, err := actionInput(request.Body)
	if err != nil {
		// What doesn't read is the action's to refuse.
		return nil, nil
	}
	name := action
	if len(given.Name) > 0 {
		name = cmp.Or(nameIn(given.Name, language), action)
	}
	return []account.OutsidePlace{{ID: app.manifest.ID + "/" + action, Runs: &account.OutsideRun{App: app.manifest.ID, AppName: app.manifest.NameIn(language),
		Action: action, Name: name, Input: input, Seen: seen, Asks: given.Asks != ""}}}, nil
}
