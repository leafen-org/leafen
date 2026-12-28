package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// What a service has outside with this server's address follows a change of
// it as the pages' own does (app_platform_address_change.go): the return
// addresses of its outside logins are kept beside the server's sign-ins'
// (auth_provider_redirects.go), and what programs call of it is answered at
// the earlier address itself.

// serviceSignInReturns hands the services the return addresses kept.
func serviceSignInReturns(app core.App) account.SignInReturns {
	return account.SignInReturns{
		For: func(_ context.Context, key, clientID, current, here string, before bool) string {
			config := authProviderConfig{ID: key, ClientID: clientID}
			if authProviderReturnsHere(app, config, current, here, before) {
				return here
			}
			return authProviderReturnFor(app, config, current)
		},
		Landing: signInLanding,
		Came: func(_ context.Context, key, clientID, back string) {
			keepAuthProviderReturn(app, authProviderConfig{ID: key, ClientID: clientID}, back)
		},
		Earlier: func(_ context.Context, key, clientID, current string) (string, bool) {
			return projectAuthProviderReturn(app, key, clientID, current)
		},
		SetAdded: func(_ context.Context, key, current string, added bool) (changed, kept bool, err error) {
			if _, changed, err = setKeptReturnAdded(app, key, current, added); errors.Is(err, sql.ErrNoRows) {
				return false, false, nil
			}
			return changed, err == nil, err
		},
	}
}

// servicesServing is closed once each service that is on has its routes, and
// by them the server's answers (Service.Routes): a change of address the
// server finds as it starts is told of before that.
func servicesServing(app core.App) chan struct{} {
	return app.Store().GetOrSet("leafenServicesServing", func() any { return make(chan struct{}) }).(chan struct{})
}

// servicesAtOutside are what each service that answers has outside with the
// server's address; none once the server stops.
func servicesAtOutside(app core.App) []account.AddressAtOutside {
	ctx, done := context.WithTimeout(serverBackgroundOf(app).ctx, time.Minute)
	defer done()
	have, on := []account.AddressAtOutside{}, servicesOn()
	if len(on) == 0 {
		return have
	}
	select {
	case <-servicesServing(app):
	case <-ctx.Done():
		return have
	}
	for _, service := range on {
		if service.AddressAtOutside == nil || !serviceAnswers(ctx, service) {
			continue
		}
		its, err := service.AddressAtOutside(ctx)
		if err != nil {
			app.Logger().Warn("leafen service's outside addresses not read", "service", service.Name, "error", err)
			continue
		}
		have = append(have, its)
	}
	return have
}

// keepServiceReturnsBefore is keepAppOAuthReturnsBefore for the services'
// outside logins: it names those whose service needs the new address.
func keepServiceReturnsBefore(app core.App, previous, address string) []string {
	needed := []string{}
	for _, its := range servicesAtOutside(app) {
		for _, login := range its.SignIns {
			if keepEarlierReturn(app, login.Key, login.ClientID, previous+login.Path, address+login.Path) {
				needed = append(needed, login.Name)
			}
		}
	}
	return needed
}

// servicesHaveWebhooks says whether an outside service has a webhook's
// address of a service's written at it.
func servicesHaveWebhooks(app core.App) bool {
	for _, its := range servicesAtOutside(app) {
		if its.Webhooks {
			return true
		}
	}
	return false
}

// serviceCalledByProgram says whether a request is one outside programs make
// of a service: to its webhooks and with keys of its own, as the service
// says, and where a program logs in with an app password, which it wouldn't
// send on to another address.
func serviceCalledByProgram(request *http.Request) bool {
	if service, ok := serviceOfRoute(request.URL.Path); ok && service.CalledFromOutside != nil && service.CalledFromOutside(request) {
		return true
	}
	_, programs := serviceTakingAppPasswords(request.URL.Path)
	return programs
}
