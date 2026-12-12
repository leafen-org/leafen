package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's settings list the verified domains of the SSO
// connections it takes the people of, which the server keeps and its
// administrators add and verify (sso_connections_schema.go); the
// organization module reads them (SettingsDomains). Without it the settings
// list none.

func loadOrganizationSettingsDomains(
	app core.App, organizationID, afterDomain string,
) ([]organizationSettingsDomain, string, bool, error) {
	if domains := organizationPolicy.SettingsDomains; domains != nil {
		return domains.Load(app, organizationID, afterDomain)
	}
	return []organizationSettingsDomain{}, afterDomain, true, nil
}
