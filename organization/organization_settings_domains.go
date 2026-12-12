package organization

import (
	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's settings list the server's verified domains, which
// every app reads from the one list the server keeps; the server's
// administrators add, verify and move them (sso_domains.go).
func loadSettingsDomains(
	app core.App, organizationID, afterDomain string,
) ([]leafen.OrganizationSettingsDomain, string, bool, error) {
	rows := []storedServerDomain{}
	err := app.DB().NewQuery(`SELECT [[d]].[[domain]], [[d]].[[connection_id]], [[d]].[[status]], [[d]].[[challenge]],
			[[d]].[[verified_at]], [[d]].[[created_at]], [[d]].[[updated_at]], [[d]].[[verification_checked_at]],
			[[d]].[[verification_error_code]], [[d]].[[verification_found]]
		FROM {{leafen_server_domains}} [[d]]
		WHERE [[d]].[[status]] = 'verified' AND [[d]].[[domain]] > {:afterDomain}
		ORDER BY [[d]].[[domain]] LIMIT {:limit}`).Bind(dbx.Params{
		"afterDomain": afterDomain, "limit": leafen.OrganizationSettingsDomainPageSize + 1,
	}).All(&rows)
	if err != nil {
		return nil, "", false, err
	}
	hasMore := len(rows) > leafen.OrganizationSettingsDomainPageSize
	if hasMore {
		rows = rows[:leafen.OrganizationSettingsDomainPageSize]
	}
	domains := make([]leafen.OrganizationSettingsDomain, 0, len(rows))
	for _, row := range rows {
		domains = append(domains, organizationSettingsDomainResponse(row))
	}
	if !hasMore || len(rows) == 0 {
		return domains, "", true, nil
	}
	return domains, rows[len(rows)-1].Domain, false, nil
}

func organizationSettingsDomainResponse(row storedServerDomain) leafen.OrganizationSettingsDomain {
	response := leafen.OrganizationSettingsDomain{
		ID: row.Domain, Domain: row.Domain, Status: row.Status,
		VerifiedAt: leafen.OrganizationSettingsTime(row.VerifiedAt),
	}
	if row.Status == leafen.SAMLDomainPending && row.Challenge != "" {
		response.RecordName = "_leafen-challenge." + row.Domain
		response.RecordValue = row.Challenge
		if row.CheckedAt > 0 {
			response.VerificationCheckedAt = leafen.OrganizationSettingsTime(row.CheckedAt)
			response.VerificationErrorCode, response.VerificationFound = row.CheckCode, row.CheckFound
		}
	}
	return response
}

// settingsDomains are the domains part of the organization's settings.
type settingsDomains struct{}

func (settingsDomains) Load(app core.App, organizationID, afterDomain string) ([]leafen.OrganizationSettingsDomain, string, bool, error) {
	return loadSettingsDomains(app, organizationID, afterDomain)
}
