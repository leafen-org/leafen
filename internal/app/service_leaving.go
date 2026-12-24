package app

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// serviceMayLeave holds what an app on the app platform sends past Leafen to
// the data rules of the organizations it may be from, as a page plugin's
// relay does with its organization's (runAppRelay): the ones the person is
// in, or for the app's own run every one, as its data may be anyone's.
func serviceMayLeave(ctx context.Context, app core.App, userID string, what account.Leaving) (bool, error) {
	if organizationPolicy.DLP == nil {
		return true, nil
	}
	query := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_organizations}}`)
	if userID != "" {
		query = app.DB().NewQuery(`SELECT DISTINCT [[organization]] FROM {{leafen_organization_memberships}} WHERE [[user]] = {:user}`).
			Bind(dbx.Params{"user": userID})
	}
	organizations := []string{}
	if err := query.WithContext(ctx).Column(&organizations); err != nil {
		return false, err
	}
	target := what.To
	if target == nil {
		target = &url.URL{}
	}
	texts := appRelayDLPTexts(target, what.Headers, what.ContentType, what.Body)
	for _, text := range what.Texts {
		texts = append(texts, text)
	}
	for _, organizationID := range organizations {
		err := enforceOrganizationDLPContent(app, organizationID, texts...)
		switch {
		case errors.Is(err, errDLPPolicyBlocked):
			return false, nil
		case err != nil:
			return false, err
		}
	}
	return true, nil
}

// serverOwnHost says whether a host is one the server itself is or was
// reached at (serverOwnAddresses), which an app that reads the web isn't sent to.
func serverOwnHost(app core.App, host string) bool {
	for address := range serverOwnAddresses(app) {
		if own, err := url.Parse(address); err == nil && strings.EqualFold(own.Hostname(), host) {
			return true
		}
	}
	return false
}
