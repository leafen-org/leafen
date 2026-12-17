package slackapi

import (
	"context"
	"errors"
	"maps"

	"leafen.org/leafen/internal/messenger/ids"
)

// authTest says who a call is made as, the same as Slack's auth.test: the
// messenger's address and the person's user ID and name. The workspace's
// fields (team, team_id) join once the messenger keeps its workspaces.
func (api *API) authTest(ctx context.Context, call *Call) (Result, error) {
	origin, err := api.Origin(call)
	if err != nil {
		return nil, err
	}
	answer := Result{
		"url":                   origin + "/messenger/",
		"user":                  call.Person.Name,
		"user_id":               ids.OfAccount(call.Person.UserID),
		"is_enterprise_install": false,
	}
	if api.Who == nil {
		return answer, nil
	}
	who, err := api.Who(ctx, call)
	maps.Copy(answer, who)
	return answer, err
}

// errNoPublicOrigin is a server that hasn't handed the messenger its public
// address.
var errNoPublicOrigin = errors.New("slackapi: the server's public address is not given")

// Origin is the server's address as an answer to a request gives it to a
// client — the server's public address (its administrator's, a tunnel's,
// https behind a proxy that ends it), never the request's Host or a
// forwarding header a client could set. A request whose Host names no
// address is refused.
func (api *API) Origin(call *Call) (string, error) {
	if call.Request == nil {
		return call.Address, nil
	}
	if api.checks.PublicOrigin == nil {
		return "", errNoPublicOrigin
	}
	origin, err := api.checks.PublicOrigin(call.Request)
	if err != nil {
		return "", Refuse("invalid_request")
	}
	return origin, nil
}
