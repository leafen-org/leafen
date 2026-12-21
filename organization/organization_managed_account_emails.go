package organization

import (
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The SSO connections whose verified domains a person's email is on manage
// the person's emails: they may keep the primary, allow secondaries only on
// their own domains, and the server's audit log keeps every change.

func managedEmailChange(app core.App, user *core.Record, target string) error {
	var blocked int
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_server_domains}} [[domain]]
		LEFT JOIN {{leafen_managed_user_policies}} [[policy]] ON [[policy]].[[connection_id]] = [[domain]].[[connection_id]]
		WHERE [[domain]].[[status]] = 'verified' AND [[domain]].[[connection_id]] != ''
		AND [[domain]].[[domain]] IN (` + leafen.ManagedAccountDomainSQL("{:userId}") + `)
		AND (COALESCE([[policy]].[[secondary_emails]], 'disabled') = 'disabled' OR
			(COALESCE([[policy]].[[secondary_emails]], 'disabled') = 'verified_domains' AND NOT EXISTS (
				SELECT 1 FROM {{leafen_server_domains}} [[target]] WHERE [[target]].[[connection_id]] = [[domain]].[[connection_id]]
				AND [[target]].[[status]] = 'verified' AND [[target]].[[domain]] = {:targetDomain})))`).
		Bind(dbx.Params{"userId": user.Id, "targetDomain": leafen.EmailDomain(target)}).Row(&blocked)
	if err == nil && blocked > 0 {
		err = leafen.ErrAccountEmailManaged
	}
	return err
}

func managedEmailAddition(app core.App, user *core.Record, target string) error {
	if err := managedEmailChange(app, user, target); err != nil {
		return err
	}
	var blocked int
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_server_domains}} [[domain]]
		LEFT JOIN {{leafen_managed_user_policies}} [[policy]] ON [[policy]].[[connection_id]] = [[domain]].[[connection_id]]
		WHERE [[domain]].[[status]] = 'verified' AND [[domain]].[[connection_id]] != '' AND [[domain]].[[domain]] = {:targetDomain}
		AND (COALESCE([[policy]].[[secondary_emails]], 'disabled') = 'disabled' OR (NOT EXISTS (
			SELECT 1 FROM {{leafen_sso_people}} [[person]] WHERE [[person]].[[connection_id]] = [[domain]].[[connection_id]]
			AND [[person]].[[user_id]] = {:userId} AND [[person]].[[active]] = 1)))`).
		Bind(dbx.Params{"targetDomain": leafen.EmailDomain(target), "userId": user.Id}).Row(&blocked)
	if err == nil && blocked > 0 {
		err = leafen.ErrAccountEmailManaged
	}
	return err
}

func auditManagedEmailChange(app core.App, user *core.Record, email, action string) error {
	connections := []struct {
		ID         string `db:"connection_id"`
		OwnsTarget bool   `db:"owns_target"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[domain]].[[connection_id]], MAX([[domain]].[[domain]] = {:targetDomain}) AS [[owns_target]]
		FROM {{leafen_server_domains}} [[domain]]
		WHERE [[domain]].[[status]] = 'verified' AND [[domain]].[[connection_id]] != ''
			AND [[domain]].[[domain]] IN (` + leafen.ManagedAccountDomainSQL("{:userId}") + ` UNION SELECT {:targetDomain})
		GROUP BY [[domain]].[[connection_id]] ORDER BY [[domain]].[[connection_id]]`).
		Bind(dbx.Params{"userId": user.Id, "targetDomain": leafen.EmailDomain(email)}).All(&connections); err != nil {
		return err
	}
	for _, connection := range connections {
		target := "user:" + user.Id
		if connection.OwnsTarget {
			target += " " + email
		}
		if err := leafen.InsertServerAuditLine(app, user.Id, "sso.account_email."+action, connection.ID, target); err != nil {
			return err
		}
	}
	if len(connections) == 0 {
		return nil
	}
	// An address moves no one on a company group.
	return leafen.CompanyPeopleChanged(app, []string{user.Id}, nil, time.Now().UTC().UnixMilli())
}

// A managing organization cannot erase another domain's primary address.
// An unverified foreign primary cannot become a verified secondary as a
// side effect of an administrator proving only their own domain.
func retainedManagedPrimary(app core.App, user *core.Record, connectionID string, keep bool) (string, error) {
	email := leafen.NormalizePageShareEmail(user.Email())
	foreign := requireConnectionDomain(app, connectionID, email) != nil
	if foreign && !user.Verified() {
		return "", leafen.ErrAccountEmailManaged
	}
	if (keep || foreign) && user.Verified() {
		return email, nil
	}
	return "", nil
}

// managedAccounts answers the core's questions about managed accounts.
type managedAccounts struct{}

func (managedAccounts) Rules(app core.App, user *core.Record) (leafen.ManagedUserRules, error) {
	return managedAccountRules(app, user)
}

func (managedAccounts) ExternalWorkspaceJoin(app core.App, userID, workspaceOrganizationID string) error {
	return externalWorkspaceJoin(app, userID, workspaceOrganizationID)
}

func (managedAccounts) EmailChange(app core.App, user *core.Record, target string) error {
	return managedEmailChange(app, user, target)
}

func (managedAccounts) EmailAddition(app core.App, user *core.Record, target string) error {
	return managedEmailAddition(app, user, target)
}

func (managedAccounts) EmailChanged(app core.App, user *core.Record, email, action string) error {
	return auditManagedEmailChange(app, user, email, action)
}
